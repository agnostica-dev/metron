// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"metron.agnostica.dev/adaptadores/claudecode"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
)

// programa é o nome do executável instalado.
func programa() string {
	if runtime.GOOS == "windows" {
		return nomePlugin + ".exe"
	}
	return nomePlugin
}

// comandoDaBarra usa "~" sem aspas: funciona no sh, no Git Bash e no PowerShell, mesmo com
// espaço no nome da pasta do usuário.
func comandoDaBarra() string { return "~/.metron/bin/" + programa() + " linha" }

func ajustesDoClaude() (string, error) {
	base := os.Getenv("CLAUDE_CONFIG_DIR")
	if base == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(h, ".claude")
	}
	return filepath.Join(base, "settings.json"), nil
}

type campo struct {
	nome  string
	valor json.RawMessage
}

// lerCampos mantém a ordem e o conteúdo de cada ajuste do usuário.
func lerCampos(b []byte) (cs []campo, err error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.Join(errors.New("não é um objeto JSON"), err)
	}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, err
		}
		c := campo{nome: k.(string)}
		if err := d.Decode(&c.valor); err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("há texto depois do fim")
	}
	return cs, nil
}

func escreverCampos(cs []campo) ([]byte, error) {
	var b, r bytes.Buffer
	b.WriteByte('{')
	for i, c := range cs {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := json.Marshal(c.nome)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(c.valor)
	}
	b.WriteByte('}')
	if err := json.Indent(&r, b.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	r.WriteByte('\n')
	return r.Bytes(), nil
}

// trocarBarra muda só a barra de status nos ajustes do Claude Code e devolve a anterior.
// f recebe a atual (nil se não houver) e devolve a nova (nil para tirar).
func trocarBarra(f func(json.RawMessage) (json.RawMessage, error)) error {
	arq, err := ajustesDoClaude()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(arq); err == nil {
		arq = real // quem guarda os ajustes em outra pasta continua com o atalho
	}
	modo := fs.FileMode(0o600)
	b, err := os.ReadFile(arq)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(arq), 0o700); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if x, err := os.Stat(arq); err == nil {
		modo = x.Mode().Perm()
	}
	cs, err := lerCampos(b)
	if err != nil {
		return fmt.Errorf("ajustes do Claude Code ilegíveis em %s; nada foi alterado: %w", arq, err)
	}
	const chave = "statusLine"
	var atual json.RawMessage
	pos := -1
	for i := range cs {
		if cs[i].nome == chave {
			atual, pos = cs[i].valor, i
		}
	}
	nova, err := f(atual)
	if err != nil {
		return err
	}
	switch {
	case bytes.Equal(nova, atual):
		return nil
	case nova == nil:
		cs = append(cs[:pos], cs[pos+1:]...)
	case pos < 0:
		cs = append(cs, campo{chave, nova})
	default:
		cs[pos].valor = nova
	}
	if b, err = escreverCampos(cs); err != nil {
		return err
	}
	return local.Trocar(arq, b, modo)
}

func comandoEm(barra json.RawMessage) string {
	var x struct {
		Comando string `json:"command"`
	}
	_ = json.Unmarshal(barra, &x)
	return x.Comando
}

func eNossa(barra json.RawMessage) bool {
	c := comandoEm(barra)
	return c == comandoDaBarra() || c == barraAntiga
}

func ligarLimites(p *local.Pasta, pct float64) error {
	if _, err := os.Stat(filepath.Join(p.Dir, "bin", programa())); err != nil {
		return errors.New("instale antes: rode o programa com instalar")
	}
	c, err := p.LerLimites()
	if err != nil {
		return err
	}
	c.Ligado, c.Pct = true, pct
	return trocarBarra(func(atual json.RawMessage) (json.RawMessage, error) {
		if !eNossa(atual) {
			c.Barra = atual
		}
		// Guarda a anterior antes de trocar: uma falha no meio não a perde.
		if err := p.SalvarLimites(c); err != nil {
			return nil, err
		}
		if eNossa(atual) {
			return atual, nil
		}
		return barraCom(atual, comandoDaBarra())
	})
}

// barraCom troca só o comando: mantém espaçamento e intervalo escolhidos pela pessoa.
func barraCom(atual json.RawMessage, comando string) (json.RawMessage, error) {
	cs := []campo{{"type", json.RawMessage(`"command"`)}}
	var err error
	if len(atual) > 0 && atual[0] == '{' {
		if cs, err = lerCampos(atual); err != nil {
			return nil, err
		}
	}
	cmd, err := json.Marshal(comando)
	if err != nil {
		return nil, err
	}
	achou := false
	for i := range cs {
		if cs[i].nome == "command" {
			cs[i].valor, achou = cmd, true
		}
	}
	if !achou {
		cs = append(cs, campo{"command", cmd})
	}
	return escreverCampos(cs)
}

func desligarLimites(p *local.Pasta) error {
	c, err := p.LerLimites()
	if err != nil {
		return err
	}
	if err := trocarBarra(func(atual json.RawMessage) (json.RawMessage, error) {
		if !eNossa(atual) { // a pessoa já trocou por outra: fica a dela
			return atual, nil
		}
		return c.Barra, nil
	}); err != nil {
		return err
	}
	c.Ligado, c.Barra = false, nil
	return p.SalvarLimites(c)
}

func nomeDaJanela(min int64) string {
	switch {
	case min == 7*24*60:
		return "semanal"
	case min%(24*60) == 0:
		return fmt.Sprintf("de %d dias", min/(24*60))
	case min%60 == 0:
		return fmt.Sprintf("de %d horas", min/60)
	}
	return fmt.Sprintf("de %d minutos", min)
}

// horaOuDia mostra o dia quando não é hoje.
func horaOuDia(t, agora time.Time) string {
	t, agora = t.Local(), agora.Local()
	if t.Format(time.DateOnly) == agora.Format(time.DateOnly) {
		return t.Format("15:04")
	}
	return t.Format("02/01 15:04")
}

func textoDaJanela(l *nucleo.Limite, agora time.Time) string {
	t := fmt.Sprintf("limite %s: %s%% usado, renova às %s", nomeDaJanela(l.Minutos), num(math.Floor(l.Pct), 0), horaOuDia(l.Renova, agora))
	switch {
	case l.Pct >= 100:
		t += "; esgotado"
	case !l.Acaba.IsZero() && l.Acaba.After(agora):
		t += "; no ritmo atual, acaba às " + horaOuDia(l.Acaba, agora)
	}
	return t
}

// linha atende a barra de status: guarda o limite informado e mostra a barra da pessoa,
// ou uma própria, se ela não tinha nenhuma. Nunca chama a rede.
func linha(in io.Reader, out io.Writer) error {
	b, err := io.ReadAll(io.LimitReader(in, 4<<20))
	if err != nil {
		return err
	}
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	agora := time.Now()
	c, err := p.LerLimites()
	if err != nil {
		p.RegistrarFalha(err)
	}
	as, err := p.Leituras()
	if err != nil {
		p.RegistrarFalha(err)
	}
	for _, a := range lerDaBarra(b, agora) {
		novo := true
		for i := len(as) - 1; i >= 0; i-- {
			if u := &as[i]; u.Agente == a.Agente && u.Minutos == a.Minutos {
				novo = u.Pct != a.Pct || !u.Renova.Equal(a.Renova) || agora.Sub(u.Quando) >= 5*time.Minute
				break
			}
		}
		if novo {
			if err := p.GuardarLeitura(a); err != nil {
				p.RegistrarFalha(err)
			}
			as = append(as, a)
		}
	}
	if cmd := comandoEm(c.Barra); cmd != "" {
		e := interpretador(cmd)
		e.Stdin, e.Stdout, e.Stderr = bytes.NewReader(b), out, os.Stderr
		err := e.Run()
		var x *exec.ExitError
		if errors.As(err, &x) {
			return codigoDeSaida(max(x.ExitCode(), 1))
		}
		return err
	}
	var ts []string
	for _, l := range nucleo.SituacaoDosLimites(as, agora) {
		if l.Agente == claudecode.Agente {
			ts = append(ts, textoDaJanela(&l, agora))
		}
	}
	if len(ts) > 0 {
		t := strings.Join(ts, " | ")
		_, err = fmt.Fprintln(out, strings.ToUpper(t[:1])+t[1:])
	}
	return err
}

// interpretador roda o comando da pessoa como o Claude Code rodaria.
func interpretador(cmd string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		if b, err := exec.LookPath("bash"); err == nil {
			return exec.Command(b, "-c", cmd)
		}
		return exec.Command("powershell", "-NoProfile", "-Command", cmd)
	}
	return exec.Command("sh", "-c", cmd)
}

func lerDaBarra(b []byte, agora time.Time) (as []nucleo.Amostra) {
	type janela struct {
		Pct    *float64 `json:"used_percentage"`
		Renova float64  `json:"resets_at"`
	}
	var x struct {
		Limites struct {
			Cinco  *janela `json:"five_hour"`
			Semana *janela `json:"seven_day"`
		} `json:"rate_limits"`
	}
	if json.Unmarshal(b, &x) != nil {
		return nil
	}
	for _, v := range []struct {
		j *janela
		m int64
	}{{x.Limites.Cinco, 300}, {x.Limites.Semana, 10080}} {
		if v.j == nil || v.j.Pct == nil {
			continue
		}
		a := nucleo.Amostra{Agente: claudecode.Agente, Minutos: v.m, Pct: *v.j.Pct, Renova: time.Unix(int64(v.j.Renova), 0).UTC(), Quando: agora.UTC()}
		if a.Pct >= 0 && a.Renova.After(agora) {
			as = append(as, a)
		}
	}
	return as
}

// avisoDeLimite avisa uma vez por janela, quando o agente termina (decisões 24B e 31A).
func avisoDeLimite(p *local.Pasta, agora time.Time) (string, error) {
	c, err := p.LerLimites()
	if err != nil || !c.Ligado || os.Getenv("METRON_SO_MEDIR") != "" {
		return "", err
	}
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return "", err
	}
	as, err := p.Leituras()
	if err != nil {
		return "", err
	}
	var es []local.Evento
	lidos := false
	var ts []string
	for _, l := range nucleo.SituacaoDosLimites(as, agora) {
		perto := !l.Acaba.IsZero() && l.Acaba.Sub(agora) <= time.Duration(r.Limites.AntesDeAcabar)*time.Minute
		if l.Agente != claudecode.Agente || l.Pct < c.Pct && !perto {
			continue
		}
		if !lidos {
			if es, _, err = p.Eventos(); err != nil {
				return "", err
			}
			lidos = true
		}
		janela := fmt.Sprintf("%s %d %d", l.Agente, l.Minutos, l.Renova.Round(10*time.Minute).Unix())
		ja := false
		for _, e := range es {
			ja = ja || e.Tipo == local.AvisoLimite && e.Janela == janela
		}
		if ja {
			continue
		}
		if err := p.Gravar(local.Evento{Tipo: local.AvisoLimite, Quando: agora.UTC(), Janela: janela}); err != nil {
			return "", err
		}
		t := textoDaJanela(&l, agora)
		ts = append(ts, strings.ToUpper(t[:1])+t[1:]+".")
	}
	return strings.Join(ts, " "), nil
}

var errUsoLimites = errors.New("use: limites ligar [--em PORCENTAGEM], limites desligar ou limites situacao")

func comandoLimites(args []string) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return err
	}
	op := "situacao"
	if len(args) > 0 {
		op, args = args[0], args[1:]
	}
	switch {
	case op == "ligar" && (len(args) == 0 || len(args) == 2 && args[0] == "--em"):
		pct := r.Limites.Aviso
		if len(args) == 2 {
			if pct, err = strconv.ParseFloat(strings.TrimSuffix(strings.Replace(args[1], ",", ".", 1), "%"), 64); err != nil || !(pct >= 1 && pct <= 99) {
				return errors.New("a porcentagem precisa ficar entre 1 e 99")
			}
		}
		if err := ligarLimites(p, pct); err != nil {
			return err
		}
		fmt.Println("Vale para as próximas conversas do Claude Code. A barra de status que você já usava continua aparecendo.")
	case op == "desligar" && len(args) == 0:
		if err := desligarLimites(p); err != nil {
			return err
		}
	case op == "situacao" && len(args) == 0:
	default:
		return errUsoLimites
	}
	fmt.Println(situacaoDosLimites(p))
	return nil
}

func situacaoDosLimites(p *local.Pasta) string {
	c, err := p.LerLimites()
	if err != nil {
		return "Aviso de limite do plano: parado. " + err.Error()
	}
	if !c.Ligado {
		return "Aviso de limite do plano: desligado. Para ligar: ~/.metron/bin/" + programa() + " limites ligar"
	}
	t := fmt.Sprintf("Aviso de limite do plano: ligado, a partir de %s%%.", num(c.Pct, 0))
	arq, err := ajustesDoClaude()
	if err == nil {
		b, _ := os.ReadFile(arq)
		var x struct {
			Barra json.RawMessage `json:"statusLine"`
		}
		if json.Unmarshal(b, &x) == nil && !eNossa(x.Barra) {
			t += " Atenção: a barra de status foi trocada e o limite não está sendo lido; ligue de novo."
		}
	}
	return t
}

// textoDosLimites é a parte do relatório em texto sobre limites, bloqueios e tempo de resposta.
func textoDosLimites(ls []nucleo.Limite, bs []nucleo.Bloqueio, vs []nucleo.Velocidade, situacao string, nomes bool, agora time.Time) string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("\nLIMITES DO PLANO [medido]")
	for i := range ls {
		p("  %s, %s", ls[i].Agente, textoDaJanela(&ls[i], agora))
	}
	p("  %s", situacao)
	p("  Bloqueios por limite atingido: %d", len(bs))
	for i := range bs {
		k := len(bs) - 1 - i
		if i == 5 {
			p("    ... e mais %d (veja o relatório)", len(bs)-i)
			break
		}
		x := &bs[k]
		l := fmt.Sprintf("    %s, %s: nas 5 horas anteriores, %d %s e US$ %s", x.Quando.Local().Format("02/01/2006 15:04"), x.Agente, x.Pedidos, plural(x.Pedidos, "pedido", "pedidos"), num(x.USD, 2))
		if x.USD > 0 {
			quem := "uma só conversa"
			if nomes {
				quem = "uma conversa de " + x.Projeto
			}
			l += fmt.Sprintf("; %s%% em contexto longo, %s%% em %s", num(100*x.Longo, 0), num(100*x.Maior, 0), quem)
		}
		p("%s", l)
	}
	p("\nTEMPO DE RESPOSTA POR TAMANHO DE CONTEXTO [medido]")
	if len(vs) == 0 {
		p("  Ainda não há respostas suficientes para comparar.")
		return b.String()
	}
	p("  Mediana das respostas curtas, do recebimento até o fim. O tempo também varia com o servidor.")
	for _, v := range vs {
		p("  %s", v.Modelo)
		for _, f := range v.Faixas {
			if f.Segundos > 0 {
				p("    %s: %s s em %d respostas", nomeDaFaixa(f), num(f.Segundos, 1), f.Respostas)
			}
			if f.SegRefeito > 0 {
				p("    %s, com o cache refeito: %s s em %d respostas", nomeDaFaixa(f), num(f.SegRefeito, 1), f.Refeitas)
			}
		}
	}
	return b.String()
}

func plural(n int64, um, varios string) string {
	if n == 1 {
		return um
	}
	return varios
}

func nomeDaFaixa(f nucleo.FaixaDeContexto) string {
	switch {
	case f.De == 0:
		return fmt.Sprintf("até %d mil tokens", f.Ate/1000)
	case f.Ate == 0:
		return fmt.Sprintf("mais de %d mil tokens", f.De/1000)
	}
	return fmt.Sprintf("de %d a %d mil tokens", f.De/1000, f.Ate/1000)
}
