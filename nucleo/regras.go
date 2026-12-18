// SPDX-License-Identifier: FSL-1.1-ALv2

// Package nucleo mede o custo de tokens a partir de eventos neutros.
// Não conhece nenhum agente: quem traduz os logs são os adaptadores.
package nucleo

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
)

//go:embed regras.json
var regrasJSON []byte

// Preco está em dólares por milhão de tokens.
type Preco struct {
	// Fonte aponta para Regras.Fontes: de onde veio o preço.
	Fonte       string  `json:"fonte"`
	Entrada     float64 `json:"entrada"`
	Saida       float64 `json:"saida"`
	Escrita5m   float64 `json:"escrita_5m"`
	Escrita1h   float64 `json:"escrita_1h"`
	Leitura     float64 `json:"leitura"`
	FatorRapido float64 `json:"fator_rapido"`
	LongoAcima  int64   `json:"contexto_longo_acima"`
	FatorLongo  float64 `json:"fator_contexto_longo"`
	// FatorLongoSaida vale para a saída, quando é diferente do fator da entrada.
	FatorLongoSaida float64 `json:"fator_contexto_longo_saida"`
	// MinutosCache é a validade do cache comum; 5 se não for informada.
	MinutosCache int64 `json:"minutos_cache"`
}

// Regras reúne todos os valores fixos do módulo, com versão.
type Regras struct {
	Versao   string `json:"versao"`
	PrecosEm string `json:"precos_consultados_em"`
	// Fontes diz onde e quando cada tabela de preços foi consultada (decisão 43K).
	Fontes map[string]struct {
		Endereco string `json:"endereco"`
		Em       string `json:"consultado_em"`
	} `json:"fontes"`
	CarPorToken       int64   `json:"caracteres_por_token"`
	Gigante           int64   `json:"saida_gigante_tokens"`
	GiganteManter     int64   `json:"saida_gigante_manter_tokens"`
	RepetidoMin       int64   `json:"repetido_minimo_tokens"`
	ContextoGrande    int64   `json:"contexto_grande_tokens"`
	CachePerdidoMin   float64 `json:"cache_perdido_minimo_tokens"`
	CachePerdidoFrac  float64 `json:"cache_perdido_minimo_fracao"`
	EncolheuFrac      float64 `json:"contexto_encolheu_fracao"`
	CompactacaoLinhas int     `json:"compactacao_minimo_linhas"`
	Aviso             struct {
		Referencia    int64   `json:"pedidos_de_referencia"`
		MinimoFracao  float64 `json:"contexto_longo_minimo_fracao"`
		AFrente       float64 `json:"pedidos_a_frente"`
		Resumo        float64 `json:"resumo_tokens"`
		TarefasSeguir int     `json:"tarefas_para_seguir"`
	} `json:"aviso"`
	Divisao struct {
		ProjecaoMinima int     `json:"projecao_minima_pedidos"`
		Releitura      float64 `json:"releitura_fracao"`
	} `json:"divisao"`
	Automacao struct {
		Vezes  float64 `json:"anormal_vezes"`
		Minimo int     `json:"anormal_minimo_execucoes"`
	} `json:"automacao"`
	Velocidade struct {
		SaidaMax int64   `json:"saida_maxima_tokens"`
		Minimo   int     `json:"minimo_respostas"`
		Faixas   []int64 `json:"faixas_contexto_tokens"`
	} `json:"velocidade"`
	Limites struct {
		Aviso         float64 `json:"aviso_pct"`
		AntesDeAcabar int     `json:"aviso_minutos_antes_de_acabar"`
	} `json:"limites"`
	Envio struct {
		MesesGuarda int `json:"meses_guarda"`
	} `json:"envio"`
	Modelos map[string]Preco `json:"modelos"`
	chaves  []string
}

// CarregarRegras lê as regras embutidas no binário.
func CarregarRegras() (*Regras, error) {
	r := &Regras{}
	if err := json.Unmarshal(regrasJSON, r); err != nil {
		return nil, err
	}
	for k := range r.Modelos {
		r.chaves = append(r.chaves, k)
	}
	// Chave mais longa primeiro: claude-opus-5-5 antes de claude-opus-5.
	sort.Slice(r.chaves, func(i, j int) bool {
		if len(r.chaves[i]) != len(r.chaves[j]) {
			return len(r.chaves[i]) > len(r.chaves[j])
		}
		return r.chaves[i] < r.chaves[j]
	})
	return r, nil
}

// PrecoDe devolve o preço do pedido. Modelo fora da tabela devolve false:
// nunca se adivinha o preço de uma versão desconhecida.
func (r *Regras) PrecoDe(modelo string, contexto int64, rapido bool) (Preco, bool) {
	k, ok := r.NaTabela(modelo)
	if !ok {
		return Preco{}, false
	}
	p := r.Modelos[k]
	f, s := 1.0, 1.0
	if p.LongoAcima > 0 && contexto > p.LongoAcima {
		f, s = p.FatorLongo, p.FatorLongo
		if p.FatorLongoSaida > 0 {
			s = p.FatorLongoSaida
		}
	}
	if rapido && p.FatorRapido > 0 {
		f, s = f*p.FatorRapido, s*p.FatorRapido
	}
	p.Entrada, p.Saida, p.Leitura = p.Entrada*f, p.Saida*s, p.Leitura*f
	p.Escrita5m, p.Escrita1h = p.Escrita5m*f, p.Escrita1h*f
	return p, true
}

// NaTabela devolve o nome do modelo como está na tabela de preços.
func (r *Regras) NaTabela(modelo string) (string, bool) {
	for _, k := range r.chaves {
		resto, ok := strings.CutPrefix(modelo, k)
		if !ok || (resto != "" && !strings.ContainsAny(resto[:1], "-[@")) {
			continue
		}
		if gpt := strings.HasPrefix(k, "gpt-"); gpt && !soData(resto) || !gpt && outraVersao(resto) {
			continue
		}
		return k, true
	}
	return "", false
}

// soData aceita o nome exato ou com data. Na OpenAI, outros sufixos têm preço próprio.
func soData(resto string) bool {
	if resto == "" {
		return true
	}
	n := 0
	for _, c := range resto[1:] {
		if c >= '0' && c <= '9' {
			n++
		} else if c != '-' {
			return false
		}
	}
	return resto[0] == '-' && n == 8
}

// outraVersao separa "-9" (outra versão) de "-20251001" (data da mesma versão).
func outraVersao(resto string) bool {
	if !strings.HasPrefix(resto, "-") {
		return false
	}
	s := resto[1:]
	if i := strings.IndexAny(s, "-[@"); i >= 0 {
		s = s[:i]
	}
	if s == "" || len(s) >= 8 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
