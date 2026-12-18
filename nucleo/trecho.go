// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import "time"

// Trecho é o uso de uma conversa dentro de um intervalo.
type Trecho struct {
	Conversa, Agente, Projeto string
	Pasta                     string
	SemTela                   bool
	Pedidos                   int64
	Tokens                    [nClasses]int64
	USD                       float64 // inclui os pedidos internos, se a conversa inteira cabe no intervalo
	Repeticao                 float64 // custo de chamadas repetidas sem progresso
	SemPreco                  int64
}

// Trechos soma, por conversa, os pedidos feitos no intervalo. Fim zero não limita.
func (m *Medicao) Trechos(inicio, fim time.Time) (ts []Trecho) {
	por := make([]Trecho, len(m.conversas))
	fora := make([]bool, len(m.conversas))
	log := make([]float64, len(m.conversas))
	for i := range m.registros {
		g := &m.registros[i]
		if g.quando.Before(inicio) || !fim.IsZero() && g.quando.After(fim) {
			fora[g.conversa] = true
			continue
		}
		t := &por[g.conversa]
		t.Pedidos++
		for k := range t.Tokens {
			t.Tokens[k] += g.t.Tokens[k]
		}
		t.USD += g.t.Custo
		t.Repeticao += g.t.Evitavel[Loop]
		log[g.conversa] += g.t.Custo
		if g.semPreco {
			t.SemPreco++
		}
	}
	for i, c := range m.conversas {
		t := por[i]
		if t.Pedidos == 0 {
			continue
		}
		t.Conversa, t.Agente, t.Projeto, t.Pasta, t.SemTela = c.id, c.origem, c.projeto, c.pasta, c.semTela
		if !fora[i] && c.agente != nil && !c.incompleta {
			total := 0.0
			for _, u := range c.agente.PorModelo {
				total += u.USD
			}
			t.USD += max(total-log[i], 0)
		}
		ts = append(ts, t)
	}
	return ts
}
