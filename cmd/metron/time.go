// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"metron.agnostica.dev/envio"
	"metron.agnostica.dev/extrato"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
	"metron.agnostica.dev/projeto"
)

// Definido na publicação, como enderecoColeta.
var enderecoTime = "https://wfcchqkjfiejquxibgjd.supabase.co/functions/v1/time"

func clienteDoTime(p *local.Pasta) *envio.Cliente {
	e := enderecoTime
	if t := os.Getenv("METRON_TIME"); strings.HasPrefix(t, "http://127.0.0.1:") { // só para testes
		e = t
	}
	if e == "" || contatoDados == "" {
		return nil
	}
	return envio.NovoTime(p.Dir, e)
}

func enviarAoTime(p *local.Pasta, m *nucleo.Medicao, agora time.Time, prazo time.Duration) error {
	c := clienteDoTime(p)
	if c == nil || os.Getenv("METRON_SO_MEDIR") != "" {
		return nil
	}
	ctx, fim := context.WithTimeout(context.Background(), prazo)
	defer fim()
	return c.EnviarAoTime(ctx, m, dadosLocais(p), versao, agora)
}

// dadosLocais junta o que só esta máquina sabe: contagens de modelo fora da regra e o estado do extrato.
func dadosLocais(p *local.Pasta) envio.Local {
	l := envio.Local{Fora: map[string]nucleo.ForaDaRegra{}, Classificar: classificador(p)}
	es, _, _ := p.Eventos()
	for _, e := range es {
		if e.Tipo != local.ForaDaRegra {
			continue
		}
		d := e.Quando.Local().Format(time.DateOnly)
		f := l.Fora[d]
		switch e.Momento {
		case "barrado":
			f.Barrados++
			if projeto.Sensivel(e.Nivel) {
				f.Sensiveis++
			}
		case "avisado":
			f.Avisados++
		}
		l.Fora[d] = f
	}
	var q *extrato.ErroDeSequencia
	_, _, err := abrirExtrato(p).Ler()
	l.ExtratoQuebrado = errors.As(err, &q)
	return l
}

func textoDoTime(p *local.Pasta) string {
	c := clienteDoTime(p)
	if c == nil {
		return ""
	}
	a, err := c.Ler()
	switch {
	case err != nil:
		return "Time: parado. " + err.Error()
	case len(a.Apagar) > 0 && a.Codigo == "":
		return "Time: você saiu; a exclusão ainda não foi confirmada pelo servidor, nova tentativa na próxima vez."
	case a.Codigo == "" && a.Fim != "":
		return "Time: nada é enviado; " + a.Fim + "."
	case a.Codigo == "":
		return "Time: você não participa de nenhum."
	case !c.Ligada(&a):
		return "Time " + a.Time + ": parado. O que é enviado mudou; para continuar, peça o convite e entre de novo."
	case a.UltimoEnvio.IsZero():
		return fmt.Sprintf("Time %s, área %s: ainda sem envio.", a.Time, a.Area)
	}
	return strings.TrimSpace(fmt.Sprintf("Time %s, área %s: último envio em %s. ", a.Time, a.Area, a.UltimoEnvio.Local().Format("02/01/2006")) + textoDaPolitica(a.Politica) + " " + textoDaPoliticaIA(&a))
}

func textoDaPoliticaIA(a *envio.Autorizacao) string {
	switch {
	case a.PoliticaIA == nil:
		return ""
	case a.Ciencia == a.PoliticaIA.Versao:
		return fmt.Sprintf("Política de IA: versão %d, lida.", a.Ciencia)
	}
	return fmt.Sprintf("Política de IA: versão %d ainda não lida. Para ler: ~/.metron/bin/metron time politica", a.PoliticaIA.Versao)
}

// politicaDoTime mostra a política de IA e registra a ciência, se a pessoa confirmar (decisão 43A).
func politicaDoTime(c *envio.Cliente, p *local.Pasta, entrada io.Reader) error {
	a, err := c.Ler()
	if err != nil {
		return err
	}
	if a.Codigo == "" || a.PoliticaIA == nil {
		return errors.New("o seu time ainda não publicou uma política de IA")
	}
	pi := a.PoliticaIA
	fmt.Printf("POLÍTICA DE IA DO TIME %s, VERSÃO %d\n\n%s\n\n", a.Time, pi.Versao, strings.TrimSpace(pi.Texto))
	if a.Ciencia == pi.Versao {
		fmt.Println("Você já registrou que leu esta versão.")
		return nil
	}
	fmt.Print("Você leu e está ciente desta política? Escreva sim para registrar; Enter para não: ")
	s := bufio.NewScanner(entrada)
	if !s.Scan() || !strings.EqualFold(strings.TrimSpace(s.Text()), "sim") {
		fmt.Println("\nNada foi registrado.")
		return nil
	}
	agora := time.Now()
	if _, err := abrirExtrato(p).RegistrarCiencia(extrato.Ciencia{Time: a.Time, Versao: pi.Versao, SHA256: pi.SHA256}, versao, agora); err != nil {
		return err
	}
	if err := c.RegistrarCiencia(pi.Versao); err != nil {
		return err
	}
	fmt.Printf("\nRegistrado no seu extrato: você leu a versão %d. O gestor vê só quantas pessoas registraram, não quem.\n", pi.Versao)
	if m, err := medirParaOTime(p); err == nil {
		ctx, fim := context.WithTimeout(context.Background(), 20*time.Second)
		defer fim()
		if err := c.EnviarAoTime(ctx, m, dadosLocais(p), versao, agora); err != nil {
			fmt.Println("O envio ao time será feito na próxima vez. Motivo:", err)
		}
	}
	return nil
}

var errUsoTime = errors.New("use: time entrar CONVITE, time ver, time politica, time sair ou time situacao")

func comandoTime(args []string, entrada io.Reader) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	op := "situacao"
	if len(args) > 0 {
		op, args = args[0], args[1:]
	}
	c := clienteDoTime(p)
	if c == nil {
		return errors.New("esta versão ainda não tem painel do gestor; nada é enviado")
	}
	switch {
	case op == "situacao" && len(args) == 0:
	case op == "entrar" && len(args) > 0:
		if err := entrarNoTime(c, p, strings.Join(args, ""), entrada); err != nil {
			return err
		}
	case op == "ver" && len(args) == 0:
		a, err := c.Ler()
		if err != nil {
			return err
		}
		if a.Codigo == "" {
			return errors.New("você não participa de nenhum time; nada é enviado")
		}
		m, err := medirParaOTime(p)
		if err != nil {
			return err
		}
		return escreverJSON(envio.MontarParaOTime(&a, m, dadosLocais(p), versao, time.Now()), "")
	case op == "politica" && len(args) == 0:
		return politicaDoTime(c, p, entrada)
	case op == "sair" && len(args) == 0:
		ctx, fim := context.WithTimeout(context.Background(), 20*time.Second)
		defer fim()
		if err := c.Revogar(ctx); err != nil {
			if x, e := c.Ler(); e != nil || x.Codigo != "" {
				return err
			}
			fmt.Println("Você saiu do time e nada mais será enviado. O servidor ainda não confirmou a exclusão; o programa tenta de novo sozinho. Motivo:", err)
			return nil
		}
		fmt.Println("Você saiu do time. Os dados enviados foram apagados.")
		return nil
	default:
		return errUsoTime
	}
	fmt.Println(textoDoTime(p))
	return nil
}

func escreverJSON(v any, margem string) error {
	b, err := json.MarshalIndent(v, margem, "  ")
	if err == nil {
		fmt.Println(margem + string(b))
	}
	return err
}

func medirParaOTime(p *local.Pasta) (*nucleo.Medicao, error) {
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return nil, err
	}
	m, _, err := medirTudo(r, p, "", time.Now())
	return m, err
}

func entrarNoTime(c *envio.Cliente, p *local.Pasta, texto string, entrada io.Reader) error {
	convite, ok := envio.LimparConvite(texto)
	if !ok {
		return errors.New("convite inválido: são 12 letras e números")
	}
	a, err := c.Ler()
	if err != nil {
		return err
	}
	if a.Codigo != "" && c.Ligada(&a) {
		return fmt.Errorf("você já participa do time %s; para trocar, rode antes: time sair", a.Time)
	}
	// O que é enviado mudou desde que a pessoa entrou: ela lê o aviso novo e decide de novo.
	reentrar := a.Codigo != ""
	ctx, fim := context.WithTimeout(context.Background(), 20*time.Second)
	defer fim()
	v, err := c.Consultar(ctx, convite)
	if err != nil {
		return err
	}
	m, err := medirParaOTime(p)
	if err != nil {
		return err
	}
	agora := time.Now()
	cod, err := envio.NovoCodigo()
	if err != nil {
		return err
	}
	x := envio.MontarParaOTime(&envio.Autorizacao{Codigo: cod, Convite: convite, Aviso: c.Aviso, Quando: agora, Casos: v.Casos}, m, dadosLocais(p), versao, agora)
	total := len(x.Dias)
	x.Dias = x.Dias[max(total-2, 0):]
	fmt.Printf(`
ENTRAR NO TIME %s, ÁREA %s

Quem vê: %s, gestor do time. Só totais, e só com pelo menos %d pessoas ativas.
O gestor não vê o seu consumo separado, nem quem entrou, saiu ou deixou de usar. Em grupo pequeno, porém, alguém pode
deduzir o consumo de um colega a partir do total.
O gestor pode definir os modelos permitidos e pedir que o plugin barre os outros. %s
O que sai daqui: totais por dia e por modelo (pedidos, tokens, custo, economia e desperdício), avisos, bloqueios,
quantas mensagens foram barradas ou avisadas por modelo fora da regra, se o extrato foi encontrado alterado, a versão
da política de IA que você disser ter lido, o gasto por código de caso de uso com o nível de dados declarado no
metron.toml, a versão do programa, o sistema operacional (como windows/amd64; o painel só mostra a contagem com o
mínimo de pessoas) e um código sorteado só para este time.
O que nunca sai: código, conversas, comandos, nomes de projeto, caminhos, seu nome e seu e-mail.
Quando: agora, com até 30 dias anteriores, e depois no máximo uma vez por dia.
Onde e por quanto tempo: banco em São Paulo, no serviço Supabase, por até %d meses. O Supabase registra o
endereço de internet e a cidade aproximada de cada conexão nos registros técnicos dele, por poucos dias; eles não são
gravados com os números.
Operador do serviço: %s. Contato: %s.
Para sair e apagar tudo: ~/.metron/bin/metron time sair

Exatamente o que seria enviado agora, só com os 2 últimos dias de %d:
`, v.Time, v.Area, v.Gestor, v.MinPessoas, cmp.Or(textoDaPolitica(v.Politica), "Hoje não há lista."), v.MesesGuarda, controlador, contatoDados, total)
	if err := escreverJSON(x, "  "); err != nil {
		return err
	}
	fmt.Print("\nVocê quer entrar? Escreva sim para entrar; Enter para não: ")
	s := bufio.NewScanner(entrada)
	if !s.Scan() || !strings.EqualFold(strings.TrimSpace(s.Text()), "sim") {
		fmt.Println("\nVocê não entrou. Nada foi enviado.")
		return nil
	}
	fmt.Println()
	if reentrar { // o registro anterior é apagado; o envio de agora repõe até 30 dias
		if err := c.Revogar(ctx); err != nil {
			if x, e := c.Ler(); e != nil || x.Codigo != "" {
				return err
			}
		}
	}
	if err := c.Entrar(cod, convite, v, agora); err != nil {
		return err
	}
	if err := c.EnviarAoTime(ctx, m, dadosLocais(p), versao, agora); err != nil {
		fmt.Println("Você entrou. O primeiro envio não foi feito agora; o programa tenta de novo sozinho. Motivo:", err)
	}
	return nil
}
