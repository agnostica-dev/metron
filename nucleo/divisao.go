// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

// Divisao é a simulação de dividir tarefas grandes (decisões 16A e 17B).
// Só lê o que já aconteceu: nenhuma conversa é alterada.
type Divisao struct {
	Grandes       int     `json:"tarefas_em_que_dividir_compensava"`
	Divididas     int     `json:"tarefas_com_momento_seguro"`
	SemMomento    int     `json:"tarefas_grandes_sem_momento_seguro"`
	SoIncerto     int     `json:"das_quais_com_resultado_escondido"`
	Cortes        int     `json:"divisoes_simuladas"`
	CustoGrandes  float64 `json:"usd_das_tarefas_grandes"`
	Economia      float64 `json:"usd_economia_sem_releitura"`
	EconomiaComRe float64 `json:"usd_economia_com_releitura"`
}

type etapa struct {
	c, cRe  cortada
	pedidos int // desde o último recomeço
	ult     *registro
}

type tarefaSimulada struct {
	grande, cortou, incerto bool
	custo, eco, ecoRe       float64
	cortes                  int
}

func (d *Divisao) fechar(t tarefaSimulada) {
	d.Cortes += t.cortes
	d.Economia += t.eco
	d.EconomiaComRe += t.ecoRe
	if !t.grande {
		return
	}
	d.Grandes++
	d.CustoGrandes += t.custo
	if t.cortou {
		d.Divididas++
		return
	}
	d.SemMomento++
	if t.incerto {
		d.SoIncerto++
	}
}

// simularDivisao percorre cada conversa principal como se o plugin estivesse lá,
// decidindo só com o que se sabia em cada momento. A economia é apurada com o que
// de fato aconteceu depois: divisão que não se pagou entra como prejuízo.
func (m *Medicao) simularDivisao(dentro func(string) bool) (d Divisao) {
	r, resumo := m.r, m.r.Aviso.Resumo
	for _, c := range m.conversas {
		var base int64
		var e etapa
		var t tarefaSimulada
		compensa := func() bool {
			return e.ult != nil && m.compensa(e.ult, e.c.corte, float64(base), e.pedidos)
		}
		for _, mk := range c.marcos {
			switch mk.tipo {
			case marcoTarefa:
				d.fechar(t)
				t = tarefaSimulada{}
			case marcoManual, marcoAuto: // a conversa recomeçou de verdade
				e = etapa{}
			case marcoPedido:
				if mk.reg < 0 {
					continue
				}
				g := &m.registros[mk.reg]
				if g.semPreco || !dentro(m.dia(g.quando)) {
					continue
				}
				if base == 0 {
					base = g.ctx
				}
				t.eco += e.c.poupado(g)
				t.ecoRe += e.cRe.poupado(g)
				t.custo += g.t.Custo
				e.pedidos++
				e.ult = g
				t.grande = t.grande || compensa()
			case marcoIncerto:
				t.incerto = t.incerto || compensa()
			case marcoSeguro:
				if !compensa() {
					continue
				}
				var g1, g2 float64
				e.c, g1 = e.c.dividir(e.ult, float64(base), resumo, 0)
				e.cRe, g2 = e.cRe.dividir(e.ult, float64(base), resumo, r.Divisao.Releitura) // parte precisa ser lida de novo
				t.eco -= g1
				t.ecoRe -= g2
				t.cortou, e.pedidos = true, 0
				t.cortes++
			}
		}
		d.fechar(t)
	}
	return d
}
