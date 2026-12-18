// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"metron.agnostica.dev/extensoes"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
	"metron.agnostica.dev/otel"
	"metron.agnostica.dev/projeto"
)

// Códigos de saída de verificar, para a integração contínua.
const (
	verificarFalhou  = 1
	verificarInvalid = 2
)

// comandoVerificar confere o repositório contra o metron.toml (decisão 43F). Lê só arquivos de
// configuração do repositório; roda sem rede e sem chave.
func comandoVerificar(args []string) error {
	fs := flag.NewFlagSet("verificar", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	raiz := "."
	if fs.NArg() > 1 {
		return errors.New("use: metron verificar [pasta do repositório]")
	} else if fs.NArg() == 1 {
		raiz = fs.Arg(0)
	}
	pol, err := projeto.Ler(filepath.Join(raiz, projeto.Arquivo))
	if errors.Is(err, os.ErrNotExist) {
		fmt.Printf("Nenhum %s em %s. Crie um com: metron politica criar\n", projeto.Arquivo, raiz)
		return codigoDeSaida(verificarInvalid)
	}
	if err != nil {
		fmt.Println("Arquivo inválido:", err)
		return codigoDeSaida(verificarInvalid)
	}
	fmt.Printf("Política: %s.\n", pol.Texto())
	var falhas []string
	// Modelo padrão definido no repositório.
	var cc struct {
		Modelo string `json:"model"`
	}
	if b, err := os.ReadFile(filepath.Join(raiz, ".claude", "settings.json")); err == nil {
		if err := json.Unmarshal(b, &cc); err != nil {
			falhas = append(falhas, ".claude/settings.json ilegível: "+err.Error())
		} else if cc.Modelo != "" && !pol.Permite(apelido(cc.Modelo)) {
			falhas = append(falhas, fmt.Sprintf(".claude/settings.json usa o modelo %s, fora da política", cc.Modelo))
		}
	}
	var cx struct {
		Modelo string `toml:"model"`
	}
	if b, err := os.ReadFile(filepath.Join(raiz, ".codex", "config.toml")); err == nil {
		if _, err := toml.Decode(string(b), &cx); err != nil {
			falhas = append(falhas, ".codex/config.toml ilegível: "+err.Error())
		} else if cx.Modelo != "" && !pol.Permite(cx.Modelo) {
			falhas = append(falhas, fmt.Sprintf(".codex/config.toml usa o modelo %s, fora da política", cx.Modelo))
		}
	}
	es, err := extensoes.DoProjeto(raiz)
	if err != nil {
		falhas = append(falhas, "configuração de extensões ilegível: "+err.Error())
	}
	for _, e := range es {
		if !pol.Aprova(e.Nome) {
			falhas = append(falhas, fmt.Sprintf("extensão %s (%s, %s, origem %s) não está em extensoes.aprovadas", e.Nome, e.Ferramenta, e.Tipo, e.Origem))
		} else if projeto.Sensivel(pol.Dados) && !pol.TemLista {
			falhas = append(falhas, fmt.Sprintf("projeto com dados %s: aprove a extensão %s em extensoes.aprovadas", pol.Dados, e.Nome))
		}
	}
	if len(falhas) == 0 {
		fmt.Printf("Tudo de acordo: %d extensões conferidas.\n", len(es))
		return nil
	}
	for _, f := range falhas {
		fmt.Println("Fora da política:", f)
	}
	return codigoDeSaida(verificarFalhou)
}

// apelido troca os apelidos do Claude Code pelo nome da família, para comparar com a lista.
func apelido(m string) string {
	switch strings.ToLower(m) {
	case "opus", "sonnet", "haiku":
		return "claude-" + strings.ToLower(m)
	}
	return m
}

func comandoPolitica(args []string) error {
	if len(args) > 0 && args[0] == "criar" {
		if len(args) > 1 {
			return errors.New("use: metron politica criar")
		}
		f, err := os.OpenFile(projeto.Arquivo, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("já existe um %s nesta pasta; nada foi alterado", projeto.Arquivo)
		}
		if err != nil {
			return err
		}
		if _, err := f.WriteString(projeto.Modelo); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		fmt.Printf("Criado %s. Ajuste os modelos e o nível de dados e confira com: metron verificar\n", projeto.Arquivo)
		return nil
	}
	if len(args) > 0 {
		return errors.New("use: metron politica [criar]")
	}
	d, _ := os.Getwd()
	p, err := projeto.Achar(d)
	if err != nil {
		return err
	}
	if p == nil {
		fmt.Println("Nenhuma política de projeto vale nesta pasta. Para criar uma: metron politica criar")
		return nil
	}
	fmt.Printf("Vale %s: %s.\n", p.Caminho, p.Texto())
	return nil
}

func comandoExtensoes(args []string) error {
	fs := flag.NewFlagSet("extensoes", flag.ContinueOnError)
	emJSON := fs.Bool("json", false, "lista em JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	casa, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	es, errLer := extensoes.DaMaquina(casa)
	d, _ := os.Getwd()
	pol, _ := projeto.Achar(d)
	if *emJSON {
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		if err := e.Encode(es); err != nil {
			return err
		}
		return errLer
	}
	if len(es) == 0 {
		fmt.Println("Nenhum servidor MCP nem plugin configurado no Claude Code ou no Codex.")
		return errLer
	}
	fmt.Println("Servidores MCP e plugins configurados. A origem nunca inclui argumentos nem variáveis, que podem ter senhas.")
	atual := "\x00"
	for _, e := range es {
		if e.Projeto != atual {
			atual = e.Projeto
			if atual == "" {
				fmt.Println("\nPara todos os projetos")
			} else {
				fmt.Println("\nProjeto", atual)
			}
		}
		marca := ""
		if pol != nil && pol.TemLista && (e.Projeto == "" || strings.HasPrefix(filepath.Clean(d)+string(filepath.Separator), filepath.Clean(e.Projeto)+string(filepath.Separator))) && !pol.Aprova(e.Nome) {
			marca = "  não aprovada em " + pol.Caminho
		}
		fmt.Printf("  %-22s %-11s %-6s %-8s %s%s\n", e.Nome, e.Ferramenta, e.Tipo, e.Escopo, e.Origem, marca)
	}
	return errLer
}

func comandoOtel(args []string, p *local.Pasta) error {
	sub := ""
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "":
		c, err := otel.Ler(p.Dir)
		if err != nil {
			return err
		}
		if c == nil {
			fmt.Println("Exportação OpenTelemetry desligada. Para ligar: metron otel ligar --endereco https://seu-coletor")
			return nil
		}
		nomes := make([]string, 0, len(c.Cabecalhos))
		for k := range c.Cabecalhos {
			nomes = append(nomes, k)
		}
		ate := "nada ainda"
		if !c.Ate.IsZero() {
			ate = c.Ate.Local().Format("02/01/2006 15:04")
		}
		fmt.Printf("Ligada para %s. Cabeçalhos: %s. Enviado até: %s.\nSai: tokens por pedido e custo, por ferramenta e modelo. Nunca conversa, projeto, pasta ou nome.\n", c.Endereco, strings.Join(nomes, ", "), ate)
		return nil
	case "ligar":
		fs := flag.NewFlagSet("otel ligar", flag.ContinueOnError)
		end := fs.String("endereco", "", "endereço OTLP/HTTP do coletor")
		var cab multiplos
		fs.Var(&cab, "cabecalho", "Nome=valor; pode repetir")
		if err := fs.Parse(args); err != nil {
			return err
		}
		e, err := otel.ConferirEndereco(*end)
		if err != nil {
			return err
		}
		c := &otel.Config{Endereco: e, Cabecalhos: map[string]string{}}
		for _, x := range cab {
			k, v, err := otel.ConferirCabecalho(x)
			if err != nil {
				return err
			}
			c.Cabecalhos[k] = v
		}
		if err := otel.Gravar(p.Dir, c); err != nil {
			return err
		}
		fmt.Printf("Ligada para %s. O envio acontece uma vez por hora, ao abrir uma conversa. Para enviar agora: metron otel enviar\n", e)
		return nil
	case "desligar":
		if err := otel.Desligar(p.Dir); err != nil {
			return err
		}
		fmt.Println("Exportação OpenTelemetry desligada.")
		return nil
	case "enviar":
		r, err := nucleo.CarregarRegras()
		if err != nil {
			return err
		}
		agora := time.Now()
		m, _, err := medirTudo(r, p, "", agora)
		if err != nil {
			return err
		}
		n, err := exportarOtel(p, m, agora, 30*time.Second)
		if err != nil {
			return err
		}
		fmt.Printf("%d pedidos enviados.\n", n)
		return nil
	}
	return errors.New("use: metron otel [ligar --endereco URL [--cabecalho Nome=valor] | desligar | enviar]")
}

func exportarOtel(p *local.Pasta, m *nucleo.Medicao, agora time.Time, prazo time.Duration) (int, error) {
	if os.Getenv("METRON_SO_MEDIR") != "" {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), prazo)
	defer cancel()
	return otel.Enviar(ctx, p.Dir, m, agora, versao)
}

type multiplos []string

func (m *multiplos) String() string     { return strings.Join(*m, ",") }
func (m *multiplos) Set(v string) error { *m = append(*m, v); return nil }
