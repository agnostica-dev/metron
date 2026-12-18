// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"sort"
	"time"
)

// Velocidade compara o tempo de resposta por tamanho de contexto (decisão 32A). Só entram
// respostas curtas: nas longas, o tempo depende do que o modelo escreve.
type Velocidade struct {
	Modelo string            `json:"modelo"`
	Faixas []FaixaDeContexto `json:"faixas"`
}

// FaixaDeContexto traz medianas em segundos. Zero quer dizer poucas respostas para comparar.
type FaixaDeContexto struct {
	De         int64   `json:"de_tokens"`
	Ate        int64   `json:"ate_tokens,omitempty"` // zero: sem teto
	Respostas  int     `json:"respostas"`
	Segundos   float64 `json:"segundos"`
	Refeitas   int     `json:"respostas_com_cache_refeito"`
	SegRefeito float64 `json:"segundos_com_cache_refeito"`
}

// esperaMaxima descarta o computador suspenso no meio da resposta.
const esperaMaxima = 30 * time.Minute

// Velocidades usa todo o período medido, para ter respostas suficientes em cada faixa.
func (m *Medicao) Velocidades() (vs []Velocidade) {
	fx := m.r.Velocidade.Faixas
	type grupo struct{ quente, refeito [][]float64 }
	por := map[string]*grupo{}
	for i := range m.registros {
		g := &m.registros[i]
		if g.espera <= 0 || g.espera > esperaMaxima || g.rapido || g.semPreco || g.t.Tokens[Sai] > m.r.Velocidade.SaidaMax {
			continue
		}
		n, _ := m.r.NaTabela(g.modelo)
		x := por[n]
		if x == nil {
			x = &grupo{make([][]float64, len(fx)+1), make([][]float64, len(fx)+1)}
			por[n] = x
		}
		k := sort.Search(len(fx), func(j int) bool { return g.ctx < fx[j] })
		// Menos da metade lida do cache: o modelo processou a conversa de novo.
		if g.t.Tokens[Lei]*2 < g.ctx {
			x.refeito[k] = append(x.refeito[k], g.espera.Seconds())
		} else {
			x.quente[k] = append(x.quente[k], g.espera.Seconds())
		}
	}
	for _, n := range chaves(por) {
		v, tem := Velocidade{Modelo: n}, false
		for k := range len(fx) + 1 {
			f := FaixaDeContexto{Respostas: len(por[n].quente[k]), Refeitas: len(por[n].refeito[k])}
			if k > 0 {
				f.De = fx[k-1]
			}
			if k < len(fx) {
				f.Ate = fx[k]
			}
			if f.Respostas >= m.r.Velocidade.Minimo {
				f.Segundos, tem = mediana(por[n].quente[k]), true
			}
			if f.Refeitas >= m.r.Velocidade.Minimo {
				f.SegRefeito, tem = mediana(por[n].refeito[k]), true
			}
			v.Faixas = append(v.Faixas, f)
		}
		if tem {
			vs = append(vs, v)
		}
	}
	return vs
}

func mediana(v []float64) float64 {
	sort.Float64s(v)
	return (v[(len(v)-1)/2] + v[len(v)/2]) / 2
}
