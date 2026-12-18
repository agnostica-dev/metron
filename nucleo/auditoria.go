// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"time"
)

// Leituras agrupa pedidos seguintes que pagaram o mesmo preço de releitura.
type Leituras struct {
	Preco   float64 `json:"preco_leitura"`
	Pedidos int64   `json:"pedidos"`
}

// Credito traz tudo o que é preciso para refazer a conta de uma economia (decisão 3C).
// Só números, datas e o identificador da conversa.
type Credito struct {
	Conversa string    `json:"conversa"`
	Aviso    time.Time `json:"aviso"`
	Acao     string    `json:"acao"` // compact ou clear
	Quando   time.Time `json:"quando"`
	Modelo   string    `json:"modelo"`
	Antes    int64     `json:"contexto_antes"`
	Depois   int64     `json:"contexto_depois"`
	// Gasto de resumir; zero no clear.
	Resumo       float64 `json:"resumo_tokens"`
	PrecoLeitura float64 `json:"preco_leitura_antes"`
	PrecoSaida   float64 `json:"preco_saida"`
	// Gasto de refazer o cache no primeiro pedido.
	Fresco     int64      `json:"tokens_novos"`
	Acrescimo  float64    `json:"preco_acima_da_leitura"`
	Seguintes  []Leituras `json:"pedidos_seguintes"`
	Gasto      float64    `json:"usd_gasto_para_recomecar"`
	USD        float64    `json:"usd_saldo"`
	Tokens     int64      `json:"tokens_saldo"`
	RegrasV    string     `json:"versao_regras"`
	PrecosEm   string     `json:"precos_consultados_em"`
	Referencia string     `json:"impressao_digital_da_origem"`
}

// Reducao é quanto a conversa encolheu.
func (c *Credito) Reducao() int64 { return max(c.Antes-c.Depois, 0) }

// Pedidos conta os pedidos que se beneficiaram.
func (c *Credito) Pedidos() (n int64) {
	for _, l := range c.Seguintes {
		n += l.Pedidos
	}
	return n
}

// Refazer recalcula o crédito a partir dos números guardados.
func (c *Credito) Refazer() (gasto, usd float64, tokens int64) {
	if c.Acao == "compact" { // o resumo relê a conversa e escreve o texto novo
		gasto = (float64(c.Antes)*c.PrecoLeitura + c.Resumo*c.PrecoSaida) / 1e6
		tokens = -c.Antes - int64(c.Resumo)
	}
	gasto += float64(c.Fresco) * c.Acrescimo / 1e6
	usd = -gasto
	for _, l := range c.Seguintes {
		usd += float64(l.Pedidos) * float64(c.Reducao()) * l.Preco / 1e6
		tokens += l.Pedidos * c.Reducao()
	}
	return gasto, usd, tokens
}

// Creditos devolve as economias apuradas, com a conta aberta.
func (m *Medicao) Creditos() []Credito { return m.creditos }

// Fechamento é o consumo de um dia que já terminou.
type Fechamento struct {
	Dia      string            `json:"dia"`
	Fuso     string            `json:"fuso"`
	Pedidos  int64             `json:"pedidos"`
	Tokens   [nClasses]int64   `json:"tokens_entrada_saida_escrita5m_escrita1h_leitura"`
	USD      [nClasses]float64 `json:"usd_entrada_saida_escrita5m_escrita1h_leitura"`
	Total    float64           `json:"usd"`
	RegrasV  string            `json:"versao_regras"`
	PrecosEm string            `json:"precos_consultados_em"`
}

// Fechamentos soma os dias anteriores a hoje.
func (m *Medicao) Fechamentos() (fs []Fechamento) {
	hoje := m.dia(m.agora)
	por := map[string]*Fechamento{}
	for i := range m.registros {
		g := &m.registros[i]
		d := m.dia(g.quando)
		if d == semData || d >= hoje {
			continue
		}
		f := por[d]
		if f == nil {
			f = &Fechamento{Dia: d, Fuso: m.fuso.String(), RegrasV: m.r.Versao, PrecosEm: m.r.PrecosEm}
			por[d] = f
		}
		f.Pedidos += g.t.Pedidos
		for k := range f.Tokens {
			f.Tokens[k] += g.t.Tokens[k]
			f.USD[k] += g.t.USD[k]
		}
	}
	for _, d := range chaves(por) {
		f := por[d]
		for _, v := range f.USD {
			f.Total += v
		}
		fs = append(fs, *f)
	}
	return fs
}

// Resultados da auditoria dos números da fornecedora (decisão 22A).
const (
	Coerente        = "coerente"
	TokensAMenos    = "o log tem mais tokens do que o total cobrado"
	PrecoDivergente = "o valor cobrado não corresponde aos tokens e à tabela de preços"
)

// auditar compara os registros da própria fornecedora entre si. Aponta divergência;
// nunca prova fraude, porque os dois registros vêm dela.
func (m *Medicao) auditar(c *conversa, d *ConferenciaDaConversa) {
	d.Resultado = Coerente
	for _, f := range d.Falta {
		if f < 0 {
			d.Resultado = TokensAMenos
			return
		}
	}
	minimo, maximo := 0.0, 0.0
	switch {
	case c.semValor:
		d.SemPreco = "a fornecedora informa só os tokens"
	case c.rapido:
		d.SemPreco = "modo rápido"
	}
	for mod, v := range c.agente.PorModelo {
		p, ok := m.r.PrecoDe(mod, 0, false)
		if !ok {
			d.SemPreco = "modelo fora da tabela"
		} else if v.Buscas > 0 {
			d.SemPreco = "buscas pagas"
		}
		// Preço por faixa: se o total do modelo cabe na primeira, nenhum pedido passou dela.
		q := p
		if p.LongoAcima > 0 && v.Tokens[Ent]+v.Tokens[W5]+v.Tokens[W1]+v.Tokens[Lei] > p.LongoAcima {
			q, _ = m.r.PrecoDe(mod, p.LongoAcima+1, false)
		}
		for k, x := range [nClasses]float64{p.Entrada, p.Saida, p.Escrita5m, p.Escrita1h, p.Leitura} {
			y := [nClasses]float64{q.Entrada, q.Saida, q.Escrita5m, q.Escrita1h, q.Leitura}[k]
			minimo += float64(v.Tokens[k]) * x / 1e6
			maximo += float64(v.Tokens[k]) * y / 1e6
		}
	}
	if d.SemPreco != "" {
		return
	}
	d.Esperado, d.PrecoConferido = minimo, true
	folga := 1e-6 + 1e-4*d.Agente
	if d.Agente < minimo-folga || d.Agente > maximo+folga {
		d.Resultado = PrecoDivergente
	}
}
