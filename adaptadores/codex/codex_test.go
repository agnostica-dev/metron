// SPDX-License-Identifier: FSL-1.1-ALv2

package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"metron.agnostica.dev/adaptadores/claudecode"
	"metron.agnostica.dev/adaptadores/varios"
	"metron.agnostica.dev/nucleo"
)

func linha(s int, tipo, corpo string) string {
	return fmt.Sprintf(`{"timestamp":"2026-12-10T10:%02d:%02d.000Z","type":"%s","payload":%s}`, s/60, s%60, tipo, corpo) + "\n"
}
func usoJSON(e, c, o int) string {
	return fmt.Sprintf(`{"input_tokens":%d,"cached_input_tokens":%d,"output_tokens":%d,"reasoning_output_tokens":1,"total_tokens":%d}`, e, c, o, e+o)
}
func conta(s int, total, ultimo string) string {
	return linha(s, "event_msg", `{"type":"token_count","info":{"total_token_usage":`+total+`,"last_token_usage":`+ultimo+`}}`)
}

// antiga imita o formato sem token_usage_record: o uso só aparece depois dos resultados.
func antiga(id, origem string) string {
	m := `{"id":"` + id + `","cwd":"/srv/x"`
	if origem != "" {
		m += `,"forked_from_id":"` + origem + `"`
	}
	return linha(0, "session_meta", m+`}`) +
		linha(1, "turn_context", `{"model":"gpt-6.2-sol"}`) +
		linha(2, "event_msg", `{"type":"task_started","turn_id":"t1"}`) +
		linha(2, "event_msg", `{"type":"user_message","message":"oi"}`) +
		linha(2, "event_msg", `{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"text","text":"oi"}]}}`) +
		linha(3, "response_item", `{"type":"function_call","name":"shell","call_id":"a","arguments":"{\"command\":[\"bash\",\"-lc\",\"npm test --token=segredo\"]}"}`) +
		linha(4, "response_item", `{"type":"function_call_output","call_id":"a","output":"`+strings.Repeat("abcd", 100)+`"}`) +
		conta(5, usoJSON(1000, 0, 50), usoJSON(1000, 0, 50)) +
		conta(5, usoJSON(1000, 0, 50), usoJSON(1000, 0, 50)) + // repetição
		conta(6, usoJSON(3000, 900, 80), usoJSON(2000, 900, 30)) +
		linha(7, "event_msg", `{"type":"task_complete","turn_id":"t1"}`)
}

func grava(t *testing.T, raiz, nome, s string) {
	t.Helper()
	p := filepath.Join(raiz, "sessions/2026/12/10", "rollout-2026-12-10T"+nome+".jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func medir(t *testing.T, raiz string) *nucleo.Relatorio {
	t.Helper()
	r, err := nucleo.CarregarRegras()
	if err != nil {
		t.Fatal(err)
	}
	a := &Adaptador{Raiz: raiz, Regras: r}
	fs, err := a.Fontes()
	if err != nil {
		t.Fatal(err)
	}
	return nucleo.Medir(a, fs, r, time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), time.UTC).Relatorio(0)
}

func TestFormatoAntigo(t *testing.T) {
	raiz := t.TempDir()
	grava(t, raiz, "10-a", antiga("s1", ""))
	r := medir(t, raiz)
	if g := r.Geral; g.Pedidos != 2 || g.Tokens != [5]int64{2100, 80, 0, 0, 900} || len(r.Tarefas) != 1 {
		t.Fatalf("%+v tarefas %d", g, len(r.Tarefas))
	}
	// A saída do comando entra no segundo pedido, não no que a pediu.
	if len(r.Saidas) != 1 || r.Saidas[0].Comando != "npm" && r.Saidas[0].Comando != "npm test" || r.Saidas[0].Tokens != 100 {
		t.Fatalf("%+v", r.Saidas)
	}
	if u := r.Saidas[0].USD; u < 100*2/1e6-1e-12 || u > 100*2/1e6+1e-12 {
		t.Fatalf("valor da saída: %v", u)
	}
	if c := r.Conferencia; c.Conversas != 1 || c.Divergentes != 0 || c.Iguais != 1 || c.PrecoConferido != 0 {
		t.Fatalf("%+v", c)
	}
}

// A cópia antiga repete a conversa inteira: os pedidos repetidos contam uma vez.
func TestCopiaAntigaNaoContaDuasVezes(t *testing.T) {
	raiz := t.TempDir()
	grava(t, raiz, "10-a", antiga("s1", ""))
	grava(t, raiz, "11-b", antiga("s2", "s1")+conta(60, usoJSON(7000, 2900, 90), usoJSON(4000, 2000, 10)))
	if g := medir(t, raiz).Geral; g.Pedidos != 3 || g.Tokens != [5]int64{4100, 90, 0, 0, 2900} {
		t.Fatalf("%+v", g)
	}
	// Duas conversas diferentes com números iguais são duas conversas.
	raiz = t.TempDir()
	grava(t, raiz, "10-a", antiga("s1", ""))
	grava(t, raiz, "11-b", antiga("s2", ""))
	if g := medir(t, raiz).Geral; g.Pedidos != 4 {
		t.Fatalf("%+v", g)
	}
}

// Um pedido sumiu do log, mas está no total: aparece como pedido interno.
func TestTotalMaiorQueOLog(t *testing.T) {
	raiz := t.TempDir()
	grava(t, raiz, "10-a", antiga("s1", "")+conta(60, usoJSON(9000, 900, 180), usoJSON(1000, 0, 50)))
	r := medir(t, raiz)
	quer := (5000*2 + 50*10) / 1e6
	if d := r.Internos - quer; d > 1e-12 || d < -1e-12 || r.Conferencia.Divergentes != 0 {
		t.Fatalf("internos %v, esperado %v", r.Internos, quer)
	}
}

func TestResumoPedidoOuAutomatico(t *testing.T) {
	r, _ := nucleo.CarregarRegras()
	for nome, c := range map[string]struct {
		meio string
		auto bool
	}{
		"pedido":     {linha(9, "event_msg", `{"type":"task_started","turn_id":"t2"}`) + linha(10, "compacted", `{"message":"x"}`) + linha(11, "event_msg", `{"type":"task_complete","turn_id":"t2"}`), false},
		"automático": {linha(9, "event_msg", `{"type":"task_started","turn_id":"t2"}`) + linha(10, "compacted", `{"message":"x"}`) + linha(11, "event_msg", `{"type":"user_message","message":"b"}`) + linha(12, "event_msg", `{"type":"task_complete","turn_id":"t2"}`), true},
	} {
		raiz := t.TempDir()
		grava(t, raiz, "10-a", antiga("s1", "")+c.meio)
		a := &Adaptador{Raiz: raiz, Regras: r}
		fs, _ := a.Fontes()
		l, err := a.Ler(fs[0])
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range l.Fios[0] {
			if e.Tipo == nucleo.Compactou {
				n++
				if e.Automatica != c.auto {
					t.Errorf("%s: automática=%v", nome, e.Automatica)
				}
			}
		}
		if n != 1 {
			t.Errorf("%s: %d resumos", nome, n)
		}
	}
}

func TestFaixaSemPrecoNaoEAdivinhada(t *testing.T) {
	raiz := t.TempDir()
	grava(t, raiz, "10-a", strings.Replace(antiga("s1", ""), `{"type":"task_started"`, `{"type":"thread_settings_applied","thread_settings":{"service_tier":"ultrafast"}}}`+"\n"+`{"timestamp":"2026-12-10T10:00:02Z","type":"event_msg","payload":{"type":"task_started"`, 1))
	r := medir(t, raiz)
	if r.Geral.Custo != 0 || r.SemPreco["gpt-6.2-sol (ultrafast)"] != 2 {
		t.Fatalf("%+v %v", r.Geral, r.SemPreco)
	}
}

// Os dois agentes na mesma máquina: somas separadas e projeto com o mesmo nome.
func TestDoisAgentes(t *testing.T) {
	rx, rc := t.TempDir(), t.TempDir()
	grava(t, rx, "10-a", antiga("s1", ""))
	p := filepath.Join(rc, "-srv-x", "s1.jsonl") // mesmo identificador de propósito
	os.MkdirAll(filepath.Dir(p), 0o700)
	os.WriteFile(p, []byte(`{"type":"assistant","timestamp":"2026-12-10T10:00:00Z","message":{"id":"m","model":"claude-opus-5-5","usage":{"input_tokens":1000000},"content":[]}}`+"\n"), 0o600)
	r, _ := nucleo.CarregarRegras()
	v := varios.Novo(&claudecode.Adaptador{Raiz: rc, Regras: r}, &Adaptador{Raiz: rx, Regras: r})
	fs, err := v.Fontes()
	if err != nil {
		t.Fatal(err)
	}
	m := nucleo.Medir(v, fs, r, time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), time.UTC)
	x := m.Relatorio(0)
	if x.Agente != "Claude Code e Codex" || len(x.Agentes) != 2 || x.Agentes[0].Nome != "Claude Code" || x.Agentes[0].Custo != 4 || x.Agentes[1].Pedidos != 2 || len(x.Conversas) != 2 || len(x.Projetos) != 1 {
		t.Fatalf("%+v", x.Agentes)
	}
	if p := m.PerfilDesde(time.Time{}, "Claude Code"); p.Pedidos != 1 {
		t.Fatalf("o aviso do Claude Code contou o uso do Codex: %+v", p)
	}
}

func FuzzLer(f *testing.F) {
	f.Add(antiga("s1", ""))
	f.Add(linha(0, "session_meta", `{"id":"a","source":{"subagent":{}}}`) + linha(1, "token_usage_record", `{"usage":{"input_tokens":9},"thread_token_usage":null}`) + linha(2, "compacted", `{}`))
	r, _ := nucleo.CarregarRegras()
	f.Fuzz(func(t *testing.T, s string) {
		l := &leitor{a: &Adaptador{Regras: r}, sai: &nucleo.Leitura{}}
		for _, x := range strings.Split(s, "\n") {
			if strings.TrimSpace(x) != "" {
				l.linha([]byte(x))
			}
		}
	})
}
