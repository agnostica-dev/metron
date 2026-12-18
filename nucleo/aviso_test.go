// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"testing"
	"time"
)

func TestEquilibrio(t *testing.T) {
	r := regras(t)
	p, _ := r.PrecoDe("claude-opus-5-5", 0, false)
	// 10*400k*0,2 = 0,80 | 400k*0,2 + 8k*20 + 33k*5 + 10*33k*0,2 = 0,08+0,16+0,165+0,066
	a, b := r.Equilibrio(p, 400000, 25000, false)
	igual(t, "reler", a, .8)
	igual(t, "recomeçar", b, .471)
	// O aviso nunca pode valer para uma conversa do tamanho em que ela recomeçaria.
	for k, p := range r.Modelos {
		if a, b := r.Equilibrio(p, 33000, 25000, true); a > b {
			t.Errorf("%s avisa em conversa curta", k)
		}
	}
}

func conv(t *testing.T, as []AvisoEmitido, ls []Limpeza, evs map[string][]Evento) *Relatorio {
	m := &Medicao{}
	var fs []Fonte
	for _, k := range chaves(evs) {
		fs = append(fs, Fonte{Projeto: "p", Conversa: k})
	}
	m = Medir(varias(evs), fs, regras(t), t0.Add(time.Hour), time.UTC)
	m.CreditarEconomia(as, ls)
	return m.Relatorio(0)
}

type varias map[string][]Evento

func (varias) Nome() string                    { return "falso" }
func (varias) Fontes() ([]Fonte, error)        { return nil, nil }
func (v varias) Ler(f Fonte) (*Leitura, error) { return &Leitura{Fios: [][]Evento{v[f.Conversa]}}, nil }
func em(s int) time.Time                       { return t0.Add(time.Duration(s) * time.Second) }
func resumo(s int, auto bool) Evento           { return Evento{Tipo: Compactou, Quando: em(s), Automatica: auto} }
func av(c string, s int) AvisoEmitido          { return AvisoEmitido{c, em(s)} }

var depois = []Evento{usr(30), ped("b", 31, 0, 1, 30000, 0, 0), ped("c", 32, 0, 1, 1000, 0, 30000), ped("d", 33, 0, 1, 1000, 0, 31000)}

func longa(x ...Evento) []Evento {
	return append([]Evento{usr(0), ped("a", 1, 0, 1, 0, 0, 400000)}, x...)
}

func TestEconomiaDoResumo(t *testing.T) {
	r := conv(t, []AvisoEmitido{av("x", 10)}, nil, map[string][]Evento{"x": longa(append([]Evento{resumo(20, false)}, depois...)...)})
	// 3 pedidos * 370k * 0,2 - (400k*0,2 + 8k*20) - 30k*(5-0,2)
	igual(t, "economia", r.Geral.Economia, .222-.24-.144)
	igual(t, "tokens", float64(r.Geral.TokEconomia), 3*370000-408000)
	if r.AvisosEmitidos != 1 || r.AvisosSeguidos != 1 {
		t.Error(r.AvisosEmitidos, r.AvisosSeguidos)
	}
	var s float64
	for _, x := range r.Tarefas {
		s += x.Economia
	}
	igual(t, "tarefas somam o total", s, r.Geral.Economia)
}

func TestEconomiaDoClear(t *testing.T) {
	r := conv(t, []AvisoEmitido{av("x", 10)}, []Limpeza{{"x", "y", em(20)}}, map[string][]Evento{"x": longa(), "y": depois})
	igual(t, "economia", r.Geral.Economia, .222-.144)
}

func TestNaoCreditaSemMerito(t *testing.T) {
	cs := map[string]struct {
		a  []AvisoEmitido
		l  []Limpeza
		ev map[string][]Evento
		s  int
	}{
		"sem aviso":             {nil, []Limpeza{{"x", "y", em(20)}}, map[string][]Evento{"x": longa(), "y": depois}, 0},
		"resumo automático":     {[]AvisoEmitido{av("x", 10)}, nil, map[string][]Evento{"x": longa(append([]Evento{resumo(20, true)}, depois...)...)}, 0},
		"limpeza antes":         {[]AvisoEmitido{av("x", 25)}, nil, map[string][]Evento{"x": longa(append([]Evento{resumo(20, false)}, depois...)...)}, 0},
		"duas tarefas depois":   {[]AvisoEmitido{av("x", 10)}, nil, map[string][]Evento{"x": longa(usr(11), usr(12), resumo(20, false), depois[1])}, 0},
		"ignorado":              {[]AvisoEmitido{av("x", 10)}, nil, map[string][]Evento{"x": longa(depois...)}, 0},
		"conversa sem registro": {[]AvisoEmitido{av("z", 10)}, nil, map[string][]Evento{"x": longa()}, 0},
	}
	for n, c := range cs {
		r := conv(t, c.a, c.l, c.ev)
		if r.Geral.Economia != 0 || r.AvisosSeguidos != c.s {
			t.Errorf("%s: creditou %v", n, r.Geral.Economia)
		}
	}
}

func TestDoisAvisosCreditamUmaVez(t *testing.T) {
	ev := map[string][]Evento{"x": longa(append([]Evento{usr(11), resumo(20, false)}, depois...)...)}
	um := conv(t, []AvisoEmitido{av("x", 12)}, nil, ev)
	dois := conv(t, []AvisoEmitido{av("x", 10), av("x", 12)}, nil, ev)
	igual(t, "sem dobrar", dois.Geral.Economia, um.Geral.Economia)
	if dois.AvisosSeguidos != 1 {
		t.Error(dois.AvisosSeguidos)
	}
}

func TestPerguntaNoFimDaEtapa(t *testing.T) {
	r := regras(t)
	p, _ := r.PrecoDe("claude-opus-5-5", 0, false)
	e := Estado{Contexto: 100000, Base: 25000, Pedidos: 60}
	// 60 pedidos: reler 60*100k*0,2 = 1,20 | 0,02 + 0,16 + 33k*5 = 0,165 + 60*33k*0,2 = 0,396
	d := r.Decidir(p, &e)
	igual(t, "reler", d.Continuar, 1.2)
	igual(t, "recomeçar", d.Resumo, .741)
	if !d.Pergunta || d.Pedidos != 60 {
		t.Errorf("%+v", d)
	}
	// O último teste falhou: a etapa não terminou, e a regra 7C (10 pedidos) ainda não avisa.
	if e.Teste = Reprovado; r.Decidir(p, &e).Pergunta {
		t.Error("perguntou com o teste falhando")
	}
	// Mas a conversa muito cara continua avisando.
	if e.Contexto = 400000; !r.Decidir(p, &e).Pergunta {
		t.Error("o aviso de conversa cara sumiu")
	}
}

// Todo caso em que a regra 7C avisava continua avisando.
func TestAvisoDeConversaCaraContinua(t *testing.T) {
	r := regras(t)
	for _, p := range r.Modelos {
		for ctx := int64(30000); ctx < 900000; ctx += 30000 {
			for _, n := range []int{1, 10, 80} {
				for _, pv := range []Prova{NaoLido, Aprovado, Reprovado} {
					a, b := r.Equilibrio(p, ctx, 25000, false)
					if a > b && !r.Decidir(p, &Estado{Contexto: ctx, Base: 25000, Pedidos: n, Teste: pv}).Pergunta {
						t.Fatalf("deixou de avisar: %d tokens, %d pedidos", ctx, n)
					}
				}
			}
		}
	}
}

func TestVoltaDaPausa(t *testing.T) {
	r := regras(t)
	p, _ := r.PrecoDe("claude-opus-5-5", 0, false)
	e := Estado{Contexto: 400000, Base: 25000, Pedidos: 5, Ultimo: em(0)}
	if r.DecidirNaVolta(p, &e, em(299)).Pergunta || r.DecidirNaVolta(p, &Estado{Contexto: 400000, Base: 25000}, em(999)).Pergunta {
		t.Error("perguntou com o cache ainda válido ou sem data")
	}
	// continuar: 400k*5 + 9*400k*0,2 | resumir: 400k*5 + 8k*20 + 33k*5 + 9*33k*0,2 | zerar: 25k*5 + 9*25k*0,2
	d := r.DecidirNaVolta(p, &e, em(301))
	igual(t, "continuar", d.Continuar, 2.72)
	igual(t, "resumir", d.Resumo, 2.3844)
	igual(t, "zerar", d.Zerar, .17)
	if !d.Pergunta {
		t.Error("não perguntou")
	}
	if e.Cache1h = true; r.DecidirNaVolta(p, &e, em(301)).Pergunta || !r.DecidirNaVolta(p, &e, em(3601)).Pergunta {
		t.Error("validade de 1 hora")
	}
	if e = (Estado{Contexto: 40000, Base: 25000, Pedidos: 5, Ultimo: em(0)}); r.DecidirNaVolta(p, &e, em(9999)).Pergunta {
		t.Error("perguntou em conversa curta")
	}
}

func TestEstadoContaAEtapa(t *testing.T) {
	a, b := ped("a", 1, 0, 1, 0, 0, 1000), ped("b", 5, 0, 1, 0, 0, 2000)
	b.Pedido.Ferramentas = []Ferramenta{{ID: "t", Conclui: Incerto}}
	fim := func(p Prova, erro bool) Evento {
		return Evento{Tipo: Resultado, FerramentaID: "t", Prova: p, Erro: erro}
	}
	for n, c := range map[string]struct {
		evs  []Evento
		n    int
		quer Prova
	}{
		"desde o resumo":  {[]Evento{usr(0), a, resumo(2, false), b, fim(Aprovado, false)}, 1, Aprovado},
		"falha escondida": {[]Evento{usr(0), a, b, fim(Reprovado, false)}, 2, Reprovado},
		"falha visível":   {[]Evento{usr(0), a, b, fim(NaoLido, true)}, 2, Reprovado},
		"sem prova":       {[]Evento{usr(0), a, b, fim(SemResumo, false)}, 2, NaoLido},
		"do Codex":        {[]Evento{usr(0), a, {Tipo: Etapa, Conclui: Conclui}}, 1, Aprovado},
	} {
		e, ok := EstadoDe(&Leitura{Fios: [][]Evento{c.evs}})
		if !ok || e.Pedidos != c.n || e.Teste != c.quer || e.Ultimo.IsZero() {
			t.Errorf("%s: %+v", n, e)
		}
	}
}
