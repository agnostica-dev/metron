// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"metron.agnostica.dev/envio"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
)

// Definidos na publicação. Sem os dois, o envio não existe nesta cópia.
var (
	enderecoColeta = "https://wfcchqkjfiejquxibgjd.supabase.co/functions/v1/coleta"
	contatoDados   = "privacidade@agnostica.dev"
)

const controlador = "AUTORIDADE.TECH DESENVOLVIMENTO DE SOFTWARE E TREINAMENTOS LTDA, CNPJ 56.911.490/0001-32"

func clienteDeEnvio(p *local.Pasta) *envio.Cliente {
	e := enderecoColeta
	// Só para testes: um servidor nesta mesma máquina.
	if t := os.Getenv("METRON_COLETA"); strings.HasPrefix(t, "http://127.0.0.1:") {
		e = t
	}
	if e == "" || contatoDados == "" && e == enderecoColeta { // sem contato, não há aviso válido
		return nil
	}
	return envio.Novo(p.Dir, e)
}

var errSemColeta = errors.New("esta versão ainda não tem servidor de coleta; nada é enviado")

func enviarDados(p *local.Pasta, m *nucleo.Medicao, agora time.Time, prazo time.Duration) error {
	c := clienteDeEnvio(p)
	if c == nil || os.Getenv("METRON_SO_MEDIR") != "" {
		return nil
	}
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return err
	}
	ctx, fim := context.WithTimeout(context.Background(), prazo)
	defer fim()
	return c.Enviar(ctx, m, r, versao, agora)
}

func textoDoEnvio(p *local.Pasta) string {
	c := clienteDeEnvio(p)
	if c == nil {
		return "Envio para a melhoria contínua: não disponível nesta versão."
	}
	a, err := c.Ler()
	switch {
	case err != nil:
		return "Envio para a melhoria contínua: parado. " + err.Error()
	case len(a.Apagar) > 0:
		return "Envio para a melhoria contínua: desligado; exclusão dos dados ainda não confirmada pelo servidor, nova tentativa na próxima vez."
	case a.Codigo == "":
		return "Envio para a melhoria contínua: desligado."
	case !c.Ligada(&a):
		return "Envio para a melhoria contínua: parado. O que é enviado mudou; para autorizar de novo, rode ~/.metron/bin/metron dados autorizar."
	case a.UltimoEnvio.IsZero():
		return "Envio para a melhoria contínua: autorizado, ainda sem envio."
	}
	return "Envio para a melhoria contínua: autorizado, último em " + a.UltimoEnvio.Local().Format("02/01/2006") + "."
}

func mostrarAviso(w io.Writer, meses int, exemplo *envio.Envio) error {
	fmt.Fprintf(w, `
AJUDAR A MELHORAR O PRODUTO (opcional)

Sem autorizar, tudo continua funcionando.

O que sai daqui: totais por dia e por modelo (pedidos, tokens, custo, avisos e economia), seu padrão de
consumo, a função que você declarar, as versões do programa, o sistema operacional (como windows/amd64, sem a
versão nem o nome da máquina) e um código sorteado para esta instalação.
O que nunca sai: código, conversas, comandos, nomes de projeto, caminhos, nome e e-mail.
Para quê: melhoria contínua do produto. Criar e testar regras de economia melhores para cada perfil, melhorar a
performance do metron e publicar, a cada trimestre, um índice público de eficiência no uso de IA. O índice só mostra
medianas de grupos com 10 instalações ou mais, em que nenhuma tem mais da metade do uso; nunca uma instalação sozinha.
Os dados não são vendidos.
Quando: agora, com até 30 dias anteriores, e depois no máximo uma vez por dia.
Onde e por quanto tempo: banco em São Paulo, no serviço Supabase, por até %d meses. O Supabase registra o
endereço de internet e a cidade aproximada de cada conexão nos registros técnicos dele, por poucos dias; eles não são
gravados com os números.
Responsável: %s. Contato: %s.
Para parar e apagar tudo: ~/.metron/bin/metron dados revogar

Exatamente o que seria enviado agora, só com os 2 últimos dias:
`, meses, controlador, contatoOuTeste())
	e := *exemplo
	e.Dias = e.Dias[max(len(e.Dias)-2, 0):]
	b, err := json.MarshalIndent(e, "  ", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "  %s\n", b)
	if n := len(exemplo.Dias); n > 2 {
		fmt.Fprintf(w, "  (no envio, %d dias; para ver todos: ~/.metron/bin/metron dados ver)\n", n)
	}
	return nil
}

func contatoOuTeste() string {
	if contatoDados == "" {
		return "(versão de teste)"
	}
	return contatoDados
}

func comandoDados(args []string, entrada io.Reader) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	op, arg := "situacao", ""
	if len(args) > 0 {
		op = args[0]
	}
	if len(args) > 1 {
		arg = args[1]
	}
	if len(args) > 2 || arg != "" && op != "funcao" {
		return errUsoDados
	}
	c := clienteDeEnvio(p)
	if c == nil {
		return errSemColeta
	}
	switch op {
	case "situacao":
	case "ver", "autorizar":
		m, r, a, err := paraEnviar(c, p)
		if err != nil {
			return err
		}
		if op == "ver" {
			b, err := json.MarshalIndent(envio.Montar(a, m, r, versao, time.Now()), "", "  ")
			if err != nil {
				return err
			}
			fmt.Println(string(b))
			return nil
		}
		if err := perguntar(c, m, r, a, entrada); err != nil {
			return err
		}
	case "funcao":
		f := arg
		if f == "nenhuma" {
			f = ""
		} else if f == "" || !envio.FuncaoValida(f) {
			return errUsoDados
		}
		a, err := c.Ler()
		if err != nil {
			return err
		}
		if a.Codigo == "" {
			return errors.New("o envio está desligado; a função só é usada no envio")
		}
		if err := c.MudarFuncao(f); err != nil {
			return err
		}
		fmt.Println("Função alterada. Vale a partir do próximo envio.")
	case "revogar":
		ctx, fim := context.WithTimeout(context.Background(), 20*time.Second)
		defer fim()
		if err := c.Revogar(ctx); err != nil {
			if x, e := c.Ler(); e != nil || x.Codigo != "" {
				return err
			}
			fmt.Println("Envio desligado. O servidor ainda não confirmou a exclusão; o programa tenta de novo sozinho. Motivo:", err)
			return nil
		}
		fmt.Println("Envio desligado. Os dados enviados foram apagados.")
		return nil
	default:
		return errUsoDados
	}
	fmt.Println(textoDoEnvio(p))
	return nil
}

var errUsoDados = func() error {
	var fs []string
	for _, f := range envio.Funcoes {
		fs = append(fs, f.Codigo)
	}
	return fmt.Errorf("use: dados autorizar, dados ver, dados revogar, dados situacao ou dados funcao FUNCAO (%s ou nenhuma)", strings.Join(fs, ", "))
}()

func paraEnviar(c *envio.Cliente, p *local.Pasta) (*nucleo.Medicao, *nucleo.Regras, *envio.Autorizacao, error) {
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return nil, nil, nil, err
	}
	a, err := c.Ler()
	if err != nil {
		return nil, nil, nil, err
	}
	m, _, err := medirTudo(r, p, "", time.Now())
	return m, r, &a, err
}

// perguntar só autoriza com um "sim" escrito. Qualquer outra resposta, ou nenhuma, é não.
func perguntar(c *envio.Cliente, m *nucleo.Medicao, r *nucleo.Regras, a *envio.Autorizacao, entrada io.Reader) error {
	agora := time.Now()
	cod := a.Codigo
	if cod == "" {
		var err error
		if cod, err = envio.NovoCodigo(); err != nil {
			return err
		}
	}
	x := envio.Autorizacao{Codigo: cod, Aviso: envio.VersaoDoAviso, Quando: agora, Funcao: a.Funcao}
	if err := mostrarAviso(os.Stdout, r.Envio.MesesGuarda, envio.Montar(&x, m, r, versao, agora)); err != nil {
		return err
	}
	s := bufio.NewScanner(entrada)
	fmt.Print("\nVocê autoriza? Escreva sim para autorizar; Enter para não: ")
	if !s.Scan() {
		fmt.Println("\nSem resposta: nada foi autorizado.")
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(s.Text()), "sim") {
		fmt.Println("Não autorizado. Nada será enviado.")
		if a.Codigo != "" {
			return nil // já havia autorização; para parar, existe o revogar
		}
		return c.Recusar()
	}
	fmt.Println("\nQual é a sua função? (opcional)")
	for i, f := range envio.Funcoes {
		fmt.Printf("  %d. %s\n", i+1, f.Nome)
	}
	fmt.Print("Número, ou Enter para não dizer: ")
	f := ""
	if s.Scan() {
		if n, err := strconv.Atoi(strings.TrimSpace(s.Text())); err == nil && n >= 1 && n <= len(envio.Funcoes) {
			f = envio.Funcoes[n-1].Codigo
		}
	}
	fmt.Println()
	if _, err := c.Autorizar(cod, f, agora); err != nil {
		return err
	}
	ctx, fim := context.WithTimeout(context.Background(), 20*time.Second)
	defer fim()
	if err := c.Enviar(ctx, m, r, versao, agora); err != nil {
		fmt.Println("Autorizado. O primeiro envio não foi feito agora; o programa tenta de novo sozinho. Motivo:", err)
	}
	return nil
}

// oferecerEnvio pergunta uma única vez, ao instalar, e só a quem está no terminal.
func oferecerEnvio(f *os.File) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	c := clienteDeEnvio(p)
	if c == nil {
		return nil
	}
	if x, err := f.Stat(); err != nil || x.Mode()&os.ModeCharDevice == 0 {
		return nil
	}
	a, err := c.Ler()
	if err != nil || a.Respondeu >= envio.VersaoDoAviso {
		return err
	}
	m, r, _, err := paraEnviar(c, p)
	if err != nil { // sem nenhum uso ainda, não há exemplo para mostrar
		fmt.Println("Para ajudar a melhorar o produto, veja depois: ~/.metron/bin/metron dados autorizar")
		return nil
	}
	if err := perguntar(c, m, r, &a, f); err != nil {
		return err
	}
	fmt.Println(textoDoEnvio(p))
	return nil
}
