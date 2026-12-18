// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"math"
	"strings"
	"testing"
	"time"
)

func regras(t testing.TB) *Regras {
	r, err := CarregarRegras()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPrecoPorModelo(t *testing.T) {
	r := regras(t)
	for _, c := range []struct {
		m    string
		ctx  int64
		rap  bool
		ent  float64
		acha bool
	}{
		{"claude-opus-5-5", 0, false, 4, true}, {"claude-opus-5-5[1m]", 0, false, 4, true},
		{"claude-opus-5-5", 0, true, 8, true}, {"claude-opus-5-20260101", 0, false, 5, true},
		{"claude-haiku-4-5-20251001", 0, false, 1, true}, {"claude-sonnet-4-20250514", 0, false, 3, true},
		{"claude-haiku-5-5", 100000, false, .1, true}, {"claude-haiku-5-5", 100001, false, .5, true},
		{"gpt-6.2-sol", 272000, false, 2, true}, {"gpt-6.2-sol", 272001, false, 4, true}, {"gpt-6-sol-2026-10-01", 0, true, 4, true}, {"gpt-6.2-sol-codex", 0, false, 0, false}, {"gpt-6.4-sol", 0, false, 0, false},
		{"claude-opus-4-9", 0, false, 0, false}, {"claude-opus-55", 0, false, 0, false}, {"gpt-9", 0, false, 0, false}, {"", 0, false, 0, false},
	} {
		p, ok := r.PrecoDe(c.m, c.ctx, c.rap)
		if ok != c.acha || math.Abs(p.Entrada-c.ent) > 1e-12 {
			t.Errorf("%q: %v %v", c.m, p.Entrada, ok)
		}
	}
}

func TestSaidaEmContextoLongoTemFatorProprio(t *testing.T) {
	p, _ := regras(t).PrecoDe("gpt-6.2-sol", 300000, false)
	if p.Saida != 15 || p.Leitura != .2 || p.Escrita5m != 5 {
		t.Errorf("%+v", p)
	}
}

func TestTodoModeloTemPrecoCompleto(t *testing.T) {
	for k, p := range regras(t).Modelos {
		if p.Entrada <= 0 || p.Saida <= p.Entrada || p.Escrita5m <= p.Entrada || p.Escrita1h <= p.Escrita5m || p.Leitura <= 0 || p.Leitura >= p.Entrada {
			t.Errorf("%s incompleto: %+v", k, p)
		}
	}
}

func TestCompactar(t *testing.T) {
	c, ok := Compactar("inicio\n"+strings.Repeat("carregando modulo\n", 50)+"fim", 3)
	if !ok || c != "inicio\ncarregando modulo\n[linha acima repetida mais 49 vezes]\nfim" {
		t.Fatalf("%v %q", ok, c)
	}
	for _, s := range []string{"", "a", "a\na", "a\nb\nc", "x\nx\nx"} {
		if c, ok := Compactar(s, 3); ok || c != s {
			t.Errorf("não deveria mudar %q", s)
		}
	}
	// Texto que já contém a marca: fica como está.
	s := strings.Repeat("uma linha qualquer bem comprida\n", 9) + "[linha acima repetida mais 2 vezes]"
	if _, ok := Compactar(s, 3); ok {
		t.Error("compactou texto ambíguo")
	}
}

func FuzzCompactacaoSemPerda(f *testing.F) {
	f.Add("a\na\na\na\nb")
	f.Add("[linha acima repetida mais 3 vezes]\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n")
	f.Add("\r\n\r\n\r\n\xff\xff\n\xff\xff\n\xff\xff\n")
	f.Fuzz(func(t *testing.T, s string) {
		s = s + "\n" + strings.Repeat(s+"\n", 4) + strings.Repeat("linha igual muito longa mesmo\n", len(s)%7)
		if c, ok := Compactar(s, 3); ok && (Reconstruir(c) != s || len(c) >= len(s)) {
			t.Fatalf("perda em %q", s)
		}
	})
}

type falso struct{ l *Leitura }

func (falso) Nome() string                  { return "falso" }
func (falso) Fontes() ([]Fonte, error)      { return nil, nil }
func (f falso) Ler(Fonte) (*Leitura, error) { return f.l, nil }

var t0 = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func ped(id string, s int, e, o, w5, w1, l int64, fs ...Ferramenta) Evento {
	q := t0.Add(time.Duration(s) * time.Second)
	return Evento{Tipo: Chamada, Quando: q, Pedido: &Pedido{ID: id, Modelo: "claude-opus-5-5", Quando: q, Entrada: e, Saida: o, Escrita5m: w5, Escrita1h: w1, Leitura: l, Ferramentas: fs}}
}
func usr(s int) Evento {
	return Evento{Tipo: Usuario, Tarefa: true, Quando: t0.Add(time.Duration(s) * time.Second)}
}
func medir(t *testing.T, fios ...[]Evento) *Relatorio {
	return Medir(falso{&Leitura{Fios: fios}}, []Fonte{{Projeto: "p", Conversa: "c"}}, regras(t), t0, time.UTC).Relatorio(0)
}
func igual(t *testing.T, n string, a, b float64) {
	t.Helper()
	if math.Abs(a-b) > 1e-9 {
		t.Errorf("%s: obtido %v, esperado %v", n, a, b)
	}
}

func TestCustoECausas(t *testing.T) {
	igual(t, "custo", medir(t, []Evento{ped("a", 0, 1000, 1000, 1000, 1000, 1000)}).Geral.Custo, .0372)
	g := medir(t, []Evento{ped("a", 0, 0, 0, 100000, 0, 0), ped("b", 400, 0, 0, 100000, 0, 0)}).Geral
	igual(t, "pausa", g.Evitavel[Pausa], .48)
	g = medir(t, []Evento{ped("a", 0, 0, 0, 100000, 0, 0), ped("b", 100, 0, 0, 100000, 0, 0)}).Geral
	igual(t, "sem pausa", g.Evitavel[Pausa], 0)
	igual(t, "outra causa", g.CacheOutro, .48)
	b := ped("b", 10, 0, 0, 100000, 0, 0)
	b.Pedido.Modelo = "claude-sonnet-5-5"
	igual(t, "troca", medir(t, []Evento{ped("a", 0, 0, 0, 100000, 0, 0), b}).Geral.Evitavel[TrocaModelo], .24)
	g = medir(t, []Evento{ped("a", 0, 0, 0, 100000, 0, 0), {Tipo: Compactou}, ped("b", 999, 0, 0, 20000, 0, 0)}).Geral
	igual(t, "compactação não é desperdício", g.Firme()+g.Estimado(), 0)
}

func TestSaidasDeComandoContamReleituras(t *testing.T) {
	f := Ferramenta{ID: "c", Hash: Hash{1}, Comando: "npm test"}
	r := medir(t, []Evento{ped("a", 0, 0, 0, 20000, 0, 0, f), {Tipo: Resultado, FerramentaID: "c", Tokens: 1000, Poupaveis: 400},
		ped("b", 1, 0, 0, 1000, 0, 20000), ped("d", 2, 0, 0, 10, 0, 21000)})
	igual(t, "saída", r.Saidas[0].USD, 1000*(5+.2)/1e6)
	igual(t, "simulação", r.Geral.Compactacao, 400*(5+.2)/1e6)
	igual(t, "simulação fora do evitável", r.Geral.Firme()+r.Geral.Estimado(), 0)
}

func TestTarefasESubagente(t *testing.T) {
	r := medir(t, []Evento{usr(0), ped("a", 1, 0, 1000, 0, 0, 0), usr(100), ped("b", 101, 0, 2000, 0, 0, 0)},
		[]Evento{ped("s", 50, 0, 4000, 0, 0, 0)})
	if len(r.Tarefas) != 2 {
		t.Fatalf("%d tarefas", len(r.Tarefas))
	}
	igual(t, "tarefa 1 com subagente", r.Tarefas[0].Custo, .1)
	igual(t, "tarefa 2", r.Tarefas[1].Custo, .04)
}

func TestSomasFecham(t *testing.T) {
	r := medir(t, []Evento{usr(0), ped("a", 1, 5, 1000, 7, 0, 0), usr(90000), ped("b", 90001, 9, 2000, 0, 3, 11)})
	for n, l := range map[string][]Recorte{"projeto": r.Projetos, "dia": r.PorDia, "conversa": r.Conversas, "tarefa": r.Tarefas, "modelo": r.Modelos} {
		var s float64
		for _, x := range l {
			s += x.Custo
		}
		igual(t, n, s, r.Geral.Custo)
	}
	if len(r.PorDia) != 2 {
		t.Error("virada do dia")
	}
}

func TestPedidoRepetidoContaUmaVez(t *testing.T) {
	if n := medir(t, []Evento{ped("a", 0, 1, 1, 1, 1, 1)}, []Evento{ped("a", 0, 1, 1, 1, 1, 1)}).Geral.Pedidos; n != 1 {
		t.Error(n)
	}
}

func TestModeloDesconhecidoAvisaENaoInventaPreco(t *testing.T) {
	e := ped("a", 0, 10, 10, 0, 0, 0)
	e.Pedido.Modelo = "modelo-novo"
	r := medir(t, []Evento{e})
	if r.Geral.Custo != 0 || r.SemPreco["modelo-novo"] != 1 || r.Geral.Tokens[Ent] != 10 {
		t.Errorf("%+v", r.Geral)
	}
}

func comAgente(usd float64, evs ...Evento) *Leitura {
	return &Leitura{Fios: [][]Evento{evs}, Custo: &CustoDoAgente{PorModelo: map[string]UsoDoAgente{"claude-opus-5-5": {USD: usd}, "claude-haiku-4-5": {USD: .01}}}}
}

func TestPedidosInternos(t *testing.T) {
	f := []Fonte{{Projeto: "p", Conversa: "c"}}
	m := Medir(falso{comAgente(.05, usr(0), ped("a", 1, 0, 2000, 0, 0, 0))}, f, regras(t), t0, time.UTC)
	r := m.Relatorio(0)
	igual(t, "log não muda", r.Geral.Custo, .04)
	igual(t, "internos, com modelo só do agente", r.Internos, .02)
	igual(t, "total igual ao do agente", r.Total(), .06)
	igual(t, "conversa", r.Conversas[0].Total(), .06)
	igual(t, "projeto", r.Projetos[0].Total(), .06)
	igual(t, "tarefa sem rateio", r.Tarefas[0].Total(), .04)
	// Cobrada pelo agente, sem nenhum pedido no log.
	r = Medir(falso{comAgente(.05)}, f, regras(t), t0, time.UTC).Relatorio(0)
	igual(t, "conversa sem pedidos no log", r.Total(), .06)
	// Medido acima do agente: avisa e não desconta.
	r = Medir(falso{comAgente(.01, ped("a", 1, 0, 2000, 0, 0, 0))}, f, regras(t), t0, time.UTC).Relatorio(0)
	if r.Conferencia.Acima != 1 || r.Internos != 0 {
		t.Errorf("%+v", r.Conferencia)
	}
}

func TestPeriodos(t *testing.T) {
	agora := t0.Add(11 * time.Hour) // 23h
	evs := []Evento{usr(-86400 * 40), ped("a", -86400*40, 0, 1000, 0, 0, 0), ped("b", -86400*6, 0, 1000, 0, 0, 0), ped("c", -86400*7, 0, 1000, 0, 0, 0), ped("d", 0, 0, 1000, 0, 0, 0)}
	semHora := ped("e", 0, 0, 1000, 0, 0, 0)
	semHora.Pedido.Quando = time.Time{}
	m := Medir(falso{comAgente(1, append(evs, semHora)...)}, []Fonte{{Projeto: "p", Conversa: "c"}}, regras(t), agora, time.UTC)
	for dias, n := range map[int]int64{1: 1, 7: 2, 30: 3, 0: 5} {
		r := m.Relatorio(dias)
		if r.Geral.Pedidos != n {
			t.Errorf("%d dias: %d pedidos, esperado %d", dias, r.Geral.Pedidos, n)
		}
		if dias > 0 && (r.Internos != 0 || r.SemRegistro != 1) {
			t.Errorf("%d dias: atribuiu internos de conversa anterior ao período", dias)
		}
	}
}
