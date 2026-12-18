// SPDX-License-Identifier: FSL-1.1-ALv2

// Package claudecode lê os logs locais do Claude Code, somente leitura.
package claudecode

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"metron.agnostica.dev/adaptadores/comum"
	"metron.agnostica.dev/nucleo"
)

// Adaptador aponta para a pasta de projetos do Claude Code.
type Adaptador struct {
	Raiz   string
	Regras *nucleo.Regras
	Avisos []string
}

// Novo localiza a pasta padrão ou a de CLAUDE_CONFIG_DIR.
func Novo(r *nucleo.Regras) (*Adaptador, error) {
	base := os.Getenv("CLAUDE_CONFIG_DIR")
	if base == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		base = filepath.Join(h, ".claude")
	}
	return &Adaptador{Raiz: filepath.Join(base, "projects"), Regras: r}, nil
}

// Agente é o nome usado nos relatórios.
const Agente = "Claude Code"

func (a *Adaptador) Nome() string { return Agente }

// Fontes lista os logs do mais antigo ao mais novo: em conversas copiadas,
// o pedido conta na original.
func (a *Adaptador) Fontes() ([]nucleo.Fonte, error) {
	type item struct {
		f nucleo.Fonte
		t time.Time
	}
	var itens []item
	casa, _ := os.UserHomeDir()
	err := filepath.WalkDir(a.Raiz, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == a.Raiz {
				return err
			}
			a.Avisos = append(a.Avisos, fmt.Sprintf("pasta sem acesso: %v", err))
			return nil
		}
		if d.IsDir() || filepath.Ext(p) != ".jsonl" {
			return nil
		}
		rel, err := filepath.Rel(a.Raiz, p)
		if err != nil {
			return err
		}
		partes := strings.Split(filepath.ToSlash(rel), "/")
		if len(partes) < 2 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			a.Avisos = append(a.Avisos, fmt.Sprintf("arquivo sem acesso: %v", err))
			return nil
		}
		// <projeto>/<conversa>.jsonl ou <projeto>/<conversa>/subagents/*.jsonl
		itens = append(itens, item{nucleo.Fonte{Caminho: p, Projeto: comum.NomeDoProjeto(partes[0], casa),
			Conversa: strings.TrimSuffix(partes[1], ".jsonl"), Subagente: len(partes) > 2}, info.ModTime()})
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	sort.Slice(itens, func(i, j int) bool {
		if !itens[i].t.Equal(itens[j].t) {
			return itens[i].t.Before(itens[j].t)
		}
		return itens[i].f.Caminho < itens[j].f.Caminho
	})
	fontes := make([]nucleo.Fonte, len(itens))
	for i := range itens {
		fontes[i] = itens[i].f
	}
	return fontes, err
}

type uso struct {
	entrada, saida, escrita, escrita1h, leitura int64
	rapido                                      bool
}

type linha struct {
	tipo, sub, quando, agente, uuid string
	pasta, entrada, erro            string
	lateral, meta, resumo, auto     bool
	id, modelo                      string
	uso                             *uso
	conteudo, porModelo             []byte
}

type bloco struct {
	tipo, id, nome, deQuem, texto string
	entrada, conteudo             []byte
	erro                          bool
}

func decodificar(b []byte) (d linha, ok bool) {
	ok = comum.Percorrer(b, func(k string, v []byte) {
		switch k {
		case "type":
			d.tipo = comum.Texto(v)
		case "subtype":
			d.sub = comum.Texto(v)
		case "timestamp":
			d.quando = comum.Texto(v)
		case "agentId":
			d.agente = comum.Texto(v)
		case "uuid":
			d.uuid = comum.Texto(v)
		case "cwd":
			d.pasta = comum.Texto(v)
		case "error":
			d.erro = comum.Texto(v)
		case "entrypoint":
			d.entrada = comum.Texto(v)
		case "isSidechain":
			d.lateral = comum.Verdade(v)
		case "isMeta":
			d.meta = comum.Verdade(v)
		case "isCompactSummary":
			d.resumo = comum.Verdade(v)
		case "modelUsage":
			d.porModelo = v
		case "compactMetadata":
			comum.Percorrer(v, func(k string, v []byte) {
				if k == "trigger" {
					d.auto = comum.Texto(v) != "manual"
				}
			})
		case "message":
			if v[0] == '{' && !comum.Percorrer(v, d.mensagem) {
				d.tipo = "quebrada"
			}
		}
	})
	return d, ok && d.tipo != "quebrada"
}

func (d *linha) mensagem(k string, v []byte) {
	switch k {
	case "id":
		d.id = comum.Texto(v)
	case "model":
		d.modelo = comum.Texto(v)
	case "content":
		d.conteudo = v
	case "usage":
		if v[0] != '{' {
			return
		}
		u := &uso{}
		d.uso = u
		comum.Percorrer(v, func(k string, v []byte) {
			switch k {
			case "input_tokens":
				u.entrada = comum.Inteiro(v)
			case "output_tokens":
				u.saida = comum.Inteiro(v)
			case "cache_creation_input_tokens":
				u.escrita = comum.Inteiro(v)
			case "cache_read_input_tokens":
				u.leitura = comum.Inteiro(v)
			case "speed":
				u.rapido = comum.Texto(v) == "fast"
			case "cache_creation":
				comum.Percorrer(v, func(k string, v []byte) {
					if k == "ephemeral_1h_input_tokens" {
						u.escrita1h = comum.Inteiro(v)
					}
				})
			}
		})
	}
}

// Ler traduz um arquivo. Mesmo com erro, devolve o que já foi lido.
func (a *Adaptador) Ler(f nucleo.Fonte) (*nucleo.Leitura, error) {
	arq, err := os.Open(f.Caminho)
	if err != nil {
		return nil, err
	}
	defer arq.Close()
	l := &leitor{a: a, sai: &nucleo.Leitura{Principal: -1}, fios: map[string]int{}, pedidos: map[string]*nucleo.Pedido{}, escondidos: map[string]string{}, entrou: map[string]time.Time{}, partiu: map[string]time.Time{},
		principal: !strings.Contains(filepath.ToSlash(f.Caminho), "/subagents/")}
	err = comum.Linhas(arq, l.linha)
	return l.sai, err
}

type leitor struct {
	a          *Adaptador
	sai        *nucleo.Leitura
	fios       map[string]int
	pedidos    map[string]*nucleo.Pedido
	principal  bool
	escondidos map[string]string // comandos cujo resultado precisa ser lido na saída
	entrou     map[string]time.Time
	partiu     map[string]time.Time // por pedido: quando o modelo recebeu o que respondeu
}

func (l *leitor) add(chave string, e nucleo.Evento) {
	i, ok := l.fios[chave]
	if !ok {
		i = len(l.sai.Fios)
		l.fios[chave] = i
		if chave == "" {
			l.sai.Principal = i
		}
		l.sai.Fios = append(l.sai.Fios, nil)
	}
	l.sai.Fios[i] = append(l.sai.Fios[i], e)
}

func (l *leitor) linha(b []byte) {
	if b = bytes.TrimSpace(b); b[0] != '{' {
		if comum.FimValor(b, 0) != len(b) {
			l.sai.Ilegiveis++
		}
		return
	}
	d, ok := decodificar(b)
	if !ok {
		l.sai.Ilegiveis++
		return
	}
	if l.sai.Pasta == "" {
		l.sai.Pasta = d.pasta
	}
	// "sdk-cli", "sdk-py", "sdk-ts" e as ações do GitHub rodam sem ninguém na conversa.
	if strings.HasPrefix(d.entrada, "sdk") || strings.HasSuffix(d.entrada, "action") {
		l.sai.SemTela = true
	}
	fio := d.agente
	if fio == "" && d.lateral {
		fio = "lateral"
	}
	quando, _ := time.Parse(time.RFC3339Nano, d.quando)
	switch {
	case d.tipo == "cost-state":
		c := &nucleo.CustoDoAgente{PorModelo: map[string]nucleo.UsoDoAgente{}}
		comum.Percorrer(d.porModelo, func(modelo string, v []byte) {
			var u nucleo.UsoDoAgente
			comum.Percorrer(v, func(k string, v []byte) {
				switch k {
				case "costUSD":
					u.USD = comum.Decimal(v)
				case "webSearchRequests":
					u.Buscas = comum.Inteiro(v)
				case "inputTokens":
					u.Tokens[nucleo.Ent] = comum.Inteiro(v)
				case "outputTokens":
					u.Tokens[nucleo.Sai] = comum.Inteiro(v)
				case "cacheCreationEphemeral5mInputTokens":
					u.Tokens[nucleo.W5] = comum.Inteiro(v)
				case "cacheCreationEphemeral1hInputTokens":
					u.Tokens[nucleo.W1] = comum.Inteiro(v)
				case "cacheReadInputTokens":
					u.Tokens[nucleo.Lei] = comum.Inteiro(v)
				}
			})
			c.PorModelo[modelo] = u
		})
		l.sai.Custo = c // acumulado: vale o último
	case d.tipo == "system" && d.sub == "compact_boundary":
		l.add(fio, nucleo.Evento{Tipo: nucleo.Compactou, Quando: quando, Automatica: d.auto})
	case d.tipo == "assistant" && d.uso != nil && d.modelo != "<synthetic>":
		l.pedido(fio, &d, quando)
	case d.tipo == "assistant" && d.erro == "rate_limit" && !quando.IsZero():
		l.sai.Bloqueios = append(l.sai.Bloqueios, quando)
		delete(l.entrou, fio)
	case d.tipo == "user" && len(d.conteudo) > 0:
		l.entrou[fio] = quando
		l.usuario(fio, &d, quando)
	}
}

func (l *leitor) pedido(fio string, d *linha, quando time.Time) {
	id := d.id
	if id == "" {
		id = d.uuid
	}
	p := l.pedidos[id]
	if p == nil {
		mod := d.modelo
		if mod == "" {
			mod = "?"
		}
		p = &nucleo.Pedido{ID: id, Modelo: mod, Quando: quando}
		l.pedidos[id] = p
		if t := l.entrou[fio]; !t.IsZero() {
			l.partiu[id] = t
			delete(l.entrou, fio)
		}
		l.add(fio, nucleo.Evento{Tipo: nucleo.Chamada, Quando: quando, Pedido: p})
	}
	if t, ok := l.partiu[id]; ok && !quando.IsZero() { // cada parte da resposta traz a hora em que terminou
		p.Espera = max(p.Espera, quando.Sub(t))
	}
	// O log repete o mesmo pedido em várias linhas: vale o maior valor, nunca a soma.
	u := d.uso
	p.Entrada = max(p.Entrada, u.entrada)
	p.Saida = max(p.Saida, u.saida)
	p.Escrita1h = max(p.Escrita1h, u.escrita1h)
	p.Escrita5m = max(p.Escrita5m, u.escrita-u.escrita1h)
	p.Leitura = max(p.Leitura, u.leitura)
	p.Rapido = p.Rapido || u.rapido
	for _, b := range blocos(d.conteudo) {
		if b.tipo != "tool_use" || slices.ContainsFunc(p.Ferramentas, func(f nucleo.Ferramenta) bool { return f.ID == b.id }) {
			continue
		}
		f := nucleo.Ferramenta{ID: b.id, Hash: comum.HashDe([]byte(b.nome), comum.Canonico(b.entrada))}
		if b.nome == "Bash" || b.nome == "PowerShell" {
			cmd := ""
			comum.Percorrer(b.entrada, func(k string, v []byte) {
				if k == "command" {
					cmd = comum.Texto(v)
				}
			})
			f.Comando, f.Conclui = comum.Programa(cmd), comum.ConclusaoDe(cmd)
			if f.Conclui == nucleo.Incerto {
				l.escondidos[b.id] = cmd
			}
		}
		p.Ferramentas = append(p.Ferramentas, f)
	}
}

func (l *leitor) usuario(fio string, d *linha, quando time.Time) {
	achou := false
	for _, b := range blocos(d.conteudo) {
		if b.tipo != "tool_result" {
			continue
		}
		achou = true
		e := nucleo.Evento{Tipo: nucleo.Resultado, Quando: quando, FerramentaID: b.deQuem, Erro: b.erro, Conteudo: comum.HashDe(b.conteudo)}
		var car int64
		ts := textos(b.conteudo)
		if cmd, ok := l.escondidos[b.deQuem]; ok {
			e.Prova = comum.ProvaDe(cmd, ts)
			delete(l.escondidos, b.deQuem)
		}
		for _, t := range ts {
			n := int64(utf8.RuneCountInString(t))
			car += n
			if c, ok := nucleo.Compactar(t, l.a.Regras.CompactacaoLinhas); ok {
				e.Poupaveis += n - int64(utf8.RuneCountInString(c))
			}
		}
		e.Tokens = car / l.a.Regras.CarPorToken
		e.Poupaveis /= l.a.Regras.CarPorToken
		l.add(fio, e)
	}
	if achou || d.meta {
		return
	}
	// Resumo de compactação e comandos de limpeza não são pedidos do usuário.
	t := comum.Texto(d.conteudo)
	comando := strings.HasPrefix(t, "<local-command") || strings.HasPrefix(t, "<command-name>/compact<") || strings.HasPrefix(t, "<command-name>/clear<")
	tarefa := l.principal && fio == "" && !d.resumo && !comando
	l.add(fio, nucleo.Evento{Tipo: nucleo.Usuario, Quando: quando, Tarefa: tarefa})
}

func blocos(c []byte) (bs []bloco) {
	if len(c) == 0 || c[0] != '[' {
		return nil
	}
	comum.Percorrer(c, func(_ string, v []byte) {
		if v[0] != '{' {
			return
		}
		var b bloco
		comum.Percorrer(v, func(k string, v []byte) {
			switch k {
			case "type":
				b.tipo = comum.Texto(v)
			case "id":
				b.id = comum.Texto(v)
			case "name":
				b.nome = comum.Texto(v)
			case "input":
				b.entrada = v
			case "tool_use_id":
				b.deQuem = comum.Texto(v)
			case "content":
				b.conteudo = v
			case "text":
				b.texto = comum.Texto(v)
			case "is_error":
				b.erro = comum.Verdade(v)
			}
		})
		bs = append(bs, b)
	})
	return bs
}

func textos(c []byte) []string {
	if len(c) > 0 && c[0] == '"' {
		return []string{comum.Texto(c)}
	}
	var t []string
	for _, b := range blocos(c) {
		if b.texto != "" {
			t = append(t, b.texto)
		}
	}
	return t
}
