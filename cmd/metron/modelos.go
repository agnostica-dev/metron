// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"metron.agnostica.dev/adaptadores/comum"
	"metron.agnostica.dev/envio"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/projeto"
)

type entradaModelo struct {
	Evento   string `json:"hook_event_name"`
	Conversa string `json:"session_id"`
	Log      string `json:"transcript_path"`
	Pasta    string `json:"cwd"`
	Modelo   string `json:"model"`
	Para     string `json:"to_model"`
	Pedido   string `json:"requested_model"`
}

// regraDeModelo junta a lista do time (decisão 37C) e a do projeto, no metron.toml (43F e 43G).
// As duas precisam permitir. Em dúvida ou falha, deixa passar e registra.
type regraDeModelo struct {
	time    *envio.Politica
	nome    string
	projeto *projeto.Politica
	erroArq error
}

func (r regraDeModelo) vazia() bool {
	return r.time == nil && r.erroArq == nil && (r.projeto == nil || len(r.projeto.Modelos) == 0)
}

// barra diz por que o modelo não pode ser usado; aviso, por que merece um aviso.
func (r regraDeModelo) julgar(m string) (barra, aviso string) {
	if r.time != nil && !r.time.Permite(m) {
		barra = fmt.Sprintf("O modelo %s não está na lista do time %s. Modelos permitidos: %s.", m, r.nome, strings.Join(r.time.Modelos, ", "))
	}
	if p := r.projeto; p != nil && !p.Permite(m) {
		t := fmt.Sprintf("O modelo %s não está na política deste projeto (%s). Modelos permitidos: %s.", m, nivelDoProjeto(p), strings.Join(p.Modelos, ", "))
		if p.Barrar && barra == "" {
			barra = t
		} else if !p.Barrar {
			aviso = t
		}
	}
	return barra, aviso
}

func nivelDoProjeto(p *projeto.Politica) string {
	if p.Dados == "" {
		return "metron.toml"
	}
	return "dados " + p.Dados
}

// ganchoModelo barra ou avisa modelo fora das regras. Só age em mensagem nova ou troca de modelo;
// nunca no meio de um trabalho.
func ganchoModelo(in io.Reader, out io.Writer) {
	p, err := local.Abrir()
	if err != nil {
		return
	}
	defer func() {
		if x := recover(); x != nil {
			p.RegistrarFalha(fmt.Errorf("falha interna: %v", x))
		}
	}()
	if os.Getenv("METRON_SO_MEDIR") != "" {
		return
	}
	var e entradaModelo
	if err := json.NewDecoder(in).Decode(&e); err != nil {
		p.RegistrarFalha(fmt.Errorf("entrada ilegível: %w", err))
		return
	}
	var r regraDeModelo
	nova := ""
	if c := clienteDoTime(p); c != nil {
		if a, err := c.Ler(); err != nil {
			p.RegistrarFalha(err)
		} else if c.Ligada(&a) {
			if a.Politica.Barrar && len(a.Politica.Modelos) > 0 {
				r.time, r.nome = &a.Politica, a.Time
			}
			if e.Evento == "SessionStart" && a.PoliticaIA != nil && a.Ciencia != a.PoliticaIA.Versao && avisarUmaVezPorDia(p, "politica-ia") {
				nova = fmt.Sprintf("O time %s publicou a política de IA, versão %d. Para ler e registrar que leu: ~/.metron/bin/metron time politica", a.Time, a.PoliticaIA.Versao)
			}
			if e.Evento == "SessionStart" {
				if m := lembreteDeCaso(p, &a, e.Pasta); m != "" {
					nova = strings.TrimSpace(nova + "\n" + m)
				}
			}
		}
	}
	r.projeto, r.erroArq = projeto.Achar(e.Pasta)
	var resp map[string]any
	if !r.vazia() {
		if resp, err = decidirModelo(p, e, r, time.Now()); err != nil {
			p.RegistrarFalha(err)
		}
	}
	if nova != "" { // só no início da conversa, que nunca barra
		if m, _ := resp["systemMessage"].(string); m != "" {
			nova = m + "\n" + nova
		}
		if resp == nil {
			resp = map[string]any{}
		}
		resp["systemMessage"] = nova
	}
	if resp != nil {
		_ = json.NewEncoder(out).Encode(resp)
	}
}

// avisarUmaVezPorDia evita repetir o mesmo lembrete em cada conversa aberta.
func avisarUmaVezPorDia(p *local.Pasta, nome string) bool {
	arq := filepath.Join(p.Dir, nome+".avisado")
	hoje := time.Now().Format(time.DateOnly)
	if b, err := os.ReadFile(arq); err == nil && string(b) == hoje {
		return false
	}
	_ = local.Trocar(arq, []byte(hoje), 0o600)
	return true
}

func decidirModelo(p *local.Pasta, e entradaModelo, r regraDeModelo, agora time.Time) (map[string]any, error) {
	ev := local.Evento{Quando: agora.UTC(), Conversa: e.Conversa, Tipo: local.ForaDaRegra}
	if r.projeto != nil {
		ev.Nivel = r.projeto.Dados
	}
	switch e.Evento {
	case "SessionStart", "PostModelSwitch":
		m := e.Modelo
		if e.Evento == "PostModelSwitch" {
			m = e.Para
		}
		var err error
		if m != "" {
			err = guardarModelo(p, e.Conversa, m)
		}
		if r.erroArq != nil && e.Evento == "SessionStart" {
			return map[string]any{"systemMessage": "A política deste projeto não foi aplicada: " + r.erroArq.Error() + ". Corrija o arquivo; rode metron verificar para conferir."}, errors.Join(err, r.erroArq)
		}
		if m != "" && e.Evento == "SessionStart" {
			if b, a := r.julgar(m); b != "" {
				return map[string]any{"systemMessage": b + " Troque com /model antes de enviar a primeira mensagem."}, err
			} else if a != "" {
				return map[string]any{"systemMessage": a}, err
			}
		}
		return nil, err
	case "PreModelSwitch":
		// Com apelido ("haiku"), o Claude Code pergunta também pelo modelo reserva, de outra família.
		// Recusar o reserva impediria a troca para um modelo permitido; se ele entrar em uso, a
		// próxima mensagem é barrada.
		if e.Para == "" || !strings.Contains(e.Para, e.Pedido) {
			return nil, nil
		}
		if b, a := r.julgar(e.Para); b != "" {
			ev.Momento = "barrado"
			// Curto: o Claude Code guarda esta linha na conversa.
			motivo := "fora da política do projeto"
			if r.time != nil && !r.time.Permite(e.Para) {
				motivo = "fora da lista do time " + r.nome
			}
			return map[string]any{"decision": "block", "reason": motivo}, p.Gravar(ev)
		} else if a != "" {
			ev.Momento = "avisado"
			return map[string]any{"systemMessage": a}, p.Gravar(ev)
		}
	case "UserPromptSubmit":
		m := modeloAtual(p, e.Conversa, e.Log)
		if m == "" {
			return nil, nil
		}
		b, a := r.julgar(m)
		if b != "" {
			ev.Momento = "barrado"
			return map[string]any{"decision": "block", "reason": b + " Apague o texto da caixa, troque com /model e envie de novo."}, p.Gravar(ev)
		}
		if a != "" && primeiroAviso(p, e.Conversa, m) {
			ev.Momento = "avisado"
			return map[string]any{"systemMessage": a}, p.Gravar(ev)
		}
	}
	return nil, nil
}

// primeiroAviso evita repetir o mesmo aviso a cada mensagem da conversa.
func primeiroAviso(p *local.Pasta, conversa, modelo string) bool {
	arq, ok := arquivoDoModelo(p, conversa)
	if !ok {
		return true
	}
	marca := arq + ".avisado"
	if b, err := os.ReadFile(marca); err == nil && string(b) == modelo {
		return false
	}
	_ = local.Trocar(marca, []byte(modelo), 0o600)
	return true
}

var idDeConversa = regexp.MustCompile(`^[A-Za-z0-9-]{1,80}$`)

func arquivoDoModelo(p *local.Pasta, conversa string) (string, bool) {
	return filepath.Join(p.Dir, "modelos", conversa), idDeConversa.MatchString(conversa)
}

func guardarModelo(p *local.Pasta, conversa, modelo string) error {
	arq, ok := arquivoDoModelo(p, conversa)
	if !ok {
		return nil
	}
	dir := filepath.Dir(arq)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	velhos, _ := os.ReadDir(dir)
	for _, v := range velhos {
		if x, err := v.Info(); err == nil && time.Since(x.ModTime()) > 30*24*time.Hour {
			os.Remove(filepath.Join(dir, v.Name()))
		}
	}
	return local.Trocar(arq, []byte(modelo), 0o600)
}

// modeloAtual usa a informação mais recente: a última troca ou a última resposta no log.
func modeloAtual(p *local.Pasta, conversa, log string) string {
	m, quando := ultimoModeloDoLog(log)
	if arq, ok := arquivoDoModelo(p, conversa); ok {
		if x, err := os.Stat(arq); err == nil && !x.ModTime().Before(quando) {
			if b, err := os.ReadFile(arq); err == nil && len(b) > 0 {
				return string(b)
			}
		}
	}
	return m
}

const fimDoLog = 1 << 20

func ultimoModeloDoLog(log string) (modelo string, quando time.Time) {
	f, err := os.Open(log)
	if err != nil {
		return "", quando
	}
	defer f.Close()
	if x, err := f.Stat(); err == nil && x.Size() > fimDoLog {
		if _, err := f.Seek(-fimDoLog, io.SeekEnd); err != nil {
			return "", quando
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, fimDoLog))
	if err != nil {
		return "", quando
	}
	ls := bytes.Split(b, []byte("\n"))
	for i := len(ls) - 1; i >= 0; i-- {
		l := bytes.TrimSpace(ls[i])
		if len(l) == 0 || l[0] != '{' || !bytes.Contains(l, []byte(`"assistant"`)) {
			continue
		}
		var tipo, mod string
		var hora time.Time
		lateral := false
		if !comum.Percorrer(l, func(k string, v []byte) {
			switch k {
			case "type":
				tipo = comum.Texto(v)
			case "isSidechain":
				lateral = comum.Verdade(v)
			case "timestamp":
				hora, _ = time.Parse(time.RFC3339Nano, comum.Texto(v))
			case "message":
				if v[0] == '{' {
					comum.Percorrer(v, func(k string, v []byte) {
						if k == "model" {
							mod = comum.Texto(v)
						}
					})
				}
			}
		}) || tipo != "assistant" || lateral || mod == "" || mod == "<synthetic>" {
			continue
		}
		return mod, hora
	}
	return "", quando
}

var versaoDoClaude = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)

// claudeAvisaTroca diz se a versão instalada conhece os ganchos de troca de modelo (2.1.251).
// Versões antigas poderiam recusar o arquivo inteiro de ganchos.
func claudeAvisaTroca() bool {
	b, err := exec.Command("claude", "--version").Output()
	if err != nil {
		return false
	}
	v := versaoDoClaude.FindStringSubmatch(strings.TrimSpace(string(b)))
	if v == nil {
		return false
	}
	n := 0
	for _, x := range v[1:] {
		i, err := strconv.Atoi(x)
		if err != nil || i > 9999 {
			return false
		}
		n = n*10000 + i
	}
	return n >= 2*10000*10000+1*10000+251
}

func textoDaPolitica(p envio.Politica) string {
	if p.Modelos == nil {
		return ""
	}
	t := "Modelos permitidos pelo gestor: " + strings.Join(p.Modelos, ", ") + "."
	if p.Barrar {
		t += " O plugin barra mensagens novas em outro modelo."
	}
	return t
}
