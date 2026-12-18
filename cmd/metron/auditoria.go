// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"metron.agnostica.dev/extrato"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
)

func abrirExtrato(p *local.Pasta) *extrato.Extrato { return &extrato.Extrato{Dir: p.Dir} }

// rede permite aos testes usar servidores locais.
var rede = extrato.RedePadrao

// selar carimba e completa selos, se o usuário ligou o selo.
func selar(p *local.Pasta, es []local.Evento, agora time.Time, prazo time.Duration) error {
	if !local.SeloLigado(es) || os.Getenv("METRON_SO_MEDIR") != "" {
		return nil
	}
	ctx, fim := context.WithTimeout(context.Background(), prazo)
	defer fim()
	_, _, err := abrirExtrato(p).Selar(ctx, rede(), agora, false)
	return err
}

func textoDoSelo(p *local.Pasta, e *extrato.Estado, es []local.Evento) string {
	if !local.SeloLigado(es) {
		return "Selo na blockchain: desligado."
	}
	ss := abrirExtrato(p).ConferirSelos(context.Background(), e, nil)
	if len(ss) == 0 {
		return "Selo na blockchain: ligado, sem nenhum selo ainda."
	}
	com, ruins := 0, 0
	for _, s := range ss {
		if s.Ruim {
			ruins++
		} else if s.Altura > 0 {
			com++
		}
	}
	t := fmt.Sprintf("Selo na blockchain: ligado. Selos: %d, com bloco do Bitcoin: %d, último até o registro %d.", len(ss), com, ss[len(ss)-1].N)
	if ruins > 0 {
		t += fmt.Sprintf(" Com problema: %d; rode ~/.metron/bin/metron conferir.", ruins)
	}
	return t
}

func comandoSelo(args []string) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	op := "situacao"
	if len(args) > 0 {
		op = args[0]
	}
	if op == "arquivo" {
		if len(args) != 2 {
			return errors.New("use: selo arquivo NOME_DO_ARQUIVO")
		}
		return selarArquivo(args[1])
	}
	agora := time.Now()
	switch op {
	case "ligar":
		if err := p.Gravar(local.Evento{Tipo: local.SeloLigar, Quando: agora.UTC()}); err != nil {
			return err
		}
		fmt.Println("Selo ligado. Uma vez por dia, só a impressão digital embaralhada do extrato vai para servidores públicos do OpenTimestamps. Conversas e números de consumo não saem daqui.")
	case "desligar":
		if err := p.Gravar(local.Evento{Tipo: local.SeloDesligar, Quando: agora.UTC()}); err != nil {
			return err
		}
	case "situacao":
	default:
		return fmt.Errorf("use: selo ligar, selo desligar, selo situacao ou selo arquivo NOME")
	}
	x := abrirExtrato(p)
	if op == "ligar" {
		ctx, fim := context.WithTimeout(context.Background(), 40*time.Second)
		defer fim()
		if novo, _, err := x.Selar(ctx, rede(), agora, true); err != nil {
			fmt.Println("O primeiro selo não foi feito agora; o programa tenta de novo sozinho. Motivo:", err)
		} else if novo {
			fmt.Println("Primeiro selo pedido. O bloco do Bitcoin costuma levar algumas horas.")
		}
	}
	e, _, err := x.Ler()
	if err != nil {
		return err
	}
	es, _, err := p.Eventos()
	if err != nil {
		return err
	}
	fmt.Println(textoDoSelo(p, e, es))
	return nil
}

// selarArquivo age só no arquivo pedido, mesmo com o selo diário desligado: a pessoa pediu agora.
func selarArquivo(nome string) error {
	if strings.HasSuffix(nome, ".ots") {
		return errors.New("informe o arquivo original, não o .ots")
	}
	ctx, fim := context.WithTimeout(context.Background(), time.Minute)
	defer fim()
	s, novo, err := extrato.SelarArquivo(ctx, rede(), nome)
	if err != nil {
		return err
	}
	if novo {
		fmt.Printf("Selo pedido e guardado em %s.ots. Só uma impressão digital embaralhada saiu daqui.\nO bloco do Bitcoin costuma levar algumas horas. Depois disso, rode o mesmo comando para completar e conferir.\n", nome)
		return nil
	}
	l := "Selo: " + s.Estado
	if s.Altura > 0 {
		l += fmt.Sprintf(", bloco %d", s.Altura)
	}
	if !s.Data.IsZero() {
		l += ", de " + s.Data.Local().Format("02/01/2006 15:04")
	}
	fmt.Println(l + ".")
	if s.Ruim {
		return errConferencia
	}
	return nil
}

var errConferencia = errors.New("a conferência encontrou problema; veja as linhas acima")

// conferir refaz todas as contas do extrato.
func conferir() error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return err
	}
	m, es, err := medirTudo(r, p, "", time.Now())
	if err != nil {
		fmt.Println("Sem logs para medir de novo:", err)
	}
	x := abrirExtrato(p)
	v, err := x.Conferir(m)
	if err != nil {
		return err
	}
	e := v.Estado
	if e.N == 0 {
		fmt.Println("O extrato ainda está vazio. Ele é criado ao gerar o relatório.")
		return nil
	}
	fmt.Printf("Sequência: %d registros, encadeados e assinados, sem alteração.\n", e.N)
	if e.Chaves > 1 {
		fmt.Printf("Atenção: a chave de assinatura foi trocada %d vezes.\n", e.Chaves-1)
	}
	fmt.Printf("Economias: %d contas refeitas.\n", v.Economias)
	fmt.Printf("Consumo: %d dias medidos de novo no log; %d sem o log completo, que já foi apagado.\n", v.DiasLog, v.DiasSemLog)
	ruim := len(v.Divergencia) > 0
	for _, d := range v.Divergencia {
		fmt.Println("DIVERGÊNCIA:", d)
	}
	var rd *extrato.Rede
	if local.SeloLigado(es) {
		rd = rede()
	}
	ctx, fim := context.WithTimeout(context.Background(), time.Minute)
	defer fim()
	for _, s := range x.ConferirSelos(ctx, e, rd) {
		l := fmt.Sprintf("Selo até o registro %d: %s", s.N, s.Estado)
		if s.Altura > 0 {
			l += fmt.Sprintf(", bloco %d", s.Altura)
		}
		if !s.Data.IsZero() {
			l += ", de " + s.Data.Local().Format("02/01/2006 15:04")
		}
		fmt.Println(l + ".")
		ruim = ruim || s.Ruim
	}
	if ruim {
		return errConferencia
	}
	fmt.Println("Nenhuma divergência.")
	return nil
}

// registrar grava o extrato e devolve o que mostrar, mesmo quando a gravação falha.
func registrar(p *local.Pasta, m *nucleo.Medicao, agora time.Time) (*extrato.Estado, error) {
	e, err := abrirExtrato(p).Registrar(m, versao, agora)
	if err != nil {
		err = fmt.Errorf("extrato não atualizado: %w", err)
	}
	return e, err
}

func textoDoExtrato(e *extrato.Estado, erro error, selo string) string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("\nEXTRATO AUDITÁVEL")
	if erro != nil {
		p("  ATENÇÃO: %v", erro)
	}
	if e == nil || e.N == 0 {
		p("  Nenhum registro ainda.")
		return b.String()
	}
	cs := e.Lista()
	var usd float64
	var tk int64
	for i := range cs {
		usd += cs[i].USD
		tk += cs[i].Tokens
	}
	p("  Registros: %d, encadeados e assinados, desde %s", e.N, e.Desde.Local().Format("02/01/2006"))
	p("  Dias de consumo guardados: %d [medido]", len(e.Dias))
	p("  Economias: %d, saldo de US$ %s e %s tokens [estimado]", len(cs), num(usd, 2), num(float64(tk), 0))
	for i, c := range cs {
		if i == 10 {
			p("  ... e mais %d (veja o relatório)", len(cs)-i)
			break
		}
		p("    %s /%s: de %s para %s tokens, %d pedidos depois, gasto US$ %s, saldo US$ %s", c.Quando.Local().Format("02/01/2006 15:04"),
			c.Acao, num(float64(c.Antes), 0), num(float64(c.Depois), 0), c.Pedidos(), num(c.Gasto, 2), num(c.USD, 2))
	}
	p("  %s", selo)
	p("  Para refazer todas as contas: ~/.metron/bin/metron conferir")
	return b.String()
}
