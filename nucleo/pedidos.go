// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import "time"

// PedidoMedido é um pedido ao modelo, só com números (decisão 12D). Modelos fora da tabela de preços
// saem como "outro": o nome pode identificar uma empresa.
type PedidoMedido struct {
	Quando  time.Time
	Agente  string
	Modelo  string
	Entrada int64 // conteúdo novo, escrita e leitura de cache
	Saida   int64
	USD     float64
}

// PedidosMedidos devolve os pedidos feitos depois de desde e até ate, inclusive, em ordem de horário.
func (m *Medicao) PedidosMedidos(desde, ate time.Time) (cs []PedidoMedido) {
	for i := range m.registros {
		g := &m.registros[i]
		if g.quando.IsZero() || !g.quando.After(desde) || g.quando.After(ate) {
			continue
		}
		mod := outroModelo
		if n, ok := m.r.NaTabela(g.modelo); ok {
			mod = n
		}
		cs = append(cs, PedidoMedido{Quando: g.quando, Agente: m.conversas[g.conversa].origem, Modelo: mod,
			Entrada: g.t.Tokens[Ent] + g.t.Tokens[W5] + g.t.Tokens[W1] + g.t.Tokens[Lei], Saida: g.t.Tokens[Sai], USD: g.t.Custo})
	}
	for i := 1; i < len(cs); i++ { // quase sempre já em ordem
		for j := i; j > 0 && cs[j].Quando.Before(cs[j-1].Quando); j-- {
			cs[j], cs[j-1] = cs[j-1], cs[j]
		}
	}
	return cs
}
