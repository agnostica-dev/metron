// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"cmp"
	"maps"
	"math"
	"slices"
)

// ConsumoDoModelo soma um modelo em um dia. Só números.
type ConsumoDoModelo struct {
	Agente      string          `json:"agente"`
	Modelo      string          `json:"modelo"`
	Pedidos     int64           `json:"pedidos"`
	Tokens      [nClasses]int64 `json:"tokens"`
	USD         float64         `json:"usd"`
	EconomiaUSD float64         `json:"economia_usd"`
	EconomiaTok int64           `json:"economia_tokens"`
}

// ConsumoDoDia é o que pode sair da máquina, se o usuário autorizar (decisão 5C).
type ConsumoDoDia struct {
	Dia      string            `json:"dia"`
	Avisos   int               `json:"avisos"`
	Seguidos int               `json:"seguidos"`
	Modelos  []ConsumoDoModelo `json:"modelos"`
}

// outroModelo esconde nomes fora da tabela de preços: podem identificar uma empresa.
const outroModelo = "outro"

type agenteModelo struct{ agente, modelo string }

// porDiaEModelo soma os últimos dias já encerrados.
func (m *Medicao) porDiaEModelo(dias int) map[string]map[agenteModelo]*Totais {
	hoje := m.dia(m.agora)
	desde := m.agora.In(m.fuso).AddDate(0, 0, -dias).Format("2006-01-02")
	por := map[string]map[agenteModelo]*Totais{}
	for i := range m.registros {
		g := &m.registros[i]
		d := m.dia(g.quando)
		if d == semData || d >= hoje || d < desde {
			continue
		}
		k := agenteModelo{m.conversas[g.conversa].origem, outroModelo}
		if n, ok := m.r.NaTabela(g.modelo); ok {
			k.modelo = n
		}
		if por[d] == nil {
			por[d] = map[agenteModelo]*Totais{}
		}
		if por[d][k] == nil {
			por[d][k] = &Totais{}
		}
		por[d][k].somar(&g.t)
	}
	return por
}

func (m *Medicao) porDiaECaso(dias int, cl Classificador) map[string][]CasoDoTime {
	hoje := m.dia(m.agora)
	desde := m.agora.In(m.fuso).AddDate(0, 0, -dias).Format("2006-01-02")
	type rotulo struct{ caso, dados string }
	visto := map[string]rotulo{}
	soma := map[string]map[string]*CasoDoTime{}
	for i := range m.registros {
		g := &m.registros[i]
		d := m.dia(g.quando)
		if d == semData || d >= hoje || d < desde {
			continue
		}
		pasta := m.conversas[g.conversa].pasta
		r, ok := visto[pasta]
		if !ok {
			if cl != nil && pasta != "" {
				r.caso, r.dados = cl(pasta)
			}
			visto[pasta] = r
		}
		if soma[d] == nil {
			soma[d] = map[string]*CasoDoTime{}
		}
		c := soma[d][r.caso]
		if c == nil {
			c = &CasoDoTime{Caso: r.caso}
			soma[d][r.caso] = c
		}
		if ordemDosDados[r.dados] > ordemDosDados[c.Dados] {
			c.Dados = r.dados
		}
		c.Pedidos += g.t.Pedidos
		c.USD += g.t.Custo
	}
	out := map[string][]CasoDoTime{}
	for d, xs := range soma {
		for _, k := range slices.Sorted(maps.Keys(xs)) {
			c := *xs[k]
			c.USD = max(arredondar(c.USD), 0)
			out[d] = append(out[d], c)
		}
	}
	return out
}

func ordemDoConsumo(a, b agenteModelo) int {
	return cmp.Or(cmp.Compare(a.agente, b.agente), cmp.Compare(a.modelo, b.modelo))
}

func (m *Medicao) avisosDoDia(d string) (n, seguidos int) {
	for _, a := range m.emitidos {
		if m.dia(a.quando) == d {
			n++
			if a.seguido {
				seguidos++
			}
		}
	}
	return n, seguidos
}

// ConsumoPorDia prepara os últimos dias já encerrados para a melhoria contínua.
func (m *Medicao) ConsumoPorDia(dias int) []ConsumoDoDia {
	por := m.porDiaEModelo(dias)
	out := []ConsumoDoDia{}
	for _, d := range chaves(por) {
		x := ConsumoDoDia{Dia: d}
		x.Avisos, x.Seguidos = m.avisosDoDia(d)
		for _, k := range slices.SortedFunc(maps.Keys(por[d]), ordemDoConsumo) {
			t := por[d][k]
			x.Modelos = append(x.Modelos, ConsumoDoModelo{Agente: k.agente, Modelo: k.modelo, Pedidos: t.Pedidos, Tokens: t.Tokens,
				USD: arredondar(t.Custo), EconomiaUSD: arredondar(t.Economia), EconomiaTok: t.TokEconomia})
		}
		out = append(out, x)
	}
	return out
}

// ModeloDoTime é o consumo de um modelo em um dia, para o painel do gestor. As causas de
// desperdício podem se sobrepor e não devem ser somadas.
type ModeloDoTime struct {
	Agente    string  `json:"agente"`
	Modelo    string  `json:"modelo"`
	Pedidos   int64   `json:"pedidos"`
	Tokens    int64   `json:"tokens"`
	USD       float64 `json:"usd"`
	Economia  float64 `json:"economia_usd"`
	Longo     float64 `json:"longo_usd"`
	Repeticao float64 `json:"repeticao_usd"`
	Repetido  float64 `json:"repetido_usd"`
	Troca     float64 `json:"troca_usd"`
	Pausa     float64 `json:"pausa_usd"`
	Grandes   float64 `json:"grandes_usd"`
}

// DiaDoTime é o que vai para o time, se a pessoa entrar em um (decisões 12C e 13A).
type DiaDoTime struct {
	Dia       string `json:"dia"`
	Avisos    int    `json:"avisos"`
	Seguidos  int    `json:"seguidos"`
	Bloqueios int    `json:"bloqueios"`
	// Fora conta as mensagens barradas ou avisadas por modelo fora da regra (decisão 43E).
	Fora    ForaDaRegra    `json:"fora"`
	Modelos []ModeloDoTime `json:"modelos"`
	// Casos é o mesmo gasto dividido por caso de uso (decisão 43C). Nunca leva a pasta ou o nome do projeto.
	Casos []CasoDoTime `json:"casos"`
}

// CasoDoTime é o gasto de um dia ligado a um caso de uso. Caso vazio: sem caso de uso.
// Dados é o nível de dados declarado no metron.toml dos projetos desse gasto; vazio se nenhum declarou.
type CasoDoTime struct {
	Caso    string  `json:"caso"`
	Dados   string  `json:"dados"`
	Pedidos int64   `json:"pedidos"`
	USD     float64 `json:"usd"`
}

// Classificador liga a pasta onde o agente rodou ao código do caso de uso e ao nível de dados do projeto.
type Classificador func(pasta string) (caso, dados string)

var ordemDosDados = map[string]int{"publicos": 1, "internos": 2, "pessoais": 3, "sensiveis": 4}

// ForaDaRegra são só contagens: nunca o projeto, o modelo ou a hora.
type ForaDaRegra struct {
	Barrados  int `json:"barrados"`
	Avisados  int `json:"avisados"`
	Sensiveis int `json:"sensiveis"` // dos barrados, em projeto com dados pessoais ou sensíveis
}

// ParaOTime prepara os últimos dias já encerrados para o painel do gestor.
func (m *Medicao) ParaOTime(dias int, cl Classificador) []DiaDoTime {
	por := m.porDiaEModelo(dias)
	casos := m.porDiaECaso(dias, cl)
	bloqueios := map[string]int{}
	for _, b := range m.Bloqueios() {
		bloqueios[m.dia(b.Quando)]++
	}
	out := []DiaDoTime{}
	for _, d := range chaves(por) {
		x := DiaDoTime{Dia: d, Bloqueios: bloqueios[d]}
		x.Avisos, x.Seguidos = m.avisosDoDia(d)
		for _, k := range slices.SortedFunc(maps.Keys(por[d]), ordemDoConsumo) {
			t := por[d][k]
			v := func(x float64) float64 { return max(arredondar(x), 0) }
			l := ModeloDoTime{Agente: k.agente, Modelo: k.modelo, Pedidos: t.Pedidos, USD: v(t.Custo), Economia: arredondar(t.Economia), Longo: v(t.ContextoGrande),
				Repeticao: v(t.Evitavel[Loop]), Repetido: v(t.Evitavel[Repetido]), Troca: v(t.Evitavel[TrocaModelo]), Pausa: v(t.Evitavel[Pausa]), Grandes: v(t.Evitavel[Gigante])}
			for _, n := range t.Tokens {
				l.Tokens += n
			}
			x.Modelos = append(x.Modelos, l)
		}
		x.Casos = casos[d]
		if x.Casos == nil {
			x.Casos = []CasoDoTime{}
		}
		out = append(out, x)
	}
	return out
}

func arredondar(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// Padrões de consumo (decisão 9C).
var padroes = [4]string{"contexto-longo", "saidas-grandes", "pausas", "repeticao"}

// Padrao classifica os últimos 30 dias pela maior fonte de custo acima do mínimo.
func (m *Medicao) Padrao() (nome string, parcelas [4]float64) {
	g := m.Relatorio(30).Geral
	if g.Custo <= 0 {
		return "enxuto", parcelas
	}
	nome = "enxuto"
	maior := m.r.Aviso.MinimoFracao
	for i, v := range [4]float64{g.ContextoGrande, g.Evitavel[Gigante], g.Evitavel[Pausa], g.Evitavel[Loop] + g.Evitavel[Repetido]} {
		parcelas[i] = math.Round(min(max(v/g.Custo, 0), 1)*1e4) / 1e4
		if parcelas[i] > maior {
			nome, maior = padroes[i], parcelas[i]
		}
	}
	return nome, parcelas
}
