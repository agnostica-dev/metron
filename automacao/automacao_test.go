// SPDX-License-Identifier: FSL-1.1-ALv2

package automacao

import (
	"slices"
	"testing"
	"time"

	"metron.agnostica.dev/extrato"
	"metron.agnostica.dev/nucleo"
)

func TestComModelo(t *testing.T) {
	for _, c := range []struct {
		args   []string
		modelo string
		quer   []string
		ok     bool
	}{
		{[]string{"/usr/bin/claude", "-p", "--model", "a", "oi"}, "claude-haiku-5-5", []string{"/usr/bin/claude", "-p", "--model", "claude-haiku-5-5", "oi"}, true},
		{[]string{"claude", "-p", "use --model x", "--", "--model", "z"}, "claude-haiku-5-5", []string{"claude", "--model", "claude-haiku-5-5", "-p", "use --model x", "--", "--model", "z"}, true},
		{[]string{"codex", "--search", "exec", "-m", "a", "oi"}, "gpt-6-luna", []string{"codex", "--search", "exec", "-m", "gpt-6-luna", "oi"}, true},
		{[]string{"codex", "exec", "oi"}, "gpt-6-luna", []string{"codex", "exec", "--model", "gpt-6-luna", "oi"}, true},
		{[]string{"codex", "exec", "oi"}, "claude-haiku-5-5", []string{"codex", "exec", "oi"}, false},
		{[]string{"./rotina.sh"}, "gpt-6-luna", []string{"./rotina.sh"}, false},
	} {
		orig := slices.Clone(c.args)
		g, _, ok := ComModelo(c.args, c.modelo)
		if ok != c.ok || ok && !slices.Equal(g, c.quer) || !ok && !slices.Equal(g, c.args) || !slices.Equal(orig, c.args) {
			t.Errorf("%v: %v %v", c.args, g, ok)
		}
	}
	if _, env, ok := ComModelo([]string{"./rotina.sh"}, "claude-haiku-5-5"); !ok || env[0] != "ANTHROPIC_MODEL=claude-haiku-5-5" {
		t.Error(env, ok)
	}
}

func TestGastoNaHoraLocal(t *testing.T) {
	sp := time.FixedZone("SP", -3*3600)
	u := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.UTC) }
	rs := []extrato.Rodada{
		{Nome: "a", Inicio: u(1, 2), USD: 1},  // ainda 30/11 em São Paulo
		{Nome: "a", Inicio: u(1, 4), USD: 2},  // 1/12
		{Nome: "a", Inicio: u(16, 2), USD: 4}, // 15/12
		{Nome: "a", Inicio: u(16, 4), USD: 8},
		{Nome: "b", Inicio: u(16, 5), USD: 16},
	}
	if d, m := Gasto(rs, "a", u(16, 12).In(sp)); d != 8 || m != 14 {
		t.Error(d, m)
	}
	l := Limite{Dia: 8, Mes: 20}
	if l.Estourou(7.99, 14) != "" || l.Estourou(8, 14) != "do dia" || l.Estourou(1, 20) != "do mês" || (Limite{}).Estourou(1e9, 1e9) != "" {
		t.Error("limite")
	}
}

func TestAnormal(t *testing.T) {
	r, err := nucleo.CarregarRegras()
	if err != nil {
		t.Fatal(err)
	}
	var rs []extrato.Rodada
	for i := range 4 {
		rs = append(rs, extrato.Rodada{Nome: "a", USD: float64(i + 1)})
	}
	if _, s := Anormal(rs, "a", 999, r); s {
		t.Error("avisou com histórico pequeno")
	}
	// falhas, impedidas e outras automações não entram na conta
	rs = append(rs, extrato.Rodada{Nome: "a", USD: 900, Codigo: 1}, extrato.Rodada{Nome: "b", USD: 900}, extrato.Rodada{Nome: "a", Impedida: true}, extrato.Rodada{Nome: "a", USD: 5})
	if v, s := Anormal(rs, "a", 15, r); !s || v != 5 {
		t.Error(v, s)
	}
	if _, s := Anormal(rs, "a", 14.9, r); s {
		t.Error("avisou antes de 5 vezes a mediana")
	}
}

func TestResumir(t *testing.T) {
	agora := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	s := Resumir([]extrato.Rodada{{Nome: "a", USD: 2, Inicio: agora}, {Nome: "a", USD: 4, Codigo: 1, Inicio: agora, Alertas: []string{"x"}}, {Nome: "a", Impedida: true, Codigo: 75, Inicio: agora}, {Nome: "b", USD: 9, Inicio: agora}}, nil, agora)
	if len(s) != 2 || s[0].Nome != "b" || s[1].Execucoes != 2 || s[1].Certas != 1 || s[1].Impedidas != 1 || s[1].Media != 3 || s[1].PorSucesso != 6 || s[1].Dia != 6 || s[1].Alertas != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestAtribuir(t *testing.T) {
	a, o := Aberta{ID: "1", Pasta: "/x/p"}, Aberta{ID: "2", Pasta: "/x"}
	ts := []nucleo.Trecho{{Conversa: "ligada", Pasta: "/fora"}, {Conversa: "dentro", Pasta: "/x/p/sub", SemTela: true}, {Conversa: "parecida", Pasta: "/x/p2", SemTela: true}, {Conversa: "pessoa", Pasta: "/x/p"}, {Conversa: "alheia", Pasta: "/x/p", SemTela: true}}
	m, inc := Atribuir(ts, a, map[string]string{"ligada": "1", "alheia": "2"}, nil)
	if len(m) != 2 || m[0].Conversa != "ligada" || m[1].Conversa != "dentro" || inc {
		t.Fatal(m, inc)
	}
	if _, inc = Atribuir(ts, a, nil, []Aberta{a, o}); !inc {
		t.Error("não marcou a dúvida")
	}
}
