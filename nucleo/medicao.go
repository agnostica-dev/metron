// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Classes de token, na ordem dos vetores de Totais.
const (
	Ent = iota
	Sai
	W5
	W1
	Lei
	nClasses
)

// Causas de custo evitável. As três primeiras são firmes; as demais, estimadas.
const (
	Loop = iota
	Repetido
	TrocaModelo
	Pausa
	Gigante
	nCausas
)

// Totais acumula números de um recorte (geral, projeto, dia, conversa ou tarefa).
type Totais struct {
	Pedidos        int64             `json:"pedidos"`
	Tokens         [nClasses]int64   `json:"tokens_entrada_saida_escrita5m_escrita1h_leitura"`
	USD            [nClasses]float64 `json:"usd_entrada_saida_escrita5m_escrita1h_leitura"`
	Custo          float64           `json:"usd"`
	Evitavel       [nCausas]float64  `json:"usd_evitavel_loop_repetido_troca_pausa_gigante"`
	ContextoGrande float64           `json:"usd_contexto_grande"`
	CacheOutro     float64           `json:"usd_cache_refeito_outra_causa"`
	Compactacao    float64           `json:"usd_simulado_compactacao"`
	TokCompactacao int64             `json:"tokens_simulado_compactacao"`
	// Economia líquida estimada dos avisos seguidos; pode ser negativa.
	Economia    float64 `json:"usd_economia"`
	TokEconomia int64   `json:"tokens_economia"`
}

func (t *Totais) somar(o *Totais) {
	t.Pedidos += o.Pedidos
	for i := range t.Tokens {
		t.Tokens[i] += o.Tokens[i]
		t.USD[i] += o.USD[i]
	}
	for i := range t.Evitavel {
		t.Evitavel[i] += o.Evitavel[i]
	}
	t.Custo += o.Custo
	t.ContextoGrande += o.ContextoGrande
	t.CacheOutro += o.CacheOutro
	t.Compactacao += o.Compactacao
	t.TokCompactacao += o.TokCompactacao
	t.Economia += o.Economia
	t.TokEconomia += o.TokEconomia
}

// Firme e Estimado são as duas faixas de custo evitável.
func (t *Totais) Firme() float64 {
	return t.Evitavel[Loop] + t.Evitavel[Repetido] + t.Evitavel[TrocaModelo]
}
func (t *Totais) Estimado() float64 { return t.Evitavel[Pausa] + t.Evitavel[Gigante] }

// Recorte é um total com nome.
type Recorte struct {
	Nome     string    `json:"nome"`
	Projeto  string    `json:"projeto,omitempty"`
	Conversa string    `json:"conversa,omitempty"`
	Inicio   time.Time `json:"inicio,omitzero"`
	// Internos é o que o agente cobrou nesta conversa sem gravar no log (decisão 10A).
	Internos float64 `json:"usd_internos,omitempty"`
	Totais
}

// Total é o custo do log mais os pedidos internos.
func (r *Recorte) Total() float64 { return r.Custo + r.Internos }

// SaidaDeComando soma o custo das saídas de um programa no contexto.
type SaidaDeComando struct {
	Comando string  `json:"comando"`
	Vezes   int64   `json:"vezes"`
	Tokens  int64   `json:"tokens"`
	USD     float64 `json:"usd"`
}

// Conferencia compara o custo medido com o registrado pelo próprio agente.
type Conferencia struct {
	Conversas int     `json:"conversas"`
	Medido    float64 `json:"usd_medido"`
	Agente    float64 `json:"usd_agente"`
	Iguais    int     `json:"conversas_iguais"`
	Acima     int     `json:"conversas_medidas_acima_do_agente"`
	// Detalhe permite achar a causa de uma diferença.
	Detalhe []ConferenciaDaConversa `json:"detalhe"`
	// Divergentes e PrecoConferido resumem a auditoria (decisão 22A).
	Divergentes    int `json:"conversas_divergentes"`
	PrecoConferido int `json:"conversas_com_preco_conferido"`
	// SemPreco conta, por motivo, as conversas cujo valor não dá para conferir.
	SemPreco map[string]int `json:"motivos_sem_conferir_preco,omitempty"`
}

// ConferenciaDaConversa traz o que o agente registrou menos o que está no log.
type ConferenciaDaConversa struct {
	Conversa   string            `json:"conversa"`
	Medido     float64           `json:"usd_medido"`
	Agente     float64           `json:"usd_agente"`
	Falta      [nClasses]int64   `json:"tokens_fora_do_log"`
	FaltaUSD   [nClasses]float64 `json:"usd_fora_do_log"`
	Compactou  int               `json:"compactacoes"`
	Tarefas    int               `json:"tarefas"`
	Subagentes int               `json:"subagentes"`
	// Auditoria dos registros da fornecedora (decisão 22A).
	Resultado      string  `json:"resultado"`
	PrecoConferido bool    `json:"preco_conferido"`
	SemPreco       string  `json:"motivo_sem_conferir_preco,omitempty"`
	Esperado       float64 `json:"usd_pela_tabela,omitempty"`
}

// Relatorio é o resultado completo da medição.
type Relatorio struct {
	Agente   string `json:"agente"`
	RegrasV  string `json:"versao_regras"`
	PrecosEm string `json:"precos_consultados_em"`
	Dias     int    `json:"dias"`
	Geral    Totais `json:"geral"`
	// Internos soma os pedidos cobrados pelo agente e ausentes do log.
	Internos float64 `json:"usd_internos"`
	// SemRegistro conta as conversas em que não há como saber os internos.
	SemRegistro int              `json:"conversas_sem_registro_do_agente"`
	Modelos     []Recorte        `json:"por_modelo"`
	Projetos    []Recorte        `json:"por_projeto"`
	Agentes     []Recorte        `json:"por_agente,omitempty"` // só quando há mais de um
	PorDia      []Recorte        `json:"por_dia"`
	Conversas   []Recorte        `json:"por_conversa"`
	Tarefas     []Recorte        `json:"por_tarefa"`
	Saidas      []SaidaDeComando `json:"saidas_de_comando"`
	SemPreco    map[string]int64 `json:"modelos_sem_preco"`
	Conferencia Conferencia      `json:"conferencia"`
	// AvisosEmitidos e AvisosSeguidos contam os avisos de contexto longo do período.
	AvisosEmitidos int          `json:"avisos_emitidos"`
	AvisosSeguidos int          `json:"avisos_seguidos"`
	Divisao        Divisao      `json:"simulacao_divisao"`
	Diagnostico    *Diagnostico `json:"diagnostico_divisao,omitempty"`
	Avisos         []string     `json:"avisos"`
}

type registro struct {
	conversa int
	quando   time.Time
	modelo   string
	semPreco bool
	rapido   bool
	espera   time.Duration
	ctx      int64
	fresco   int64
	pFresco  float64 // preço médio pago pelo conteúdo novo
	pLeitura float64
	pSaida   float64
	escrita  float64 // preço de escrita de cache que esta conversa usa
	t        Totais
}

type tipoMarco int

const (
	marcoTarefa tipoMarco = iota
	marcoPedido
	marcoManual // o usuário mandou resumir
	marcoAuto   // o agente resumiu sozinho
	marcoSeguro // teste aprovado ou commit feito
	marcoIncerto
)

// marco é um acontecimento da conversa principal, na ordem do log.
type marco struct {
	tipo   tipoMarco
	quando time.Time
	reg    int // posição em registros; -1 se o pedido não foi contado
}

type chaveSaida struct{ comando, dia string }

// Total é o custo do log mais os pedidos internos.
func (r *Relatorio) Total() float64 { return r.Geral.Custo + r.Internos }

type conversa struct {
	projeto, id string
	tarefas     []time.Time
	inicio      time.Time
	modelos     map[string]*Totais
	compactou   int
	subagentes  int
	marcos      []marco
	provas      [NProvas]int
	rapido      bool // algum pedido no modo rápido
	agente      *CustoDoAgente
	cobrado     *[nClasses]int64
	semValor    bool   // o agente informa tokens, mas não o valor cobrado
	origem      string // agente que gravou o log
	ultimo      string // último modelo usado
	pasta       string
	semTela     bool
	incompleta  bool // teve pedido repetido, sem preço ou arquivo não lido por inteiro
}

// Medicao guarda os números lidos; cada período é um Relatorio dela.
type Medicao struct {
	r         *Regras
	agente    string
	agora     time.Time
	fuso      *time.Location
	vistos    map[string]struct{}
	saidas    map[chaveSaida]*SaidaDeComando
	conversas []*conversa
	indice    map[string]int
	registros []registro
	emitidos  []emitido
	creditos  []Credito
	bloqueios []marcaDeBloqueio
	limites   []Amostra
	Avisos    []string
}

// Medir lê todas as fontes do adaptador uma única vez. fuso define a virada do dia.
func Medir(a Adaptador, fontes []Fonte, r *Regras, agora time.Time, fuso *time.Location) *Medicao {
	m := &Medicao{r: r, agente: a.Nome(), agora: agora, fuso: fuso, vistos: map[string]struct{}{},
		saidas: map[chaveSaida]*SaidaDeComando{}, indice: map[string]int{}}
	ilegiveis := 0
	for _, f := range fontes {
		l, err := a.Ler(f)
		if err != nil {
			m.Avisos = append(m.Avisos, fmt.Sprintf("arquivo não lido por inteiro: %v", err))
		}
		if l == nil {
			continue
		}
		ilegiveis += l.Ilegiveis
		c := m.conversaDe(f)
		if l.Custo != nil {
			m.conversas[c].agente = l.Custo
		}
		if l.Pasta != "" && m.conversas[c].pasta == "" {
			m.conversas[c].pasta = l.Pasta
		}
		m.conversas[c].semTela = m.conversas[c].semTela || l.SemTela
		for _, t := range l.Bloqueios { // conversa copiada repete o bloqueio; Bloqueios junta
			m.bloqueios = append(m.bloqueios, marcaDeBloqueio{m.conversas[c].origem, t})
		}
		m.limites = append(m.limites, l.Limites...)
		if l.Cobrado != nil {
			if m.conversas[c].cobrado == nil {
				m.conversas[c].cobrado = &[nClasses]int64{}
			}
			for k, v := range l.Cobrado {
				m.conversas[c].cobrado[k] += v
			}
		}
		if err != nil {
			m.conversas[c].incompleta = true
		}
		if f.Subagente {
			m.conversas[c].subagentes++
		}
		for i, fio := range l.Fios {
			m.fio(c, fio, i == l.Principal && !f.Subagente)
		}
	}
	if ilegiveis > 0 {
		m.Avisos = append(m.Avisos, fmt.Sprintf("%d linhas ilegíveis nos logs", ilegiveis))
	}
	for _, c := range m.conversas {
		sort.Slice(c.tarefas, func(a, b int) bool { return c.tarefas[a].Before(c.tarefas[b]) })
	}
	m.valorizar()
	m.vistos = nil
	return m
}

// valorizar calcula o valor do total em tokens, para os agentes que não informam dólares.
// O que falta no log é atribuído ao último modelo da conversa.
func (m *Medicao) valorizar() {
	for _, c := range m.conversas {
		if c.cobrado == nil || c.agente != nil || c.ultimo == "" {
			continue
		}
		falta := *c.cobrado
		c.agente, c.semValor = &CustoDoAgente{PorModelo: map[string]UsoDoAgente{}}, true
		for mod, t := range c.modelos {
			c.agente.PorModelo[mod] = UsoDoAgente{USD: t.Custo, Tokens: t.Tokens}
			for k := range falta {
				falta[k] -= t.Tokens[k]
			}
		}
		u := c.agente.PorModelo[c.ultimo]
		p, _ := m.r.PrecoDe(c.ultimo, 0, false)
		for k, x := range [nClasses]float64{p.Entrada, p.Saida, p.Escrita5m, p.Escrita1h, p.Leitura} {
			u.Tokens[k] += falta[k]
			u.USD += float64(falta[k]) * x / 1e6
		}
		c.agente.PorModelo[c.ultimo] = u
	}
}

func (m *Medicao) conversaDe(f Fonte) int {
	k := f.Agente + "\x00" + f.Projeto + "\x00" + f.Conversa
	i, ok := m.indice[k]
	if !ok {
		i = len(m.conversas)
		m.indice[k] = i
		m.conversas = append(m.conversas, &conversa{projeto: f.Projeto, id: f.Conversa, origem: f.Agente, modelos: map[string]*Totais{}})
	}
	return i
}

// noContexto é uma saída de comando que segue ocupando o contexto.
type noContexto struct {
	comando string
	tokens  int64
}

type par struct{ chamada, resultado Hash }

// fio percorre uma conversa (ou subagente) na ordem em que aconteceu.
func (m *Medicao) fio(ci int, evs []Evento, principal bool) {
	conv := m.conversas[ci]
	ferr := map[string]Ferramenta{}
	res := map[string]Hash{}
	for i := range evs {
		switch evs[i].Tipo {
		case Chamada:
			for _, f := range evs[i].Pedido.Ferramentas {
				ferr[f.ID] = f
			}
		case Resultado:
			res[evs[i].FerramentaID] = evs[i].Conteudo
		}
	}
	vezes := map[par]int{}
	presentes := map[par]struct{}{}
	// Índice 0: repetido; 1: gigante; 2: simulação da compactação.
	var novo, carga [3]int64
	var saidasNovas, saidasCarga []noContexto
	limpar := func() {
		clear(presentes)
		novo, carga = [3]int64{}, [3]int64{}
		saidasNovas, saidasCarga = nil, nil
	}
	concluir := func(c Conclusao, e *Evento) {
		if !principal || c == NaoConclui || e.Erro {
			return
		}
		t := marcoSeguro
		if c == Incerto {
			conv.provas[e.Prova]++
			if e.Prova != Aprovado {
				t = marcoIncerto
			}
		}
		if e.Prova != Reprovado {
			conv.marcos = append(conv.marcos, marco{t, e.Quando, -1})
		}
	}
	var ant struct {
		ok     bool
		ctx    int64
		modelo string
		quando time.Time
		ttl    time.Duration
	}
	for i := range evs {
		e := &evs[i]
		switch e.Tipo {
		case Usuario:
			clear(vezes)
			if e.Tarefa && !e.Quando.IsZero() {
				conv.tarefas = append(conv.tarefas, e.Quando)
				if principal {
					conv.marcos = append(conv.marcos, marco{marcoTarefa, e.Quando, -1})
				}
			}
		case Compactou:
			conv.compactou++
			if principal {
				t := marcoManual
				if e.Automatica {
					t = marcoAuto
				}
				conv.marcos = append(conv.marcos, marco{t, e.Quando, -1})
			}
			limpar()
		case Etapa:
			concluir(e.Conclui, e)
		case Resultado:
			f, ok := ferr[e.FerramentaID]
			k := par{f.Hash, e.Conteudo}
			_, ja := presentes[k]
			if ok && ja && e.Tokens >= m.r.RepetidoMin {
				novo[0] += e.Tokens
			} else if e.Tokens > m.r.Gigante {
				novo[1] += e.Tokens - m.r.GiganteManter
			}
			if ok {
				presentes[k] = struct{}{}
			}
			novo[2] += e.Poupaveis
			if ok {
				concluir(f.Conclui, e)
			}
			if f.Comando != "" {
				saidasNovas = append(saidasNovas, noContexto{f.Comando, e.Tokens})
			}
		case Chamada:
			p := e.Pedido
			ctx := p.Contexto()
			if ant.ok && float64(ctx) < m.r.EncolheuFrac*float64(ant.ctx) {
				limpar()
			}
			emLoop := len(p.Ferramentas) > 0
			for _, f := range p.Ferramentas {
				h, ok := res[f.ID]
				if !ok || vezes[par{f.Hash, h}] < 2 {
					emLoop = false
				}
			}
			for _, f := range p.Ferramentas {
				if h, ok := res[f.ID]; ok {
					vezes[par{f.Hash, h}]++
				}
			}
			_, repetido := m.vistos[p.ID]
			m.vistos[p.ID] = struct{}{}
			conta := !repetido
			pr, temPreco := m.r.PrecoDe(p.Modelo, ctx, p.Rapido)
			conv.rapido, conv.ultimo = conv.rapido || p.Rapido, p.Modelo
			if !conta || !temPreco {
				conv.incompleta = true
			}
			if conta {
				var t Totais
				t.Pedidos = 1
				t.Tokens = [nClasses]int64{p.Entrada, p.Saida, p.Escrita5m, p.Escrita1h, p.Leitura}
				if temPreco {
					precos := [nClasses]float64{pr.Entrada, pr.Saida, pr.Escrita5m, pr.Escrita1h, pr.Leitura}
					for k := range precos {
						t.USD[k] = float64(t.Tokens[k]) * precos[k] / 1e6
						t.Custo += t.USD[k]
					}
					if ctx > m.r.ContextoGrande {
						t.ContextoGrande = t.Custo
					}
					fresco := p.Entrada + p.Escrita5m + p.Escrita1h
					pf := 0.0
					if fresco > 0 {
						pf = (t.USD[Ent] + t.USD[W5] + t.USD[W1]) * 1e6 / float64(fresco)
					}
					valor := func(k int) float64 {
						return (float64(min(novo[k], fresco))*pf + float64(min(carga[k], p.Leitura))*pr.Leitura) / 1e6
					}
					if emLoop {
						t.Evitavel[Loop] = t.Custo
					} else {
						t.Evitavel[Repetido] = valor(0)
						t.Evitavel[Gigante] = valor(1)
						if ant.ok && float64(ctx) >= m.r.EncolheuFrac*float64(ant.ctx) {
							perdido := min(max(ant.ctx-p.Leitura, 0), fresco)
							if float64(perdido) > math.Max(m.r.CachePerdidoMin, m.r.CachePerdidoFrac*float64(ant.ctx)) {
								extra := float64(perdido) * math.Max(pf-pr.Leitura, 0) / 1e6
								var pausa time.Duration
								if !p.Quando.IsZero() && !ant.quando.IsZero() {
									pausa = p.Quando.Sub(ant.quando)
								}
								switch {
								case ant.modelo != p.Modelo:
									t.Evitavel[TrocaModelo] = extra
								case pausa > ant.ttl:
									t.Evitavel[Pausa] = extra
								default:
									t.CacheOutro = extra
								}
							}
						}
						soma := t.Firme() + t.Estimado()
						if soma > t.Custo && t.Custo > 0 {
							for k := range t.Evitavel {
								t.Evitavel[k] *= t.Custo / soma
							}
						}
					}
					// Simulação: fora do evitável, porque ainda não é uma intervenção.
					t.Compactacao = valor(2)
					t.TokCompactacao = min(novo[2], fresco)
					m.custoDasSaidas(p.Quando, saidasNovas, fresco, pf, true)
					m.custoDasSaidas(p.Quando, saidasCarga, p.Leitura, pr.Leitura, false)
					if conv.modelos[p.Modelo] == nil {
						conv.modelos[p.Modelo] = &Totais{}
					}
					conv.modelos[p.Modelo].somar(&t)
				}
				g := registro{conversa: ci, quando: p.Quando, modelo: p.Modelo, semPreco: !temPreco, ctx: ctx, rapido: p.Rapido, espera: p.Espera,
					fresco: p.Entrada + p.Escrita5m + p.Escrita1h, pLeitura: pr.Leitura, pSaida: pr.Saida, t: t}
				if g.fresco > 0 {
					g.pFresco = (t.USD[Ent] + t.USD[W5] + t.USD[W1]) * 1e6 / float64(g.fresco)
				}
				if g.escrita = pr.Escrita5m; ant.ttl == time.Hour || p.Escrita1h > 0 {
					g.escrita = pr.Escrita1h
				}
				m.registros = append(m.registros, g)
			}
			if principal {
				r := -1
				if conta {
					r = len(m.registros) - 1
				}
				conv.marcos = append(conv.marcos, marco{marcoPedido, p.Quando, r})
			}
			for k := range novo {
				carga[k] += novo[k]
				novo[k] = 0
			}
			saidasCarga = juntar(saidasCarga, saidasNovas)
			saidasNovas = nil
			ttl := ant.ttl
			if p.Escrita1h > 0 {
				ttl = time.Hour
			} else if p.Escrita5m > 0 || !ant.ok {
				ttl = 5 * time.Minute
				if pr.MinutosCache > 0 {
					ttl = time.Duration(pr.MinutosCache) * time.Minute
				}
			}
			ant.ok, ant.ctx, ant.modelo, ant.quando, ant.ttl = true, ctx, p.Modelo, p.Quando, ttl
		}
	}
}

// juntar soma por comando, para o custo por pedido não crescer com o tamanho da conversa.
func juntar(carga, novas []noContexto) []noContexto {
novas:
	for _, n := range novas {
		for i := range carga {
			if carga[i].comando == n.comando {
				carga[i].tokens += n.tokens
				continue novas
			}
		}
		carga = append(carga, n)
	}
	return carga
}

func (m *Medicao) custoDasSaidas(quando time.Time, s []noContexto, limite int64, preco float64, chegou bool) {
	var soma int64
	for _, x := range s {
		soma += x.tokens
	}
	if soma == 0 {
		return
	}
	f := 1.0
	if soma > limite { // o agente não mandou tudo ao modelo
		f = float64(limite) / float64(soma)
	}
	for _, x := range s {
		k := chaveSaida{x.comando, m.dia(quando)}
		d := m.saidas[k]
		if d == nil {
			d = &SaidaDeComando{Comando: x.comando}
			m.saidas[k] = d
		}
		if chegou {
			d.Vezes++
			d.Tokens += x.tokens
		}
		d.USD += float64(x.tokens) * f * preco / 1e6
	}
}

const semData = "sem data"

func (m *Medicao) dia(t time.Time) string {
	if t.IsZero() {
		return semData
	}
	return t.In(m.fuso).Format("2006-01-02")
}

// Relatorio soma um período. dias=1 é hoje; 7 é hoje e os seis dias anteriores; 0 é tudo.
func (m *Medicao) Relatorio(dias int) *Relatorio {
	r := &Relatorio{Agente: m.agente, RegrasV: m.r.Versao, PrecosEm: m.r.PrecosEm, Dias: dias,
		SemPreco: map[string]int64{}, Avisos: m.Avisos}
	desde := ""
	if dias > 0 {
		desde = m.agora.In(m.fuso).AddDate(0, 0, 1-dias).Format("2006-01-02")
	}
	// "sem data" vem depois de qualquer data: só entra no período completo.
	dentro := func(dia string) bool { return desde == "" || dia != semData && dia >= desde }
	proj, pdias, tarefas := map[string]*Recorte{}, map[string]*Recorte{}, map[[2]int]*Recorte{}
	agentes := map[string]*Recorte{}
	modelos, saidas := map[string]*Recorte{}, map[string]*SaidaDeComando{}
	cortadas := map[int]bool{}
	convs := make([]Recorte, len(m.conversas))
	for i, c := range m.conversas {
		convs[i] = Recorte{Nome: c.id, Projeto: c.projeto}
	}
	pega := func(mp map[string]*Recorte, k string) *Recorte {
		if mp[k] == nil {
			mp[k] = &Recorte{Nome: k}
		}
		return mp[k]
	}
	for _, a := range m.emitidos {
		if dentro(m.dia(a.quando)) {
			r.AvisosEmitidos++
			if a.seguido {
				r.AvisosSeguidos++
			}
		}
	}
	for i := range m.registros {
		g := &m.registros[i]
		c := m.conversas[g.conversa]
		dia := m.dia(g.quando)
		if !dentro(dia) {
			cortadas[g.conversa] = true
			continue
		}
		if g.semPreco {
			r.SemPreco[g.modelo]++
		}
		pega(modelos, g.modelo).somar(&g.t)
		r.Geral.somar(&g.t)
		pega(proj, c.projeto).somar(&g.t)
		pega(agentes, c.origem).somar(&g.t)
		pega(pdias, dia).somar(&g.t)
		cv := &convs[g.conversa]
		cv.somar(&g.t)
		if !g.quando.IsZero() && (cv.Inicio.IsZero() || g.quando.Before(cv.Inicio)) {
			cv.Inicio = g.quando
		}
		// Subagentes contam na tarefa que estava aberta quando rodaram.
		n := sort.Search(len(c.tarefas), func(j int) bool { return c.tarefas[j].After(g.quando) })
		k := [2]int{g.conversa, n}
		if tarefas[k] == nil {
			tarefas[k] = &Recorte{Nome: fmt.Sprintf("tarefa %d", n), Projeto: c.projeto, Conversa: c.id}
			if n > 0 {
				tarefas[k].Inicio = c.tarefas[n-1]
			} else {
				tarefas[k].Nome = "antes da primeira tarefa"
			}
		}
		tarefas[k].somar(&g.t)
	}
	for i, c := range m.conversas {
		// Sem nenhum pedido no log não há data: a conversa só entra no período completo, se foi cobrada.
		if convs[i].Pedidos == 0 && (dias > 0 || c.agente == nil || c.agente.custo() == 0) {
			continue
		}
		// Conversa que começou antes do período não permite separar os internos dele.
		if c.agente == nil || c.incompleta || cortadas[i] {
			r.SemRegistro++
			r.Conversas = append(r.Conversas, convs[i])
			continue
		}
		d := ConferenciaDaConversa{Conversa: c.id, Compactou: c.compactou, Tarefas: len(c.tarefas), Subagentes: c.subagentes, Medido: convs[i].Custo}
		for _, mod := range chaves(c.agente.PorModelo) {
			v := c.agente.PorModelo[mod]
			d.Agente += v.USD
			t := c.modelos[mod]
			if t == nil {
				t = &Totais{}
			}
			pr, _ := m.r.PrecoDe(mod, 0, false)
			precos := [nClasses]float64{pr.Entrada, pr.Saida, pr.Escrita5m, pr.Escrita1h, pr.Leitura}
			for k := range precos {
				f := v.Tokens[k] - t.Tokens[k]
				d.Falta[k] += f
				d.FaltaUSD[k] += float64(f) * precos[k] / 1e6
			}
		}
		m.auditar(c, &d)
		cf := &r.Conferencia
		cf.Conversas++
		if d.Resultado != Coerente {
			cf.Divergentes++
		}
		if d.PrecoConferido {
			cf.PrecoConferido++
		} else if d.SemPreco != "" {
			if cf.SemPreco == nil {
				cf.SemPreco = map[string]int{}
			}
			cf.SemPreco[d.SemPreco]++
		}
		cf.Medido += d.Medido
		cf.Agente += d.Agente
		cf.Detalhe = append(cf.Detalhe, d)
		switch dif := d.Agente - d.Medido; {
		case math.Abs(dif) < 1e-6:
			cf.Iguais++
		case dif > 0:
			convs[i].Internos = dif
			r.Internos += dif
			pega(proj, c.projeto).Internos += dif
			pega(agentes, c.origem).Internos += dif
		default: // o log nunca deveria custar mais do que o agente cobrou
			cf.Acima++
		}
		r.Conversas = append(r.Conversas, convs[i])
	}
	for _, k := range chaves(proj) {
		r.Projetos = append(r.Projetos, *proj[k])
	}
	if len(agentes) > 1 {
		for _, k := range chaves(agentes) {
			r.Agentes = append(r.Agentes, *agentes[k])
		}
	}
	for _, k := range chaves(pdias) {
		r.PorDia = append(r.PorDia, *pdias[k])
	}
	for _, k := range chaves(modelos) {
		r.Modelos = append(r.Modelos, *modelos[k])
	}
	ks := make([][2]int, 0, len(tarefas))
	for k := range tarefas {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(a, b int) bool { return ks[a][0] < ks[b][0] || ks[a][0] == ks[b][0] && ks[a][1] < ks[b][1] })
	for _, k := range ks {
		r.Tarefas = append(r.Tarefas, *tarefas[k])
	}
	ss := make([]chaveSaida, 0, len(m.saidas))
	for k := range m.saidas {
		if dentro(k.dia) {
			ss = append(ss, k)
		}
	}
	sort.Slice(ss, func(a, b int) bool {
		return ss[a].comando < ss[b].comando || ss[a].comando == ss[b].comando && ss[a].dia < ss[b].dia
	})
	for _, k := range ss {
		d := saidas[k.comando]
		if d == nil {
			d = &SaidaDeComando{Comando: k.comando}
			saidas[k.comando] = d
		}
		d.Vezes += m.saidas[k].Vezes
		d.Tokens += m.saidas[k].Tokens
		d.USD += m.saidas[k].USD
	}
	for _, k := range chaves(saidas) {
		r.Saidas = append(r.Saidas, *saidas[k])
	}
	sort.SliceStable(r.Conferencia.Detalhe, func(a, b int) bool {
		x, y := r.Conferencia.Detalhe[a], r.Conferencia.Detalhe[b]
		return math.Abs(x.Agente-x.Medido) > math.Abs(y.Agente-y.Medido)
	})
	porCusto := func(s []Recorte) { sort.SliceStable(s, func(a, b int) bool { return s[a].Total() > s[b].Total() }) }
	porCusto(r.Projetos)
	porCusto(r.Agentes)
	porCusto(r.Modelos)
	porCusto(r.Conversas)
	porCusto(r.Tarefas)
	sort.SliceStable(r.Saidas, func(a, b int) bool { return r.Saidas[a].USD > r.Saidas[b].USD })
	r.Divisao = m.simularDivisao(dentro)
	if dias == 0 {
		d := m.diagnosticar(dentro)
		r.Diagnostico = &d
	}
	return r
}

func chaves[V any](m map[string]V) []string {
	k := make([]string, 0, len(m))
	for s := range m {
		k = append(k, s)
	}
	sort.Strings(k)
	return k
}
