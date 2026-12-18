// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

// O diagnóstico responde por que a divisão economiza pouco: falta de momento
// seguro, regra ruim ou falta do que economizar. Só lê o que já aconteceu.

// Momento diz onde a divisão seria permitida em cada hipótese.
type Momento int

const (
	SoSeguro     Momento = iota // teste aprovado ou commit, a regra atual
	SeguroOuNao                 // também quando o resultado do teste ficou escondido
	FimDeTarefa                 // quando chega uma nova mensagem do usuário
	QualquerHora                // depois de qualquer pedido
	nMomentos
)

type Hipotese struct {
	Cortes        int     `json:"divisoes"`
	Economia      float64 `json:"usd_sem_releitura"`
	EconomiaComRe float64 `json:"usd_com_releitura"`
}

// Diagnostico compara a regra com a melhor escolha possível, feita já sabendo o futuro.
type Diagnostico struct {
	Seguros   int                 `json:"momentos_seguros_no_log"`
	Incertos  int                 `json:"momentos_com_resultado_escondido"`
	FinsTar   int                 `json:"fins_de_tarefa"`
	Regra     [nMomentos]Hipotese `json:"com_a_regra"`
	Teto      [nMomentos]Hipotese `json:"melhor_escolha_possivel"`
	Provas    [NProvas]int        `json:"resultados_escondidos_lidos"`
	Aproximou bool                `json:"teto_aproximado"`
}

type ponto struct {
	g                    *registro
	seguro, incerto, fim bool
}

func (p *ponto) permite(q Momento) bool {
	return q == QualquerHora || q == FimDeTarefa && p.fim || q <= SeguroOuNao && p.seguro || q == SeguroOuNao && p.incerto
}

// conversa dividida: conteúdo retirado e onde termina o que ficou.
type cortada struct{ corte, novo float64 }

// poupado é o que deixa de ser pago em um pedido. O conteúdo retirado que estava
// no cache custaria leitura; o que o cache já tinha perdido custaria escrita.
func (c *cortada) poupado(g *registro) float64 {
	c.corte = min(c.corte, float64(g.ctx))
	lido := min(max(float64(g.ctx-g.fresco)-c.novo, 0), c.corte)
	return (lido*g.pLeitura + (c.corte-lido)*g.escrita) / 1e6
}

// dividir recomeça a conversa depois do pedido g e devolve o gasto disso.
func (c cortada) dividir(g *registro, base, resumo, volta float64) (cortada, float64) {
	ctx, novo := float64(g.ctx)-c.corte, base+resumo
	relido := volta * max(ctx-novo, 0)
	return cortada{c.corte + max(ctx-novo-relido, 0), novo + relido}, (ctx*g.pLeitura + resumo*g.pSaida + (novo+relido)*g.escrita) / 1e6
}

// maxCandidatos limita o custo do cálculo em conversas enormes.
const maxCandidatos = 400

// teto procura as divisões que mais economizariam, já sabendo o que veio depois.
func teto(ps []ponto, q Momento, base, resumo, volta float64) (total float64, cortes int, aprox bool) {
	var cand []int
	for i := range ps[:max(len(ps)-1, 0)] { // dividir depois do último pedido só gasta
		if ps[i].permite(q) {
			cand = append(cand, i)
		}
	}
	if n := len(cand); n > maxCandidatos {
		aprox = true
		for k := range maxCandidatos {
			cand[k] = cand[k*n/maxCandidatos]
		}
		cand = cand[:maxCandidatos]
	}
	type melhor struct {
		valor, gasto float64
		c            cortada
		n            int
	}
	b := make([]melhor, len(cand))
	for k, i := range cand {
		c, gasto := cortada{}.dividir(ps[i].g, base, resumo, volta)
		b[k] = melhor{valor: -gasto, c: c, n: 1}
	}
	for k, i := range cand {
		c, valor := b[k].c, b[k].valor
		prox := k + 1
		for j := i + 1; j < len(ps); j++ {
			valor += c.poupado(ps[j].g)
			if prox < len(cand) && cand[prox] == j {
				n, gasto := c.dividir(ps[j].g, base, resumo, volta)
				if v := valor - gasto; v > b[prox].valor {
					b[prox] = melhor{valor: v, c: n, n: b[k].n + 1}
				}
				prox++
			}
		}
		if valor > total {
			total, cortes = valor, b[k].n
		}
	}
	return total, cortes, aprox
}

// comRegra aplica a regra 17B, que só conhece o passado.
func (m *Medicao) comRegra(ps []ponto, q Momento, base, volta float64) (eco float64, cortes int) {
	r := m.r
	var c, decide cortada // decide segue sem releitura, como na simulação principal
	pedidos := 0
	for i := range ps {
		g := ps[i].g
		eco += c.poupado(g)
		decide.poupado(g)
		pedidos++
		if !ps[i].permite(q) || !m.compensa(g, decide.corte, base, pedidos) {
			continue
		}
		var gasto float64
		c, gasto = c.dividir(g, base, r.Aviso.Resumo, volta)
		decide, _ = decide.dividir(g, base, r.Aviso.Resumo, 0)
		eco -= gasto
		cortes++
		pedidos = 0
	}
	return eco, cortes
}

// compensa: o restante esperado é igual ao já feito nesta etapa (decisão 17B).
func (m *Medicao) compensa(g *registro, corte, base float64, pedidos int) bool {
	p := Preco{Leitura: g.pLeitura, Saida: g.pSaida, Escrita5m: g.escrita}
	a, b := m.r.equilibrio(p, g.ctx-int64(corte), int64(base), false, float64(max(pedidos, m.r.Divisao.ProjecaoMinima)))
	return a > b
}

func (m *Medicao) diagnosticar(dentro func(string) bool) (d Diagnostico) {
	resumo := m.r.Aviso.Resumo
	for _, conv := range m.conversas {
		for i, n := range conv.provas {
			d.Provas[i] += n
		}
		var base float64
		var ps []ponto
		fechar := func() {
			if len(ps) == 0 {
				return
			}
			for q := SoSeguro; q < nMomentos; q++ {
				e, n := m.comRegra(ps, q, base, 0)
				re, _ := m.comRegra(ps, q, base, m.r.Divisao.Releitura)
				h := &d.Regra[q]
				h.Cortes, h.Economia, h.EconomiaComRe = h.Cortes+n, h.Economia+e, h.EconomiaComRe+re
				e, n, a1 := teto(ps, q, base, resumo, 0)
				re, _, a2 := teto(ps, q, base, resumo, m.r.Divisao.Releitura)
				h = &d.Teto[q]
				h.Cortes, h.Economia, h.EconomiaComRe = h.Cortes+n, h.Economia+e, h.EconomiaComRe+re
				d.Aproximou = d.Aproximou || a1 || a2
			}
			ps = nil
		}
		for _, mk := range conv.marcos {
			var u *ponto
			if len(ps) > 0 {
				u = &ps[len(ps)-1]
			}
			switch {
			case mk.tipo == marcoManual || mk.tipo == marcoAuto:
				fechar()
			case mk.tipo == marcoPedido:
				if mk.reg < 0 {
					continue
				}
				g := &m.registros[mk.reg]
				if g.semPreco || !dentro(m.dia(g.quando)) {
					continue
				}
				if base == 0 {
					base = float64(g.ctx)
				}
				ps = append(ps, ponto{g: g})
			case u == nil:
			case mk.tipo == marcoTarefa && !u.fim:
				u.fim = true
				d.FinsTar++
			case mk.tipo == marcoSeguro && !u.seguro:
				u.seguro = true
				d.Seguros++
			case mk.tipo == marcoIncerto && !u.incerto:
				u.incerto = true
				d.Incertos++
			}
		}
		fechar()
	}
	return d
}
