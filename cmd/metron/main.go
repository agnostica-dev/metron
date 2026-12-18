// SPDX-License-Identifier: FSL-1.1-ALv2

// Comando metron: mede o custo de tokens a partir dos logs locais.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"metron.agnostica.dev/extrato"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
	"metron.agnostica.dev/relatorio"
)

var versao = "0.17.0"

func main() {
	if err := rodar(os.Args[1:]); err != nil {
		var c codigoDeSaida
		if errors.As(err, &c) {
			os.Exit(int(c))
		}
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func rodar(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "gancho":
			if len(args) > 1 && args[1] == "modelo" {
				ganchoModelo(os.Stdin, os.Stdout)
				return nil
			}
			gancho(os.Stdin, os.Stdout, len(args) > 1 && args[1] == "volta")
			return nil
		case "aviso":
			return comandoAviso(args[1:])
		case "rodar":
			return rodarAutomacao(args[1:])
		case "automacao":
			return comandoAutomacao(args[1:])
		case "conferir":
			return conferir()
		case "time":
			return comandoTime(args[1:], os.Stdin)
		case "caso":
			return comandoCaso(args[1:])
		case "limites":
			return comandoLimites(args[1:])
		case "linha":
			return linha(os.Stdin, os.Stdout)
		case "dados":
			return comandoDados(args[1:], os.Stdin)
		case "selo":
			return comandoSelo(args[1:])
		case "verificar":
			return comandoVerificar(args[1:])
		case "politica":
			return comandoPolitica(args[1:])
		case "extensoes":
			return comandoExtensoes(args[1:])
		case "otel":
			p, err := local.Abrir()
			if err != nil {
				return err
			}
			return comandoOtel(args[1:], p)
		case "instalar":
			if err := instalar(); err != nil {
				return err
			}
			fmt.Println("Instalado. O aviso vale para as próximas conversas do Claude Code.")
			return oferecerEnvio(os.Stdin)
		case "desinstalar":
			if err := desinstalar(); err != nil {
				return err
			}
			fmt.Println("Desinstalado. O histórico de avisos foi mantido.")
			return nil
		}
	}
	fs := flag.NewFlagSet("metron", flag.ContinueOnError)
	dias := fs.Int("dias", 0, "considera hoje e os N-1 dias anteriores")
	projeto := fs.String("projeto", "", "considera só projetos cujo nome contém este texto")
	emJSON := fs.Bool("json", false, "mostra todos os números em JSON, com nomes")
	ver := fs.Bool("versao", false, "mostra a versão")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("argumento desconhecido: %s", fs.Arg(0))
	}
	if *dias < 0 {
		return fmt.Errorf("--dias precisa ser positivo")
	}
	regras, err := nucleo.CarregarRegras()
	if err != nil {
		return err
	}
	if *ver {
		fmt.Printf("%s %s (regras %s, preços de %s)\n", marca, versao, regras.Versao, regras.PrecosEm)
		return nil
	}
	agora := time.Now()
	pasta, err := local.Abrir()
	if err != nil {
		return err
	}
	med, es, err := medirTudo(regras, pasta, *projeto, agora)
	if err != nil {
		return err
	}
	rel := med.Relatorio(*dias)
	if rel.Geral.Pedidos == 0 {
		return fmt.Errorf("os logs existem, mas não há pedidos ao modelo no período ou projeto escolhido")
	}
	if *emJSON {
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		return e.Encode(rel)
	}
	// Com filtro de projeto, o consumo do dia ficaria pela metade: só lê.
	var est *extrato.Estado
	var errEst error
	if *projeto == "" {
		est, errEst = registrar(pasta, med, agora)
	} else {
		est, _, errEst = abrirExtrato(pasta).Ler()
	}
	if errEst == nil {
		if err := selar(pasta, es, agora, 25*time.Second); err != nil {
			med.Avisos = append(med.Avisos, fmt.Sprintf("selo não feito agora; nova tentativa na próxima vez: %v", err))
		}
	}
	if *projeto == "" {
		if err := enviarDados(pasta, med, agora, 20*time.Second); err != nil {
			med.Avisos = append(med.Avisos, fmt.Sprintf("dados autorizados não enviados agora; nova tentativa na próxima vez: %v", err))
		}
	}
	if *projeto == "" {
		if err := enviarAoTime(pasta, med, agora, 20*time.Second); err != nil {
			med.Avisos = append(med.Avisos, fmt.Sprintf("números do time não enviados agora; nova tentativa na próxima vez: %v", err))
		}
	}
	rel.Avisos = med.Avisos // inclui o que falhou depois da medição
	situacao := situacaoTexto(pasta) + " " + textoDoEnvio(pasta) + " " + textoDoTime(pasta)
	selo := textoDoSelo(pasta, est, es)
	final := textoDoExtrato(est, errEst, selo)
	leituras, errLei := pasta.Leituras()
	if errLei != nil {
		med.Avisos = append(med.Avisos, fmt.Sprintf("leituras de limite não lidas por inteiro: %v", errLei))
		rel.Avisos = med.Avisos
	}
	limites, bloqueios, velocidades := nucleo.SituacaoDosLimites(append(leituras, med.Limites()...), agora), med.Bloqueios(), med.Velocidades()
	sitLimites := situacaoDosLimites(pasta)
	autos, soltas := automacoesDe(pasta, med, est, agora)
	fmt.Print(texto(rel, situacao, true), textoDosLimites(limites, bloqueios, velocidades, sitLimites, true, agora), textoDasAutomacoes(autos, soltas, true), final)
	casa, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	destino := filepath.Join(casa, "medicao-tokens.txt")
	if err := os.WriteFile(destino, []byte(texto(rel, situacao, false)+textoDosLimites(limites, bloqueios, velocidades, sitLimites, false, agora)+textoDasAutomacoes(autos, soltas, false)+final), 0o600); err != nil {
		return fmt.Errorf("a medição terminou, mas a cópia não foi gravada: %w", err)
	}
	html, err := relatorio.Gerar(med, relatorio.Extras{Versao: versao, Situacao: situacao, Extrato: est, ErroExtrato: errEst, Selo: selo, Automacoes: autos, Soltas: soltas,
		Limites: limites, Bloqueios: bloqueios, Velocidades: velocidades, SitLimites: sitLimites}, agora, time.Local)
	if err != nil {
		return err
	}
	pagina := filepath.Join(casa, "relatorio-tokens.html")
	if err := os.WriteFile(pagina, html, 0o600); err != nil {
		return fmt.Errorf("a medição terminou, mas o relatório não foi gravado: %w", err)
	}
	fmt.Printf("\nRelatório, com nomes dos projetos: %s\nCópia em texto, sem nomes: %s\n", pagina, destino)
	return nil
}

var causas = [...]string{"Loops (mesma chamada e mesmo resultado, 3ª vez em diante)", "Conteúdo idêntico repetido no contexto",
	"Cache refeito por troca de modelo", "Cache refeito após pausa", "Resultados gigantes de ferramentas"}

func num(v float64, casas int) string {
	s := fmt.Sprintf("%.*f", casas, math.Abs(v))
	i, dec, _ := strings.Cut(s, ".")
	var b strings.Builder
	if v < 0 {
		b.WriteByte('-')
	}
	for k, c := range i {
		if k > 0 && (len(i)-k)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if dec != "" {
		b.WriteString("," + dec)
	}
	return b.String()
}

func texto(r *nucleo.Relatorio, situacao string, nomes bool) string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	g := &r.Geral
	pct := func(v float64) string {
		if g.Custo == 0 {
			return "  0,0%"
		}
		return fmt.Sprintf("%5s%%", num(100*v/g.Custo, 1))
	}
	nome := func(prefixo string, i int, real string) string {
		if nomes {
			return real
		}
		return fmt.Sprintf("%s-%d", prefixo, i+1)
	}
	periodo := "todos os logs disponíveis"
	if r.Dias > 0 {
		periodo = fmt.Sprintf("últimos %d dias", r.Dias)
	}
	p("MEDIÇÃO DE TOKENS - %s", r.Agente)
	p("%s %s, regras %s, preços de %s", marca, versao, r.RegrasV, r.PrecosEm)
	p("Período: %s", periodo)
	p("Pedidos ao modelo: %s | tarefas: %s | conversas: %s", num(float64(g.Pedidos), 0), num(float64(len(r.Tarefas)), 0), num(float64(len(r.Conversas)), 0))
	p("Custo equivalente na API: US$ %s (na assinatura, não é a sua fatura)", num(r.Total(), 2))
	p("  no log: US$ %s | pedidos internos do agente: US$ %s", num(g.Custo, 2), num(r.Internos, 2))
	c := r.Conferencia
	p("Conferência com o registro do agente: %d conversas, %d idênticas, %d com pedidos internos, %d medidas acima", c.Conversas, c.Iguais, c.Conversas-c.Iguais-c.Acima, c.Acima)
	if r.SemRegistro > 0 {
		p("Sem como calcular os pedidos internos: %d conversas", r.SemRegistro)
	}
	p("\nAUDITORIA DA FORNECEDORA (registros dela comparados entre si) [medido]")
	p("  Conversas comparadas: %d | coerentes: %d | divergentes: %d", c.Conversas, c.Conversas-c.Divergentes, c.Divergentes)
	p("  Valor cobrado conferido com a tabela de preços: %d conversas", c.PrecoConferido)
	for _, k := range slices.Sorted(maps.Keys(c.SemPreco)) {
		p("    sem conferir: %d (%s)", c.SemPreco[k], k)
	}
	for i, d := range c.Detalhe {
		if d.Resultado != nucleo.Coerente {
			p("  %s: %s (cobrado US$ %s, no log US$ %s, pela tabela US$ %s)", nome("item", i, d.Conversa), d.Resultado, num(d.Agente, 4), num(d.Medido, 4), num(d.Esperado, 4))
		}
	}
	p("  Aponta divergência. Não prova que o número é verdadeiro: os dois registros vêm da fornecedora.")
	p("\nECONOMIA LÍQUIDA (não calibrada) [estimado]")
	p("  US$ %s (%s%%), %s tokens | avisos: %d, seguidos: %d", num(g.Economia, 2), num(100*parcela(g.Economia, r.Total()+g.Economia), 1),
		num(float64(g.TokEconomia), 0), r.AvisosEmitidos, r.AvisosSeguidos)
	p("  %s", situacao)
	p("\nPARA ONDE VAI O CUSTO (percentuais sobre o custo no log) [medido]")
	for _, x := range []struct {
		n string
		k []int
	}{{"Leitura de cache (contexto relido)", []int{nucleo.Lei}}, {"Escrita de cache", []int{nucleo.W5, nucleo.W1}},
		{"Entrada sem cache", []int{nucleo.Ent}}, {"Saída (resposta e raciocínio)", []int{nucleo.Sai}}} {
		var v float64
		var t int64
		for _, k := range x.k {
			v += g.USD[k]
			t += g.Tokens[k]
		}
		p("  %s  %s: %s tokens, US$ %s", pct(v), x.n, num(float64(t), 0), num(v, 2))
	}
	p("\nCUSTO EVITÁVEL: FIRME [medido]")
	for i, n := range causas {
		if i == nucleo.Pausa {
			p("CUSTO EVITÁVEL: TETO, NÃO PROMESSA [estimado]")
		}
		p("  %s  %s", pct(g.Evitavel[i]), n)
	}
	p("\nCONTEXTO (não somado acima) [medido]")
	p("  %s  do custo em pedidos com mais de 200 mil tokens de contexto", pct(g.ContextoGrande))
	p("  %s  cache refeito por outra causa", pct(g.CacheOutro))
	p("\nSIMULAÇÃO DA COMPACTAÇÃO SEM PERDA (nada foi alterado) [simulado]")
	p("  %s  do custo: %s tokens, US$ %s", pct(g.Compactacao), num(float64(g.TokCompactacao), 0), num(g.Compactacao, 2))
	d := r.Divisao
	p("\nSIMULAÇÃO DA DIVISÃO DE TAREFAS (nada foi alterado) [simulado]")
	p("  Tarefas em que dividir compensava: %d, que custaram US$ %s", d.Grandes, num(d.CustoGrandes, 2))
	p("  Com momento seguro para dividir: %d, em %d divisões", d.Divididas, d.Cortes)
	p("  Sem momento seguro: %d, das quais %d com teste ou commit sem prova do resultado", d.SemMomento, d.SoIncerto)
	p("  Economia líquida simulada: de US$ %s (25%% do conteúdo relido) a US$ %s (nada relido)", num(d.EconomiaComRe, 2), num(d.Economia, 2))
	if x := r.Diagnostico; x != nil {
		p("\nDIAGNÓSTICO DA DIVISÃO (nada foi alterado) [simulado]")
		p("  No log: %d momentos seguros, %d sem prova do resultado, %d fins de tarefa", x.Seguros, x.Incertos, x.FinsTar)
		v := x.Provas
		p("  Resultados escondidos lidos no resumo do teste: %d aprovados, %d reprovados", v[nucleo.Aprovado], v[nucleo.Reprovado])
		p("    sem prova: %d sem resumo visível, %d com filtro, %d com vários testes", v[nucleo.SemResumo], v[nucleo.Filtrado], v[nucleo.VariosTestes])
		p("  Economia em US$: nada relido / 25%% relido (divisões)")
		nomes := []string{"só em momento seguro", "seguro ou sem prova", "no fim de cada tarefa", "a qualquer momento"}
		for _, l := range []struct {
			t  string
			hs []nucleo.Hipotese
		}{{"Com a regra atual", x.Regra[:]}, {"Melhor escolha possível, já sabendo o futuro", x.Teto[:]}} {
			p("  %s:", l.t)
			for i, h := range l.hs {
				p("    %-22s %s / %s (%d)", nomes[i], num(h.Economia, 2), num(h.EconomiaComRe, 2), h.Cortes)
			}
		}
		if x.Aproximou {
			p("  Há conversas muito longas: nelas a melhor escolha é aproximada, para baixo.")
		}
	}
	lista := func(titulo, prefixo string, rs []nucleo.Recorte, max int, sempre bool, f func(nucleo.Recorte) string) {
		p("\n%s", titulo)
		for i, x := range rs {
			if i == max {
				p("  ... e mais %d (use --json para ver todos)", len(rs)-max)
				break
			}
			n := f(x)
			if !sempre {
				n = nome(prefixo, i, n)
			}
			p("  %s  %s: US$ %s", pct(x.Custo), n, num(x.Total(), 2))
		}
	}
	simples := func(x nucleo.Recorte) string { return x.Nome }
	if len(r.Agentes) > 1 {
		lista("POR AGENTE", "", r.Agentes, 10, true, simples)
	}
	lista("POR MODELO", "", r.Modelos, 10, true, simples)
	lista("POR PROJETO", "projeto", r.Projetos, 10, false, simples)
	ult := make([]nucleo.Recorte, 0, 7)
	for i := len(r.PorDia) - 1; i >= 0 && len(ult) < 7; i-- {
		ult = append(ult, r.PorDia[i])
	}
	lista("ÚLTIMOS DIAS COM USO", "", ult, 7, true, simples)
	lista("CONVERSAS MAIS CARAS", "conversa", r.Conversas, 5, false, func(x nucleo.Recorte) string {
		return fmt.Sprintf("%s, %s", x.Inicio.Local().Format("02/01 15:04"), x.Projeto)
	})
	lista("TAREFAS MAIS CARAS", "tarefa", r.Tarefas, 5, false, func(x nucleo.Recorte) string {
		if x.Inicio.IsZero() {
			return x.Nome + ", " + x.Projeto
		}
		return fmt.Sprintf("%s, %s", x.Inicio.Local().Format("02/01 15:04"), x.Projeto)
	})
	p("\nSAÍDAS DE COMANDO MAIS CARAS (chegada e releituras)")
	if len(r.Saidas) == 0 {
		p("  nenhuma")
	}
	for i, s := range r.Saidas {
		if i == 8 {
			break
		}
		p("  %s  %s: %s vezes, %s tokens, US$ %s", pct(s.USD), nome("comando", i, s.Comando), num(float64(s.Vezes), 0), num(float64(s.Tokens), 0), num(s.USD, 2))
	}
	if c := r.Conferencia; c.Conversas > 0 {
		p("\nCONFERÊNCIA DETALHADA (cobrado pelo agente e ausente do log)")
		var tok [5]int64
		var usd [5]float64
		for _, d := range c.Detalhe {
			for k := range tok {
				tok[k] += d.Falta[k]
				usd[k] += d.FaltaUSD[k]
			}
		}
		for k, n := range []string{"entrada", "saída", "escrita 5 min", "escrita 1 h", "leitura de cache"} {
			p("  %s: %s tokens, US$ %s", n, num(float64(tok[k]), 0), num(usd[k], 2))
		}
		p("  Por conversa: diferença em US$ | entrada, saída, escrita 5 min, escrita 1 h, leitura | compactações, tarefas, subagentes")
		for i, d := range c.Detalhe {
			p("  %s: %s de %s | %d, %d, %d, %d, %d | %d, %d, %d", nome("item", i, d.Conversa), num(d.Agente-d.Medido, 2), num(d.Agente, 2),
				d.Falta[0], d.Falta[1], d.Falta[2], d.Falta[3], d.Falta[4], d.Compactou, d.Tarefas, d.Subagentes)
		}
	}
	if len(r.SemPreco) > 0 {
		p("\nAVISO: modelos sem preço na tabela, fora do custo:")
		for _, m := range r.Modelos {
			if n := r.SemPreco[m.Nome]; n > 0 {
				p("  %s: %d pedidos", m.Nome, n)
			}
		}
	}
	if nomes {
		for _, a := range r.Avisos {
			p("\nAVISO: %s", a)
		}
	} else if len(r.Avisos) > 0 {
		p("\nAVISO: %d avisos de leitura, detalhados no terminal", len(r.Avisos))
	}
	return b.String()
}

func parcela(v, t float64) float64 {
	if t <= 0 {
		return 0
	}
	return v / t
}
