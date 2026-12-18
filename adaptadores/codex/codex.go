// SPDX-License-Identifier: FSL-1.1-ALv2

// Package codex lê os logs locais do Codex, da OpenAI, somente leitura.
package codex

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"metron.agnostica.dev/adaptadores/comum"
	"metron.agnostica.dev/nucleo"
)

// Agente é o nome usado nos relatórios.
const Agente = "Codex"

// Adaptador aponta para a pasta do Codex.
type Adaptador struct {
	Raiz   string
	Regras *nucleo.Regras
	Avisos []string
}

// Novo localiza a pasta padrão ou a de CODEX_HOME.
func Novo(r *nucleo.Regras) (*Adaptador, error) {
	base := os.Getenv("CODEX_HOME")
	if base == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		base = filepath.Join(h, ".codex")
	}
	return &Adaptador{Raiz: base, Regras: r}, nil
}

func (a *Adaptador) Nome() string { return Agente }

// Fontes lista as conversas ativas e arquivadas, da mais antiga à mais nova.
func (a *Adaptador) Fontes() ([]nucleo.Fonte, error) {
	type item struct {
		f     nucleo.Fonte
		ordem string
	}
	var itens []item
	compactados := 0
	casa, _ := os.UserHomeDir()
	for _, sub := range []string{"sessions", "archived_sessions"} {
		raiz := filepath.Join(a.Raiz, sub)
		err := filepath.WalkDir(raiz, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				a.Avisos = append(a.Avisos, fmt.Sprintf("pasta sem acesso: %v", err))
				return nil
			}
			if d.IsDir() || !strings.HasPrefix(d.Name(), "rollout-") {
				return nil
			}
			if strings.HasSuffix(d.Name(), ".jsonl.zst") {
				compactados++
				return nil
			}
			if filepath.Ext(p) != ".jsonl" {
				return nil
			}
			m, err := cabecalho(p)
			if err != nil {
				a.Avisos = append(a.Avisos, fmt.Sprintf("log do Codex sem identificação: %s", d.Name()))
				return nil
			}
			itens = append(itens, item{nucleo.Fonte{Caminho: p, Projeto: comum.NomeDoProjeto(semEspecial(m.pasta), casa),
				Conversa: m.conversa, Subagente: m.sub}, d.Name()})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if compactados > 0 {
		a.Avisos = append(a.Avisos, fmt.Sprintf("%d logs do Codex estão compactados (.zst) e ficaram fora da medição", compactados))
	}
	// O nome começa pela data: a conversa original vem antes da cópia.
	sort.Slice(itens, func(i, j int) bool { return itens[i].ordem < itens[j].ordem })
	fontes := make([]nucleo.Fonte, len(itens))
	for i := range itens {
		fontes[i] = itens[i].f
	}
	return fontes, nil
}

var especial = regexp.MustCompile(`[^a-zA-Z0-9]`)

// semEspecial usa o mesmo formato de nome do Claude Code, para o projeto aparecer uma vez só.
func semEspecial(pasta string) string { return especial.ReplaceAllString(pasta, "-") }

type meta struct {
	conversa, origem, pasta string
	sub, semTela            bool
}

func cabecalho(p string) (m meta, err error) {
	f, err := os.Open(p)
	if err != nil {
		return m, err
	}
	defer f.Close()
	b, err := bufio.NewReaderSize(f, 1<<16).ReadBytes('\n')
	if err != nil && err != io.EOF {
		return m, err
	}
	ok := false
	comum.Percorrer(bytes.TrimSpace(b), func(k string, v []byte) {
		if k == "type" {
			ok = comum.Texto(v) == "session_meta"
		}
		if k == "payload" && v[0] == '{' {
			m = lerMeta(v)
		}
	})
	if !ok || m.conversa == "" {
		return m, errors.New("sem session_meta")
	}
	return m, nil
}

func lerMeta(v []byte) (m meta) {
	id := ""
	comum.Percorrer(v, func(k string, v []byte) {
		switch k {
		case "id":
			id = comum.Texto(v)
		case "session_id":
			m.conversa = comum.Texto(v)
		case "forked_from_id":
			m.origem = comum.Texto(v)
		case "cwd":
			m.pasta = comum.Texto(v)
		case "source":
			m.semTela = comum.Texto(v) == "exec"
			m.sub = v[0] == '{' && bytes.Contains(v, []byte(`"subagent"`))
		}
	})
	if m.conversa == "" {
		m.conversa = id
	}
	return m
}

// uso traz os tokens como o Codex grava: a entrada já inclui o cache lido e o escrito.
type uso struct{ entrada, lido, escrito, saida int64 }

func lerUso(v []byte) (u uso) {
	if v[0] != '{' {
		return u
	}
	comum.Percorrer(v, func(k string, v []byte) {
		switch k {
		case "input_tokens":
			u.entrada = comum.Inteiro(v)
		case "cached_input_tokens":
			u.lido = comum.Inteiro(v)
		case "cache_write_input_tokens":
			u.escrito = comum.Inteiro(v)
		case "output_tokens":
			u.saida = comum.Inteiro(v)
		}
	})
	return u
}

func (u uso) soma() int64 { return u.entrada + u.saida }

func (u uso) menos(o uso) uso {
	return uso{u.entrada - o.entrada, u.lido - o.lido, u.escrito - o.escrito, u.saida - o.saida}
}

func (u uso) classes() [5]int64 {
	return [5]int64{u.entrada - u.lido - u.escrito, u.saida, u.escrito, 0, u.lido}
}

type leitor struct {
	a                  *Adaptador
	sai                *nucleo.Leitura
	evs                []nucleo.Evento
	meta               meta
	visto              bool // já leu o cabeçalho
	modelo, faixa      string
	total, herdado     uso // acumulado informado pelo Codex
	temTotal, porLinha bool
	soltas             []nucleo.Ferramenta // chamadas cujo pedido ainda não apareceu
	turnoDoUsuario     string
	turno              string
	resumos            map[string]int // compactações do turno atual, à espera de saber quem pediu
	ultimaFala         nucleo.Hash
	falaEm             time.Time
}

// Ler traduz um arquivo. Mesmo com erro, devolve o que já foi lido.
func (a *Adaptador) Ler(f nucleo.Fonte) (*nucleo.Leitura, error) {
	arq, err := os.Open(f.Caminho)
	if err != nil {
		return nil, err
	}
	defer arq.Close()
	l := &leitor{a: a, sai: &nucleo.Leitura{Principal: 0}}
	err = comum.Linhas(arq, l.linha)
	l.sai.Fios = [][]nucleo.Evento{l.evs}
	if l.temTotal {
		c := l.total.menos(l.herdado).classes()
		l.sai.Cobrado = &c
	}
	return l.sai, err
}

func (l *leitor) linha(b []byte) {
	b = bytes.TrimSpace(b)
	var tipo string
	var quando time.Time
	var corpo []byte
	if b[0] != '{' || !comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "type":
			tipo = comum.Texto(v)
		case "timestamp":
			quando, _ = time.Parse(time.RFC3339Nano, comum.Texto(v))
		case "payload":
			corpo = v
		}
	}) {
		l.sai.Ilegiveis++
		return
	}
	if len(corpo) == 0 || corpo[0] != '{' {
		return
	}
	switch tipo {
	case "session_meta":
		if !l.visto { // cópias antigas trazem também o cabeçalho da conversa original
			l.visto, l.meta = true, lerMeta(corpo)
			l.sai.Pasta, l.sai.SemTela = l.meta.pasta, l.meta.semTela
		}
	case "turn_context":
		comum.Percorrer(corpo, func(k string, v []byte) {
			if k == "model" {
				l.modelo = comum.Texto(v)
			}
		})
	case "token_usage_record":
		l.registroDeUso(corpo, quando)
	case "compacted":
		l.evs = append(l.evs, nucleo.Evento{Tipo: nucleo.Compactou, Quando: quando, Automatica: true})
		if l.resumos == nil {
			l.resumos = map[string]int{}
		}
		l.resumos[l.turno] = len(l.evs) - 1
	case "response_item":
		l.item(corpo, quando)
	case "event_msg":
		l.evento(corpo, quando)
	}
}

// pedido junta as chamadas de ferramenta já vistas ao pedido que as fez.
func (l *leitor) pedido(id, modelo string, u uso, quando time.Time) {
	c := u.classes()
	p := &nucleo.Pedido{ID: id, Modelo: modelo, Quando: quando, Entrada: max(c[0], 0), Saida: u.saida, Escrita5m: u.escrito,
		Leitura: u.lido, Ferramentas: l.soltas}
	switch l.faixa {
	case "", "default", "auto", "standard":
	case "priority", "fast":
		p.Rapido = true
	default: // faixa com preço próprio, fora da tabela: o modelo aparece sem preço
		p.Modelo += " (" + l.faixa + ")"
	}
	l.soltas = nil
	// Nas versões antigas, o uso é gravado depois dos resultados: o pedido volta para antes deles.
	i := len(l.evs)
	for k := i - 1; k >= 0 && (l.evs[k].Tipo == nucleo.Resultado || l.evs[k].Tipo == nucleo.Etapa); k-- {
		if l.evs[k].Tipo == nucleo.Etapa || slices.ContainsFunc(p.Ferramentas, func(f nucleo.Ferramenta) bool { return f.ID == l.evs[k].FerramentaID }) {
			i = k
		} else {
			break
		}
	}
	if len(p.Ferramentas) == 0 {
		i = len(l.evs)
	}
	l.evs = slices.Insert(l.evs, i, nucleo.Evento{Tipo: nucleo.Chamada, Quando: quando, Pedido: p})
}

// acumular guarda o total informado. O primeiro total traz o que veio da conversa copiada.
func (l *leitor) acumular(total, ultimo uso) {
	if !l.temTotal {
		l.temTotal = true
		if l.meta.origem != "" {
			l.herdado = total.menos(ultimo)
		}
	}
	if total.soma() >= l.total.soma() {
		l.total = total
	}
}

// registroDeUso: versões atuais gravam uma linha por pedido, com identificador.
func (l *leitor) registroDeUso(b []byte, quando time.Time) {
	var id, modelo string
	var u, total uso
	comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "response_id":
			id = comum.Texto(v)
		case "model":
			modelo = comum.Texto(v)
		case "usage":
			u = lerUso(v)
		case "thread_token_usage":
			total = lerUso(v)
		}
	})
	if modelo == "" {
		modelo = l.modelo
	}
	if id == "" {
		id = l.chave(total)
	}
	l.acumular(total, u)
	var espera time.Duration
	if n := len(l.evs); n > 0 && l.evs[n-1].Tipo != nucleo.Chamada && l.evs[n-1].Tipo != nucleo.Compactou && !l.evs[n-1].Quando.IsZero() {
		espera = max(quando.Sub(l.evs[n-1].Quando), 0)
	}
	l.pedido(id, modelo, u, quando)
	for i := len(l.evs) - 1; i >= 0; i-- {
		if l.evs[i].Tipo == nucleo.Chamada {
			l.evs[i].Pedido.Espera = espera
			break
		}
	}
}

// limites guarda quanto do plano já foi usado, como a fornecedora informou.
func (l *leitor) limites(b []byte, quando time.Time) {
	if len(b) == 0 || b[0] != '{' || quando.IsZero() {
		return
	}
	var as []nucleo.Amostra
	principal := true
	comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "limit_id": // limites de recursos à parte não são o do plano
			id := comum.Texto(v)
			principal = id == "" || id == "codex"
		case "primary", "secondary":
			if v[0] != '{' {
				return
			}
			a := nucleo.Amostra{Agente: Agente, Pct: -1, Quando: quando}
			comum.Percorrer(v, func(k string, v []byte) {
				switch k {
				case "used_percent":
					a.Pct = comum.Decimal(v)
				case "window_minutes":
					a.Minutos = comum.Inteiro(v)
				case "resets_at":
					a.Renova = time.Unix(comum.Inteiro(v), 0)
				}
			})
			if a.Pct >= 0 && a.Minutos > 0 && a.Renova.After(quando) {
				as = append(as, a)
			}
		}
	})
	if !principal {
		return
	}
	for _, a := range as {
		// A mesma leitura se repete a cada pedido: guarda as mudanças e uma a cada 5 minutos.
		igual := false
		for i := len(l.sai.Limites) - 1; i >= 0; i-- {
			if u := &l.sai.Limites[i]; u.Minutos == a.Minutos {
				igual = u.Pct == a.Pct && u.Renova.Equal(a.Renova) && a.Quando.Sub(u.Quando) < 5*time.Minute
				break
			}
		}
		if !igual {
			l.sai.Limites = append(l.sai.Limites, a)
		}
	}
}

// bloqueado reconhece a recusa por limite do plano.
func bloqueado(erro []byte) (sim bool) {
	if len(erro) == 0 || erro[0] != '{' {
		return false
	}
	comum.Percorrer(erro, func(k string, v []byte) {
		if k == "codex_error_info" {
			sim = comum.Texto(v) == "usage_limit_exceeded"
		}
	})
	return sim
}

// chave identifica o pedido nos logs antigos, sem identificador. A cópia de uma conversa
// repete os mesmos totais, e assim o pedido conta uma vez só.
func (l *leitor) chave(total uso) string {
	c := l.meta.origem
	if c == "" {
		c = l.meta.conversa
	}
	return fmt.Sprintf("%s|%d|%d|%d|%d", c, total.entrada, total.lido, total.escrito, total.saida)
}

func (l *leitor) evento(b []byte, quando time.Time) {
	var tipo, turno, fala string
	var info, item, limites, erro []byte
	comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "type":
			tipo = comum.Texto(v)
		case "turn_id":
			turno = comum.Texto(v)
		case "info":
			info = v
		case "rate_limits":
			limites = v
		case "error":
			erro = v
		case "item":
			item = v
		case "message":
			fala = comum.Texto(v)
		case "thread_settings":
			if v[0] == '{' {
				faixa := ""
				comum.Percorrer(v, func(k string, v []byte) {
					if k == "service_tier" {
						faixa = comum.Texto(v)
					}
				})
				l.faixa = faixa
			}
		}
	})
	switch tipo {
	case "task_started", "turn_started":
		l.turno, l.turnoDoUsuario, l.resumos = turno, "", nil
	case "task_complete", "turn_complete", "turn_aborted":
		if bloqueado(erro) && !quando.IsZero() {
			l.sai.Bloqueios = append(l.sai.Bloqueios, quando)
		}
		// Turno sem mensagem do usuário: foi ele que mandou resumir, com /compact.
		if i, ok := l.resumos[l.turno]; ok && l.turnoDoUsuario == "" {
			l.evs[i].Automatica = false
		}
		l.resumos = nil
	case "user_message":
		l.fala(fala, quando)
	case "token_count":
		l.limites(limites, quando)
		l.contagem(info, quando)
	case "item_completed":
		if len(item) > 0 && item[0] == '{' {
			l.completo(item, quando)
		}
	}
}

// fala abre uma tarefa. Algumas versões gravam a mesma mensagem de duas formas.
func (l *leitor) fala(t string, quando time.Time) {
	h := comum.HashDe([]byte(t))
	if h == l.ultimaFala && quando.Sub(l.falaEm).Abs() < 2*time.Second {
		return
	}
	l.ultimaFala, l.falaEm, l.turnoDoUsuario = h, quando, "sim"
	l.evs = append(l.evs, nucleo.Evento{Tipo: nucleo.Usuario, Quando: quando, Tarefa: true})
}

// contagem: versões antigas só gravam o acumulado e o último uso.
func (l *leitor) contagem(b []byte, quando time.Time) {
	if len(b) == 0 || b[0] != '{' {
		return
	}
	var total, ultimo uso
	tem := false
	comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "total_token_usage":
			total, tem = lerUso(v), true
		case "last_token_usage":
			ultimo = lerUso(v)
		}
	})
	if !tem || total.soma() <= l.total.soma() && l.temTotal || ultimo.soma() == 0 {
		return // repetição, ou total já contado pelo registro de uso
	}
	l.acumular(total, ultimo)
	l.pedido(l.chave(total), l.modelo, ultimo, quando)
}

func (l *leitor) completo(b []byte, quando time.Time) {
	var tipo, saida, cmd string
	var fala []string
	codigo, temCodigo := int64(0), false
	comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "type":
			tipo = comum.Texto(v)
		case "aggregated_output":
			saida = comum.Texto(v)
		case "exit_code":
			codigo, temCodigo = comum.Inteiro(v), v[0] != 'n'
		case "command":
			if v[0] == '[' { // ["/bin/bash","-lc","comando"]
				comum.Percorrer(v, func(_ string, v []byte) { cmd = comum.Texto(v) })
			} else {
				cmd = comum.Texto(v)
			}
		case "content":
			if v[0] == '[' {
				comum.Percorrer(v, func(_ string, v []byte) {
					if v[0] == '{' {
						comum.Percorrer(v, func(k string, v []byte) {
							if k == "text" {
								fala = append(fala, comum.Texto(v))
							}
						})
					}
				})
			}
		}
	})
	switch tipo {
	case "UserMessage":
		l.fala(strings.Join(fala, "\n"), quando)
	case "CommandExecution":
		c := comum.ConclusaoDe(cmd)
		if c == nucleo.NaoConclui || !temCodigo {
			return
		}
		e := nucleo.Evento{Tipo: nucleo.Etapa, Quando: quando, Conclui: c, Erro: codigo != 0}
		if c == nucleo.Incerto {
			e.Prova = comum.ProvaDe(cmd, []string{saida})
		}
		l.evs = append(l.evs, e)
	}
}

var cmdNoScript = regexp.MustCompile(`\bcmd\s*:\s*("(?:[^"\\]|\\.)*")`)

func (l *leitor) item(b []byte, quando time.Time) {
	var tipo, nome, id, args string
	var saida []byte
	comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "type":
			tipo = comum.Texto(v)
		case "name":
			nome = comum.Texto(v)
		case "call_id":
			id = comum.Texto(v)
		case "arguments", "input":
			args = comum.Texto(v)
		case "output":
			saida = v
		}
	})
	switch tipo {
	case "function_call", "custom_tool_call":
		h := []byte(args)
		if tipo == "function_call" {
			h = comum.Canonico(h)
		}
		f := nucleo.Ferramenta{ID: id, Hash: comum.HashDe([]byte(nome), h)}
		if cmd := comandoDe(tipo, args); cmd != "" {
			f.Comando = comum.Programa(cmd)
		}
		l.soltas = append(l.soltas, f)
	case "function_call_output", "custom_tool_call_output":
		// Pedido gravado depois do resultado, nas versões antigas: a chamada ainda está solta.
		e := nucleo.Evento{Tipo: nucleo.Resultado, Quando: quando, FerramentaID: id, Conteudo: comum.HashDe(saida)}
		var car int64
		for _, t := range textos(saida) {
			n := int64(utf8.RuneCountInString(t))
			car += n
			if c, ok := nucleo.Compactar(t, l.a.Regras.CompactacaoLinhas); ok {
				e.Poupaveis += n - int64(utf8.RuneCountInString(c))
			}
		}
		e.Tokens = car / l.a.Regras.CarPorToken
		e.Poupaveis /= l.a.Regras.CarPorToken
		l.evs = append(l.evs, e)
	}
}

// comandoDe acha o comando nos três formatos: cmd, command ou dentro de um script.
func comandoDe(tipo, args string) (cmd string) {
	if tipo == "custom_tool_call" {
		if m := cmdNoScript.FindStringSubmatch(args); m != nil {
			return comum.Texto([]byte(m[1]))
		}
		return ""
	}
	if !strings.HasPrefix(args, "{") {
		return ""
	}
	comum.Percorrer([]byte(args), func(k string, v []byte) {
		if k != "cmd" && k != "command" {
			return
		}
		if v[0] == '[' {
			comum.Percorrer(v, func(_ string, v []byte) { cmd = comum.Texto(v) })
			return
		}
		cmd = comum.Texto(v)
	})
	return cmd
}

func textos(v []byte) (ts []string) {
	switch {
	case len(v) == 0:
	case v[0] == '"':
		ts = append(ts, comum.Texto(v))
	case v[0] == '[':
		comum.Percorrer(v, func(_ string, v []byte) {
			if v[0] == '{' {
				comum.Percorrer(v, func(k string, v []byte) {
					if k == "text" {
						ts = append(ts, comum.Texto(v))
					}
				})
			}
		})
	}
	return ts
}
