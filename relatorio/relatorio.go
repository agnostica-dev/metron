// SPDX-License-Identifier: FSL-1.1-ALv2

// Package relatorio gera a página HTML local. Só exibe números do núcleo; não calcula custo.
package relatorio

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"metron.agnostica.dev/automacao"
	"metron.agnostica.dev/extrato"
	"metron.agnostica.dev/nucleo"
)

//go:embed pagina.html
var pagina string

// maxLinhas limita cada tabela embutida; o restante entra somado em uma linha.
const maxLinhas = 1000

type linha struct {
	Nome     string  `json:"n"`
	Projeto  string  `json:"p,omitempty"`
	Pedidos  int64   `json:"q"`
	Tarefas  int     `json:"t,omitempty"`
	Tokens   int64   `json:"k"`
	Longo    float64 `json:"l"` // parcela do custo com contexto longo
	Internos float64 `json:"i,omitempty"`
	Custo    float64 `json:"c"`
	Economia float64 `json:"e,omitempty"`
}

type tabela struct {
	Linhas []linha `json:"linhas"`
	Resto  int     `json:"resto,omitempty"`
	RestoC float64 `json:"restoCusto,omitempty"`
}

// Destaque explica um achado: o que é, o impacto e o que pode ser feito.
type Destaque struct {
	Titulo  string  `json:"titulo"`
	OQueE   string  `json:"oque"`
	Fazer   string  `json:"fazer"`
	Impacto float64 `json:"usd"`
}

type valor struct {
	Nome   string  `json:"n"`
	Ajuda  string  `json:"a"`
	Tokens int64   `json:"k,omitempty"`
	USD    float64 `json:"c"`
}

type periodo struct {
	Nome        string           `json:"nome"`
	Total       float64          `json:"total"`
	Divisao     nucleo.Divisao   `json:"divisao"`
	Economia    float64          `json:"economia"`
	TokEconomia int64            `json:"tokEconomia"`
	Emitidos    int              `json:"emitidos"`
	Seguidos    int              `json:"seguidos"`
	Internos    float64          `json:"internos"`
	Pedidos     int64            `json:"pedidos"`
	NTarefas    int              `json:"ntarefas"`
	NConversas  int              `json:"nconversas"`
	Longo       float64          `json:"longo"`
	Destaques   []Destaque       `json:"destaques"`
	Partes      []valor          `json:"partes"`
	Firme       []valor          `json:"firme"`
	Estimado    []valor          `json:"estimado"`
	Dias        []valor          `json:"dias"`
	DiasFora    int              `json:"diasFora,omitempty"`
	Tarefas     tabela           `json:"tarefas"`
	Conversas   tabela           `json:"conversas"`
	Projetos    tabela           `json:"projetos"`
	Modelos     tabela           `json:"modelos"`
	Agentes     tabela           `json:"agentes"`
	SemConferir map[string]int   `json:"semConferir,omitempty"`
	Saidas      []saida          `json:"saidas"`
	SemRegistro int              `json:"semRegistro"`
	Conferidas  int              `json:"conferidas"`
	Iguais      int              `json:"iguais"`
	Acima       int              `json:"acima"`
	Divergentes int              `json:"divergentes"`
	PrecoOk     int              `json:"precoConferido"`
	SemPreco    map[string]int64 `json:"semPreco"`
}

type saida struct {
	Nome   string  `json:"n"`
	Vezes  int64   `json:"v"`
	Tokens int64   `json:"k"`
	USD    float64 `json:"c"`
}

// Extras reúne o que não vem da medição.
type Extras struct {
	Versao, Situacao, Selo string
	Extrato                *extrato.Estado
	ErroExtrato            error
	Automacoes             []automacao.Resumo
	Soltas                 []nucleo.Trecho
	Limites                []nucleo.Limite
	Bloqueios              []nucleo.Bloqueio
	Velocidades            []nucleo.Velocidade
	SitLimites             string
}

type limite struct {
	Agente string  `json:"a"`
	Janela int64   `json:"m"`
	Pct    float64 `json:"p"`
	Renova string  `json:"r"`
	Acaba  string  `json:"f,omitempty"`
}

type bloqueio struct {
	Agente  string  `json:"a"`
	Quando  string  `json:"d"`
	Pedidos int64   `json:"q"`
	Tokens  int64   `json:"k"`
	USD     float64 `json:"c"`
	Longo   float64 `json:"l"`
	Projeto string  `json:"p"`
	Maior   float64 `json:"m"`
}

type economia struct {
	Quando  string  `json:"d"`
	Acao    string  `json:"a"`
	Antes   int64   `json:"x"`
	Depois  int64   `json:"y"`
	Pedidos int64   `json:"q"`
	Gasto   float64 `json:"g"`
	USD     float64 `json:"c"`
	Tokens  int64   `json:"k"`
}

type quadro struct {
	N      int        `json:"n"`
	Desde  string     `json:"desde"`
	Dias   int        `json:"dias"`
	USD    float64    `json:"usd"`
	Tokens int64      `json:"tokens"`
	Total  int        `json:"total"`
	Linhas []economia `json:"linhas"`
	Selo   string     `json:"selo"`
	Erro   string     `json:"erro,omitempty"`
}

func quadroDe(x Extras, fuso *time.Location) (q quadro) {
	q.Linhas, q.Selo = []economia{}, x.Selo
	if x.ErroExtrato != nil {
		q.Erro = x.ErroExtrato.Error()
	}
	if x.Extrato == nil || x.Extrato.N == 0 {
		return q
	}
	q.N, q.Dias, q.Desde = x.Extrato.N, len(x.Extrato.Dias), x.Extrato.Desde.In(fuso).Format("02/01/2006")
	for i, c := range x.Extrato.Lista() {
		q.Total++
		q.USD += c.USD
		q.Tokens += c.Tokens
		if i < maxLinhas {
			q.Linhas = append(q.Linhas, economia{c.Quando.In(fuso).Format("02/01/2006 15:04"), "/" + c.Acao, c.Antes, c.Depois, c.Pedidos(), c.Gasto, c.USD, c.Tokens})
		}
	}
	return q
}

type dados struct {
	Automacoes  []automacao.Resumo  `json:"automacoes"`
	Limites     []limite            `json:"limites"`
	Bloqueios   []bloqueio          `json:"bloqueios"`
	NBloqueios  int                 `json:"nbloqueios"`
	Velocidades []nucleo.Velocidade `json:"velocidades"`
	SitLimites  string              `json:"sitLimites"`
	Soltas      int                 `json:"soltas"`
	SoltasUSD   float64             `json:"soltasUsd"`
	Extrato     quadro              `json:"extrato"`
	Versao      string              `json:"versao"`
	Regras      string              `json:"regras"`
	PrecosEm    string              `json:"precosEm"`
	Agente      string              `json:"agente"`
	Situacao    string              `json:"situacao"`
	Gerado      string              `json:"gerado"`
	Avisos      []string            `json:"avisos"`
	Periodos    []periodo           `json:"periodos"`
}

// Gerar monta a página com os períodos hoje, 7 dias, 30 dias e tudo.
func Gerar(m *nucleo.Medicao, x Extras, agora time.Time, fuso *time.Location) ([]byte, error) {
	d := dados{Extrato: quadroDe(x, fuso), Versao: x.Versao, Situacao: x.Situacao, Gerado: agora.In(fuso).Format("02/01/2006 15:04"), Avisos: m.Avisos}
	d.Automacoes, d.Soltas = append([]automacao.Resumo{}, x.Automacoes...), len(x.Soltas)
	for _, t := range x.Soltas {
		d.SoltasUSD += t.USD
	}
	const dh = "02/01/2006 15:04"
	d.Limites, d.Bloqueios, d.NBloqueios, d.SitLimites = []limite{}, []bloqueio{}, len(x.Bloqueios), x.SitLimites
	d.Velocidades = append([]nucleo.Velocidade{}, x.Velocidades...)
	for _, l := range x.Limites {
		v := limite{Agente: l.Agente, Janela: l.Minutos, Pct: l.Pct, Renova: l.Renova.In(fuso).Format(dh)}
		if !l.Acaba.IsZero() && l.Acaba.After(agora) {
			v.Acaba = l.Acaba.In(fuso).Format(dh)
		}
		d.Limites = append(d.Limites, v)
	}
	for i := len(x.Bloqueios) - 1; i >= 0 && len(d.Bloqueios) < 20; i-- {
		b := &x.Bloqueios[i]
		d.Bloqueios = append(d.Bloqueios, bloqueio{b.Agente, b.Quando.In(fuso).Format(dh), b.Pedidos, b.Tokens, b.USD, b.Longo, b.Projeto, b.Maior})
	}
	for _, p := range []struct {
		nome string
		dias int
	}{{"Hoje", 1}, {"7 dias", 7}, {"30 dias", 30}, {"Tudo", 0}} {
		r := m.Relatorio(p.dias)
		d.Agente, d.Regras, d.PrecosEm = r.Agente, r.RegrasV, r.PrecosEm
		d.Periodos = append(d.Periodos, montar(p.nome, r, agora.In(fuso), fuso))
	}
	// json.Marshal escapa <, > e &: nenhum nome consegue fechar a marca <script>.
	js, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	const marca = "/*DADOS*/null"
	if strings.Count(pagina, marca) != 1 {
		return nil, fmt.Errorf("modelo da página sem a marca de dados")
	}
	return bytes.Replace([]byte(pagina), []byte(marca), js, 1), nil
}

func tokens(t *nucleo.Totais) (s int64) {
	for _, v := range t.Tokens {
		s += v
	}
	return s
}

func montar(nome string, r *nucleo.Relatorio, agora time.Time, fuso *time.Location) periodo {
	g := &r.Geral
	p := periodo{Nome: nome, Total: r.Total(), Internos: r.Internos, Pedidos: g.Pedidos, NTarefas: len(r.Tarefas),
		NConversas: len(r.Conversas), Longo: g.ContextoGrande, SemRegistro: r.SemRegistro, Conferidas: r.Conferencia.Conversas,
		Iguais: r.Conferencia.Iguais, Acima: r.Conferencia.Acima, Divergentes: r.Conferencia.Divergentes, PrecoOk: r.Conferencia.PrecoConferido, SemPreco: r.SemPreco, Divisao: r.Divisao, Economia: g.Economia, TokEconomia: g.TokEconomia, Emitidos: r.AvisosEmitidos, Seguidos: r.AvisosSeguidos, Destaques: Destaques(r), Saidas: []saida{}}
	p.Partes = []valor{
		{"Contexto relido", "A cada pedido, o agente lê de novo a conversa inteira. Cada leitura é barata, mas acontece muitas vezes.", g.Tokens[nucleo.Lei], g.USD[nucleo.Lei]},
		{"Contexto novo", "Textos, arquivos e resultados que entram na conversa e ficam guardados para as próximas leituras.", g.Tokens[nucleo.W5] + g.Tokens[nucleo.W1], g.USD[nucleo.W5] + g.USD[nucleo.W1]},
		{"Respostas do modelo", "O que o modelo escreve: raciocínio, código e texto.", g.Tokens[nucleo.Sai], g.USD[nucleo.Sai]},
		{"Entrada sem cache", "Texto enviado que não fica guardado.", g.Tokens[nucleo.Ent], g.USD[nucleo.Ent]},
		{"Pedidos internos do agente", "Cobrados pelo agente e ausentes do log, como resumos e sugestões automáticas.", 0, r.Internos},
	}
	sort.SliceStable(p.Partes, func(a, b int) bool { return p.Partes[a].USD > p.Partes[b].USD })
	e := g.Evitavel
	p.Firme = []valor{{Nome: "Repetição sem progresso", Ajuda: "A mesma chamada com o mesmo resultado, da terceira vez em diante.", USD: e[nucleo.Loop]},
		{Nome: "Conteúdo repetido", Ajuda: "Um resultado idêntico que já estava na conversa.", USD: e[nucleo.Repetido]},
		{Nome: "Troca de modelo no meio da conversa", Ajuda: "Cada modelo precisa reler tudo sem o desconto do cache.", USD: e[nucleo.TrocaModelo]}}
	p.Estimado = []valor{{Nome: "Retomada após pausa", Ajuda: "O cache expira, e a conversa é processada de novo pelo preço cheio.", USD: e[nucleo.Pausa]},
		{Nome: "Resultados muito grandes", Ajuda: "Resultados de ferramentas com mais de 10 mil tokens.", USD: e[nucleo.Gigante]}}
	p.Dias, p.DiasFora = porDia(r, agora)
	hora := func(t time.Time) string {
		if t.IsZero() {
			return "sem data"
		}
		return t.In(fuso).Format("02/01/2006 15:04")
	}
	nt := map[string]int{}
	for i := range r.Tarefas {
		nt[r.Tarefas[i].Projeto+"\x00"+r.Tarefas[i].Conversa]++
	}
	p.Tarefas = tabelaDe(r.Tarefas, func(x *nucleo.Recorte, l *linha) {
		if !x.Inicio.IsZero() { // senão, fica "antes da primeira tarefa"
			l.Nome = hora(x.Inicio)
		}
	})
	p.Conversas = tabelaDe(r.Conversas, func(x *nucleo.Recorte, l *linha) {
		l.Nome, l.Tarefas = hora(x.Inicio), nt[x.Projeto+"\x00"+x.Nome]
	})
	p.Projetos = tabelaDe(r.Projetos, nil)
	p.Modelos = tabelaDe(r.Modelos, nil)
	p.Agentes = tabelaDe(r.Agentes, nil)
	p.SemConferir = r.Conferencia.SemPreco
	for i, s := range r.Saidas {
		if i == 20 {
			break
		}
		p.Saidas = append(p.Saidas, saida{s.Comando, s.Vezes, s.Tokens, s.USD})
	}
	return p
}

func tabelaDe(rs []nucleo.Recorte, ajusta func(*nucleo.Recorte, *linha)) tabela {
	t := tabela{Linhas: []linha{}}
	for i := range rs {
		x := &rs[i]
		if i >= maxLinhas {
			t.Resto++
			t.RestoC += x.Total()
			continue
		}
		l := linha{Nome: x.Nome, Projeto: x.Projeto, Pedidos: x.Pedidos, Tokens: tokens(&x.Totais), Internos: x.Internos, Custo: x.Total(), Economia: x.Economia}
		if x.Custo > 0 {
			l.Longo = x.ContextoGrande / x.Custo
		}
		if ajusta != nil {
			ajusta(x, &l)
		}
		t.Linhas = append(t.Linhas, l)
	}
	return t
}

// porDia preenche os dias sem uso com zero. Mostra no máximo os últimos 60.
func porDia(r *nucleo.Relatorio, agora time.Time) ([]valor, int) {
	custo := map[string]float64{}
	primeiro := ""
	for _, d := range r.PorDia {
		if _, err := time.Parse("2006-01-02", d.Nome); err != nil {
			continue
		}
		custo[d.Nome] = d.Custo
		if primeiro == "" || d.Nome < primeiro {
			primeiro = d.Nome
		}
	}
	n := r.Dias
	if n == 0 || n > 60 {
		n = 60
	}
	v := []valor{}
	meio := time.Date(agora.Year(), agora.Month(), agora.Day(), 12, 0, 0, 0, time.UTC)
	for i := n - 1; i >= 0; i-- {
		k := meio.AddDate(0, 0, -i).Format("2006-01-02")
		if r.Dias == 0 && k < primeiro {
			continue
		}
		v = append(v, valor{Nome: k, USD: custo[k]})
		delete(custo, k)
	}
	return v, len(custo)
}

// Destaques aplica regras fixas: só entra o que pesa, do maior para o menor.
func Destaques(r *nucleo.Relatorio) []Destaque {
	ds := []Destaque{}
	total := r.Total()
	if total <= 0 {
		return ds
	}
	pct := func(v float64) string { return strings.Replace(fmt.Sprintf("%.0f%%", 100*v/total), ".", ",", 1) }
	add := func(minimo, usd float64, titulo, oque, fazer string) {
		if usd/total >= minimo {
			ds = append(ds, Destaque{titulo, oque, fazer, usd})
		}
	}
	g, e := &r.Geral, r.Geral.Evitavel
	add(.10, g.ContextoGrande, pct(g.ContextoGrande)+" do custo está em conversas longas",
		"São pedidos feitos com mais de 200 mil tokens de contexto. A cada pedido, tudo isso é lido de novo, mesmo o que já não serve à tarefa.",
		"Começar uma conversa nova ao trocar de assunto (/clear) e resumir nas pausas de uma tarefa longa (/compact).")
	if n := 5; len(r.Tarefas) >= 4*n {
		v := 0.0
		for _, t := range r.Tarefas[:n] {
			v += t.Custo
		}
		add(.25, v, fmt.Sprintf("%d de %d tarefas somam %s do custo", n, len(r.Tarefas), pct(v)),
			"O gasto está concentrado em poucas tarefas. Elas aparecem no topo da tabela de tarefas.",
			"Dividir tarefas desse tipo em partes menores, cada uma em sua conversa.")
	}
	add(.01, e[nucleo.Pausa], pct(e[nucleo.Pausa])+" do custo vem de retomadas após pausa",
		"Depois de um tempo sem uso, o cache expira, e a conversa inteira é processada de novo pelo preço cheio.",
		"Resumir a conversa antes de uma pausa longa ou retomar em uma conversa nova.")
	add(.01, r.Internos, pct(r.Internos)+" do custo é de pedidos internos do agente",
		"O agente faz pedidos próprios, como resumos e sugestões do próximo pedido. Eles são cobrados, mas não aparecem no log.",
		"As sugestões automáticas podem ser desligadas nas configurações do agente.")
	add(.01, e[nucleo.Loop], pct(e[nucleo.Loop])+" do custo é repetição sem progresso",
		"O agente repetiu a mesma chamada e recebeu o mesmo resultado três vezes ou mais.",
		"Interromper o agente e dar uma orientação nova quando ele repetir a mesma ação.")
	add(.01, e[nucleo.Repetido], pct(e[nucleo.Repetido])+" do custo é conteúdo repetido",
		"O mesmo resultado entrou mais de uma vez na conversa.", "Pedir ao agente que use o que já foi lido.")
	add(.01, e[nucleo.TrocaModelo], pct(e[nucleo.TrocaModelo])+" do custo vem de troca de modelo",
		"Cada modelo tem o próprio cache. Ao trocar no meio da conversa, tudo é processado de novo.",
		"Escolher o modelo no início da conversa.")
	add(.01, e[nucleo.Gigante], pct(e[nucleo.Gigante])+" do custo vem de resultados muito grandes",
		"Um único resultado com mais de 10 mil tokens fica na conversa e é relido a cada pedido.",
		"Pedir só o trecho necessário de arquivos e logs.")
	sort.SliceStable(ds, func(a, b int) bool { return math.Round(ds[a].Impacto*1e6) > math.Round(ds[b].Impacto*1e6) })
	return ds
}
