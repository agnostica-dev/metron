// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"metron.agnostica.dev/adaptadores/claudecode"
	"metron.agnostica.dev/adaptadores/codex"
	"metron.agnostica.dev/adaptadores/varios"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
)

const nomePlugin = "metron"

// agentes reúne os leitores de todos os agentes conhecidos.
func agentes(r *nucleo.Regras) (*varios.Adaptador, *claudecode.Adaptador, *codex.Adaptador, error) {
	cc, err := claudecode.Novo(r)
	if err != nil {
		return nil, nil, nil, err
	}
	cx, err := codex.Novo(r)
	if err != nil {
		return nil, nil, nil, err
	}
	return varios.Novo(cc, cx), cc, cx, nil
}

// medirTudo lê os logs e credita a economia dos avisos guardados.
func medirTudo(r *nucleo.Regras, p *local.Pasta, projeto string, agora time.Time) (*nucleo.Medicao, []local.Evento, error) {
	a, cc, cx, err := agentes(r)
	if err != nil {
		return nil, nil, err
	}
	fontes, erroFontes := a.Fontes()
	if erroFontes != nil && len(fontes) == 0 {
		return nil, nil, erroFontes
	}
	var usadas []nucleo.Fonte
	for _, f := range fontes {
		if strings.Contains(strings.ToLower(f.Projeto), strings.ToLower(projeto)) {
			usadas = append(usadas, f)
		}
	}
	if len(usadas) == 0 {
		return nil, nil, fmt.Errorf("nenhum log encontrado do Claude Code (%s) nem do Codex (%s)", cc.Raiz, cx.Raiz)
	}
	m := nucleo.Medir(a, usadas, r, agora, time.Local)
	m.Avisos = append(append(m.Avisos, cc.Avisos...), cx.Avisos...)
	if erroFontes != nil {
		m.Avisos = append(m.Avisos, fmt.Sprintf("nem todos os logs foram encontrados: %v", erroFontes))
	}
	es, quebradas, err := p.Eventos()
	if err != nil {
		m.Avisos = append(m.Avisos, fmt.Sprintf("avisos guardados não lidos por inteiro: %v", err))
	}
	if quebradas > 0 {
		m.Avisos = append(m.Avisos, fmt.Sprintf("%d registros de aviso ilegíveis", quebradas))
	}
	if n, ultima := p.Falhas(agora); n > 0 {
		m.Avisos = append(m.Avisos, fmt.Sprintf("o plugin falhou %d vezes nos últimos 30 dias; a última: %s", n, ultima))
	}
	local.Creditar(m, es)
	return m, es, nil
}

type entradaGancho struct {
	Evento   string `json:"hook_event_name"`
	Conversa string `json:"session_id"`
	Log      string `json:"transcript_path"`
	Origem   string `json:"source"`
	Motivo   string `json:"reason"`
}

// gancho atende o Claude Code. Nunca interrompe a conversa: uma falha fica
// guardada e aparece no relatório.
func gancho(in io.Reader, out io.Writer, volta bool) {
	p, err := local.Abrir()
	if err != nil {
		return
	}
	defer func() {
		if x := recover(); x != nil {
			p.RegistrarFalha(fmt.Errorf("falha interna: %v", x))
		}
	}()
	var e entradaGancho
	if err := json.NewDecoder(in).Decode(&e); err != nil {
		p.RegistrarFalha(fmt.Errorf("entrada ilegível: %w", err))
		return
	}
	msg, err := atender(p, e, volta, time.Now())
	if err != nil {
		p.RegistrarFalha(err)
		return
	}
	if msg != "" {
		// systemMessage aparece só para o usuário; não entra no contexto nem gasta tokens.
		_ = json.NewEncoder(out).Encode(map[string]string{"systemMessage": msg})
	}
}

func atender(p *local.Pasta, e entradaGancho, volta bool, agora time.Time) (string, error) {
	soma := sha256.Sum256([]byte(filepath.Dir(e.Log)))
	ev := local.Evento{Quando: agora.UTC(), Conversa: e.Conversa, Pasta: hex.EncodeToString(soma[:6])}
	switch {
	case volta && os.Getenv(varExecucao) != "": // logo no começo, para não confundir com outra execução
		ev.Tipo, ev.Execucao = local.Ligacao, os.Getenv(varExecucao)
		return "", p.Gravar(ev)
	case volta && (semTela() || e.Origem != "resume"):
		return "", nil
	case volta:
		ev.Momento = "volta"
		return avisar(p, e, ev, agora)
	case e.Evento == "SessionEnd" && e.Motivo == "clear":
		ev.Tipo = local.FimClear
		return "", p.Gravar(ev)
	case e.Evento == "SessionStart" && e.Origem == "clear":
		ev.Tipo = local.Inicio
		return "", p.Gravar(ev)
	case e.Evento == "SessionStart":
		if agora.Sub(p.Estado().CalculadoEm) < time.Hour {
			return "", nil
		}
		return "", recalcular(p, agora)
	case e.Evento == "Stop" && semTela(): // automação: ninguém leria o aviso
		return "", nil
	case e.Evento == "Stop":
		lim, errLim := avisoDeLimite(p, agora)
		msg, err := avisar(p, e, ev, agora)
		if errLim != nil { // uma falha não esconde o outro aviso
			p.RegistrarFalha(errLim)
		}
		if err != nil && lim != "" {
			p.RegistrarFalha(err)
			err = nil
		}
		return strings.TrimSpace(lim + " " + msg), err
	}
	return "", nil
}

func recalcular(p *local.Pasta, agora time.Time) error {
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return err
	}
	m, es, err := medirTudo(r, p, "", agora)
	if err != nil {
		return err
	}
	if err := p.Avaliar(m, es, r, agora.UTC()); err != nil {
		return err
	}
	if _, err := registrar(p, m, agora); err != nil {
		return err
	}
	// Sem internet não é falha: tenta de novo na próxima, e o relatório mostra a situação.
	_ = selar(p, es, agora, 15*time.Second)
	_ = enviarDados(p, m, agora, 10*time.Second)
	_ = enviarAoTime(p, m, agora, 10*time.Second)
	if _, err := exportarOtel(p, m, agora, 10*time.Second); err != nil {
		p.RegistrarFalha(fmt.Errorf("OpenTelemetry: %w", err))
	}
	return nil
}

func avisar(p *local.Pasta, e entradaGancho, ev local.Evento, agora time.Time) (string, error) {
	if os.Getenv("METRON_SO_MEDIR") != "" { // análises do QAgente: só mede
		return "", nil
	}
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return "", err
	}
	st := p.Estado()
	if st.CalculadoEm.IsZero() {
		if ev.Momento != "" { // a medição completa já roda em segundo plano
			return "", nil
		}
		if err := recalcular(p, agora); err != nil {
			return "", err
		}
		st = p.Estado()
	}
	if st.Pedidos < r.Aviso.Referencia || st.Longo < r.Aviso.MinimoFracao {
		return "", nil
	}
	a, err := claudecode.Novo(r)
	if err != nil {
		return "", err
	}
	// O Claude Code grava o log em paralelo: às vezes a última resposta ainda não chegou.
	var c nucleo.Estado
	ok := false
	for tentativa := 0; ; tentativa++ {
		l, err := a.Ler(nucleo.Fonte{Caminho: e.Log})
		if err != nil {
			return "", err
		}
		if c, ok = nucleo.EstadoDe(l); !c.Incompleto || tentativa == 10 || ev.Momento != "" {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !ok {
		return "", nil
	}
	pr, ok := r.PrecoDe(c.Modelo, c.Contexto, c.Rapido)
	if !ok {
		return "", nil // o relatório já avisa sobre modelo sem preço
	}
	d := r.Decidir(pr, &c)
	if ev.Momento != "" {
		d = r.DecidirNaVolta(pr, &c, agora)
	}
	if !d.Pergunta {
		return "", nil
	}
	es, _, err := p.Eventos()
	if err != nil {
		return "", err
	}
	if !local.SituacaoDe(es).Ligado {
		return "", nil
	}
	ev.Tipo, ev.Contexto, ev.Tarefa = local.Aviso, c.Contexto, c.Tarefa.UnixMilli()
	for _, x := range es {
		if x.Tipo != local.Aviso || x.Conversa != ev.Conversa || x.Momento != ev.Momento {
			continue
		}
		// Uma vez por tarefa; na volta, uma vez por pausa.
		if ev.Momento == "" && x.Tarefa == ev.Tarefa || ev.Momento != "" && x.Quando.After(c.Ultimo) {
			return "", nil
		}
	}
	if err := p.Gravar(ev); err != nil {
		return "", err
	}
	return mensagem(&c, d, ev.Momento != ""), nil
}

func mensagem(c *nucleo.Estado, d nucleo.Decisao, volta bool) string {
	ctx := num(float64(c.Contexto), 0)
	if volta {
		return fmt.Sprintf("Conversa longa: %s tokens de contexto, e o cache expirou na pausa. Custo estimado dos próximos %d pedidos: continuar, US$ %s; "+
			"resumir com /compact, US$ %s; começar do zero com /clear, US$ %s. Se a etapa anterior terminou, este é um bom momento para recomeçar.",
			ctx, d.Pedidos, num(d.Continuar, 2), num(d.Resumo, 2), num(d.Zerar, 2))
	}
	custos := fmt.Sprintf("Custo estimado dos próximos %d pedidos: reler tudo, US$ %s; resumir e recomeçar, US$ %s.", d.Pedidos, num(d.Continuar, 2), num(d.Resumo, 2))
	switch c.Teste {
	case nucleo.Reprovado:
		return fmt.Sprintf("Conversa longa: %s tokens de contexto. %s O último teste falhou: termine a correção antes de resumir. Depois, use /compact.", ctx, custos)
	case nucleo.Aprovado:
		custos += " O último teste ou commit deu certo."
	}
	return fmt.Sprintf("Conversa longa: %s tokens de contexto. %s Esta etapa terminou? Para seguir no mesmo assunto, use /compact. Para um assunto novo, /clear. Se não terminou, continue normalmente.", ctx, custos)
}

func comandoAviso(args []string) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	op := "situacao"
	if len(args) > 0 {
		op = args[0]
	}
	switch op {
	case "ligar":
		err = p.Gravar(local.Evento{Tipo: local.Ligado, Quando: time.Now().UTC()})
	case "desligar":
		err = p.Gravar(local.Evento{Tipo: local.Desligado, Quando: time.Now().UTC(), Motivo: "desligado pelo usuário"})
	case "situacao":
	default:
		return fmt.Errorf("use: aviso ligar, aviso desligar ou aviso situacao")
	}
	if err != nil {
		return err
	}
	fmt.Println(situacaoTexto(p))
	return nil
}

func situacaoTexto(p *local.Pasta) string {
	es, _, _ := p.Eventos()
	s := local.SituacaoDe(es)
	if _, err := os.Stat(filepath.Join(p.Dir, "plugin")); err != nil {
		return "Aviso de contexto longo: não instalado."
	}
	if !s.Ligado {
		return fmt.Sprintf("Aviso de contexto longo: desligado em %s (%s).", s.Desde.Local().Format("02/01/2006"), s.Motivo)
	}
	return "Aviso de contexto longo: ligado."
}

func arquivosDoPlugin(bin string, avisaTroca bool) map[string]any {
	g := func(assincrono bool, args ...string) []any {
		h := map[string]any{"type": "command", "command": strings.Join(append([]string{`"` + bin + `" gancho`}, args...), " "), "timeout": 30}
		if runtime.GOOS == "windows" { // sem interpretador: o PowerShell não roda um caminho entre aspas
			h["command"], h["args"] = bin, append([]string{"gancho"}, args...)
		}
		if assincrono {
			h["async"] = true
		}
		return []any{h}
	}
	modelo := []any{map[string]any{"hooks": g(false, "modelo")}}
	ganchos := map[string]any{
		"Stop":             []any{map[string]any{"hooks": g(false)}},
		"SessionEnd":       []any{map[string]any{"hooks": g(false)}},
		"UserPromptSubmit": modelo,
		"SessionStart": []any{map[string]any{"matcher": "clear", "hooks": g(false)},
			map[string]any{"matcher": "startup|resume", "hooks": g(false, "volta")},
			map[string]any{"hooks": g(false, "modelo")},
			map[string]any{"matcher": "startup|resume", "hooks": g(true)}}}
	if avisaTroca {
		ganchos["PreModelSwitch"], ganchos["PostModelSwitch"] = modelo, modelo
	}
	autor := map[string]any{"name": marca}
	desc := "Mede tokens, avisa quando o contexto longo fica caro e mostra a economia."
	return map[string]any{
		".claude-plugin/marketplace.json": map[string]any{"name": nomePlugin, "owner": autor,
			"plugins": []any{map[string]any{"name": nomePlugin, "source": "./" + nomePlugin, "description": desc}}},
		nomePlugin + "/.claude-plugin/plugin.json": map[string]any{"name": nomePlugin, "version": versao, "description": desc, "author": autor},
		nomePlugin + "/hooks/hooks.json":           map[string]any{"hooks": ganchos},
	}
}

func claude(args ...string) error {
	c := exec.Command("claude", args...)
	if b, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("claude %s: %w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(b)))
	}
	return nil
}

func instalar() error {
	if _, err := exec.LookPath("claude"); err != nil {
		return errors.New("o comando claude não foi encontrado; instale o Claude Code e rode de novo")
	}
	if err := migrar(); err != nil {
		return err
	}
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	eu, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(eu)
	if err != nil {
		return err
	}
	bin := filepath.Join(p.Dir, "bin", programa())
	if err := os.MkdirAll(filepath.Dir(bin), 0o700); err != nil {
		return err
	}
	// Grava ao lado e troca: não falha se o programa antigo estiver em uso.
	if err := os.WriteFile(bin+".novo", b, 0o700); err != nil {
		return err
	}
	if runtime.GOOS == "windows" { // lá, o programa em uso pode ser renomeado, mas não substituído
		_ = os.Remove(bin + ".antigo")
		_ = os.Rename(bin, bin+".antigo")
	}
	if err := os.Rename(bin+".novo", bin); err != nil {
		return err
	}
	if err := programaAntigo(bin); err != nil {
		return err
	}
	raiz := filepath.Join(p.Dir, "plugin")
	for nome, v := range arquivosDoPlugin(bin, claudeAvisaTroca()) {
		j, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		f := filepath.Join(raiz, filepath.FromSlash(nome))
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(f, j, 0o600); err != nil {
			return err
		}
	}
	// Remove a instalação anterior, se houver; na primeira vez, não existe.
	_ = claude("plugin", "uninstall", nomePlugin+"@"+nomePlugin)
	_ = claude("plugin", "marketplace", "remove", nomePlugin)
	if err := claude("plugin", "marketplace", "add", raiz); err != nil {
		return err
	}
	return claude("plugin", "install", nomePlugin+"@"+nomePlugin)
}

func desinstalar() error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	if err := desligarLimites(p); err != nil { // devolve a barra de status da pessoa
		return err
	}
	if err := claude("plugin", "uninstall", nomePlugin+"@"+nomePlugin); err != nil {
		return err
	}
	if err := claude("plugin", "marketplace", "remove", nomePlugin); err != nil {
		return err
	}
	return errors.Join(os.RemoveAll(filepath.Join(p.Dir, "plugin")), os.RemoveAll(filepath.Join(p.Dir, "bin")), removerAtalho())
}
