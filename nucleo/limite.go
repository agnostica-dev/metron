// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"sort"
	"time"
)

// Amostra é uma leitura do limite do plano, informada pela própria fornecedora (decisão 31A).
type Amostra struct {
	Agente  string    `json:"agente"`
	Minutos int64     `json:"janela_min"` // 300 é a janela de 5 horas; 10080, a semana
	Pct     float64   `json:"usado_pct"`
	Renova  time.Time `json:"renova_em"`
	Quando  time.Time `json:"quando"`
}

// Limite é a situação de uma janela agora.
type Limite struct {
	Amostra
	// Acaba é a previsão de bloqueio no ritmo atual; zero se a renovação vier antes ou não der para prever.
	Acaba time.Time `json:"acaba_em,omitzero"`
}

// mesmaJanela tolera pequenas diferenças na hora de renovação informada.
func mesmaJanela(a, b *Amostra) bool {
	return a.Agente == b.Agente && a.Minutos == b.Minutos && a.Renova.Sub(b.Renova).Abs() < 5*time.Minute
}

// SituacaoDosLimites devolve a última leitura de cada janela ainda aberta, com a previsão.
func SituacaoDosLimites(as []Amostra, agora time.Time) (ls []Limite) {
	as = append([]Amostra(nil), as...)
	sort.SliceStable(as, func(i, j int) bool { return as[i].Quando.Before(as[j].Quando) })
	type chave struct {
		agente  string
		minutos int64
	}
	ultimo := map[chave]int{}
	for i := range as {
		if !as[i].Quando.After(agora.Add(time.Minute)) {
			ultimo[chave{as[i].Agente, as[i].Minutos}] = i
		}
	}
	for _, i := range ultimo {
		u := as[i]
		if !u.Renova.After(agora) || u.Minutos <= 0 || u.Pct < 0 {
			continue // a janela já renovou: a leitura não vale mais
		}
		l := Limite{Amostra: u}
		// Ritmo da última hora; sem 10 minutos de leituras, a média desde o início da janela.
		de := Amostra{Quando: u.Renova.Add(-time.Duration(u.Minutos) * time.Minute)}
		for k := range as[:i] {
			if a := &as[k]; mesmaJanela(a, &u) && u.Quando.Sub(a.Quando) <= time.Hour {
				if u.Quando.Sub(a.Quando) >= 10*time.Minute {
					de = *a
				}
				break
			}
		}
		passou, gastou := u.Quando.Sub(de.Quando), u.Pct-de.Pct
		switch {
		case u.Pct >= 100:
			l.Acaba = u.Quando
		case passou >= 10*time.Minute && gastou > 0:
			falta := time.Duration((100 - u.Pct) / gastou * float64(passou))
			// Compara antes de somar: ritmo muito lento daria um prazo sem sentido.
			if falta < u.Renova.Sub(u.Quando) {
				l.Acaba = u.Quando.Add(falta)
			}
		}
		ls = append(ls, l)
	}
	sort.Slice(ls, func(i, j int) bool {
		if ls[i].Agente != ls[j].Agente {
			return ls[i].Agente < ls[j].Agente
		}
		return ls[i].Minutos < ls[j].Minutos
	})
	return ls
}

// Bloqueio é uma parada por limite atingido, com o que foi gasto antes dela (decisão 31B).
type Bloqueio struct {
	Agente  string    `json:"agente"`
	Quando  time.Time `json:"quando"`
	Voltou  time.Time `json:"voltou_em,omitzero"` // próximo pedido atendido
	Pedidos int64     `json:"pedidos_nas_5h_anteriores"`
	Tokens  int64     `json:"tokens_nas_5h_anteriores"`
	USD     float64   `json:"usd_nas_5h_anteriores"`
	Longo   float64   `json:"parcela_contexto_longo"`
	// Maior é a conversa que mais gastou no período.
	Projeto string  `json:"projeto_da_maior_conversa,omitempty"`
	Maior   float64 `json:"parcela_da_maior_conversa"`
}

type marcaDeBloqueio struct {
	agente string
	quando time.Time
}

const janelaDoBloqueio = 5 * time.Hour

// Bloqueios junta as tentativas repetidas: só conta outro depois de um pedido atendido.
func (m *Medicao) Bloqueios() (bs []Bloqueio) {
	ms := append([]marcaDeBloqueio(nil), m.bloqueios...)
	sort.Slice(ms, func(i, j int) bool { return ms[i].quando.Before(ms[j].quando) })
	ultimo := map[string]int{}
	for _, x := range ms {
		if i, ok := ultimo[x.agente]; ok && (bs[i].Voltou.IsZero() || !bs[i].Voltou.Before(x.quando)) {
			continue
		}
		b := Bloqueio{Agente: x.agente, Quando: x.quando}
		por := map[int]float64{}
		var longo float64
		for i := range m.registros {
			g := &m.registros[i]
			if m.conversas[g.conversa].origem != x.agente || g.quando.IsZero() {
				continue
			}
			if g.quando.After(x.quando) {
				if b.Voltou.IsZero() || g.quando.Before(b.Voltou) {
					b.Voltou = g.quando
				}
				continue
			}
			if x.quando.Sub(g.quando) > janelaDoBloqueio {
				continue
			}
			b.Pedidos++
			b.USD += g.t.Custo
			longo += g.t.ContextoGrande
			por[g.conversa] += g.t.Custo
			for _, t := range g.t.Tokens {
				b.Tokens += t
			}
		}
		if b.USD > 0 {
			b.Longo = longo / b.USD
			maior := -1
			for c, v := range por {
				if maior < 0 || v > por[maior] || v == por[maior] && c < maior {
					maior = c
				}
			}
			b.Projeto, b.Maior = m.conversas[maior].projeto, por[maior]/b.USD
		}
		ultimo[x.agente] = len(bs)
		bs = append(bs, b)
	}
	return bs
}

// Limites devolve as leituras que o próprio log traz.
func (m *Medicao) Limites() []Amostra { return m.limites }
