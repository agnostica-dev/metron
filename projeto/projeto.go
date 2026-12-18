// SPDX-License-Identifier: FSL-1.1-ALv2

// Package projeto lê a política de IA de um repositório: o arquivo metron.toml (decisões 43F e 43G).
// O arquivo fica no próprio repositório, para que a regra seja revisada como código.
package projeto

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const Arquivo = "metron.toml"

// Níveis de dado, do menos ao mais sensível.
var Niveis = []string{"publicos", "internos", "pessoais", "sensiveis"}

// Politica é a regra que vale para uma pasta e as que estão abaixo dela.
type Politica struct {
	Caminho   string   // arquivo de onde veio
	Modelos   []string // vazio: qualquer modelo
	Dados     string   // um dos Niveis; vazio se não informado
	Barrar    bool     // false: só avisa
	Extensoes []string // servidores MCP e plugins aprovados
	TemLista  bool     // a lista de extensões foi declarada, mesmo vazia
	CasoDeUso string   // código do caso de uso cadastrado pelo gestor do time (decisão 43C); vazio se não informado
}

type bruto struct {
	Modelos   *[]string `toml:"modelos"`
	Dados     string    `toml:"dados"`
	Acao      string    `toml:"acao"`
	CasoDeUso string    `toml:"caso_de_uso"`
	Extensoes *struct {
		Aprovadas []string `toml:"aprovadas"`
	} `toml:"extensoes"`
}

var (
	nomeDeModelo   = regexp.MustCompile(`^[a-z0-9.-]{1,60}$`)
	nomeDeExtensao = regexp.MustCompile(`^[A-Za-z0-9@._/:-]{1,120}$`)
	// CodigoDeCaso é o formato do código de um caso de uso: minúsculas, números e hífen.
	CodigoDeCaso = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)
)

// Sensivel diz se o nível exige lista de modelos e barra por padrão.
func Sensivel(nivel string) bool { return nivel == "pessoais" || nivel == "sensiveis" }

// Ler interpreta um arquivo. Qualquer erro aponta a linha ou o campo; em dúvida, nada é aplicado.
func Ler(caminho string) (*Politica, error) {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return nil, err
	}
	if len(b) > 64<<10 {
		return nil, fmt.Errorf("%s: maior que 64 KB", caminho)
	}
	var x bruto
	md, err := toml.NewDecoder(bytes.NewReader(b)).Decode(&x)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", caminho, err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return nil, fmt.Errorf("%s: campo desconhecido %q (permitidos: modelos, dados, acao, caso_de_uso, extensoes.aprovadas)", caminho, u[0].String())
	}
	p := &Politica{Caminho: caminho, Dados: x.Dados, CasoDeUso: x.CasoDeUso}
	if p.CasoDeUso != "" && !CodigoDeCaso.MatchString(p.CasoDeUso) {
		return nil, fmt.Errorf("%s: caso_de_uso = %q; use o código do painel: letras minúsculas, números e hífen, de 2 a 40", caminho, p.CasoDeUso)
	}
	if x.Modelos != nil {
		for _, m := range *x.Modelos {
			m = strings.ToLower(strings.TrimSpace(m))
			if !nomeDeModelo.MatchString(m) {
				return nil, fmt.Errorf("%s: nome de modelo inválido %q", caminho, m)
			}
			p.Modelos = append(p.Modelos, m)
		}
	}
	if p.Dados != "" && !slices.Contains(Niveis, p.Dados) {
		return nil, fmt.Errorf("%s: dados = %q; use %s", caminho, p.Dados, strings.Join(Niveis, ", "))
	}
	switch x.Acao {
	case "":
		p.Barrar = Sensivel(p.Dados)
	case "avisar":
	case "barrar":
		p.Barrar = true
	default:
		return nil, fmt.Errorf("%s: acao = %q; use avisar ou barrar", caminho, x.Acao)
	}
	if Sensivel(p.Dados) && len(p.Modelos) == 0 {
		return nil, fmt.Errorf("%s: projeto com dados %s precisa listar os modelos aprovados em modelos", caminho, p.Dados)
	}
	if x.Extensoes != nil {
		p.TemLista = true
		for _, e := range x.Extensoes.Aprovadas {
			if !nomeDeExtensao.MatchString(e) {
				return nil, fmt.Errorf("%s: nome de extensão inválido %q", caminho, e)
			}
			p.Extensoes = append(p.Extensoes, e)
		}
	}
	return p, nil
}

// Achar procura metron.toml na pasta e nas de cima, até a pasta pessoal ou a raiz.
// Sem arquivo, devolve nil e nenhum erro.
func Achar(pasta string) (*Politica, error) {
	if pasta == "" {
		return nil, nil
	}
	d, err := filepath.Abs(pasta)
	if err != nil {
		return nil, err
	}
	casa, _ := os.UserHomeDir()
	for {
		c := filepath.Join(d, Arquivo)
		if _, err := os.Stat(c); err == nil {
			return Ler(c)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		cima := filepath.Dir(d)
		if d == casa || cima == d {
			return nil, nil
		}
		d = cima
	}
}

// Permite compara nomes inteiros, como a lista do time: "claude-opus-5" não libera "claude-opus-5-5".
func (p *Politica) Permite(modelo string) bool {
	if p == nil || len(p.Modelos) == 0 {
		return true
	}
	modelo = strings.ToLower(modelo)
	for _, m := range p.Modelos {
		if i := strings.LastIndex(modelo, m); i >= 0 && (i == 0 || modelo[i-1] == '.' || modelo[i-1] == '/') && fimDoNome.MatchString(modelo[i+len(m):]) {
			return true
		}
	}
	return false
}

var fimDoNome = regexp.MustCompile(`^(-\d{8})?(-v\d+(:\d+)?)?(@[\w.-]+)?(\[1m\])?$`)

// Aprova diz se a extensão está na lista. Sem lista declarada, tudo passa.
func (p *Politica) Aprova(nome string) bool {
	return p == nil || !p.TemLista || slices.Contains(p.Extensoes, nome)
}

// Texto descreve a regra em uma linha, para avisos e relatórios.
func (p *Politica) Texto() string {
	var ps []string
	if p.Dados != "" {
		ps = append(ps, "dados "+p.Dados)
	}
	if len(p.Modelos) > 0 {
		ps = append(ps, "modelos permitidos: "+strings.Join(p.Modelos, ", "))
	}
	if p.Barrar {
		ps = append(ps, "o plugin barra outros modelos")
	} else if len(p.Modelos) > 0 {
		ps = append(ps, "o plugin avisa se outro modelo for usado")
	}
	if p.TemLista {
		ps = append(ps, fmt.Sprintf("%d extensões aprovadas", len(p.Extensoes)))
	}
	if p.CasoDeUso != "" {
		ps = append(ps, "caso de uso "+p.CasoDeUso)
	}
	if len(ps) == 0 {
		return "sem regras"
	}
	return strings.Join(ps, "; ")
}

// Modelo é o arquivo que `metron politica criar` escreve, comentado.
const Modelo = `# Política de IA deste repositório, lida pelo metron.agnostica.dev.
# Revise mudanças neste arquivo como qualquer código.

# Modelos permitidos neste projeto. Vazio ou ausente: qualquer modelo.
modelos = ["claude-sonnet-5-5"]

# Que dados este projeto tem: publicos, internos, pessoais ou sensiveis.
# Com pessoais ou sensiveis, a lista de modelos é obrigatória e o plugin barra os demais.
dados = "internos"

# avisar: mostra um aviso a quem usar outro modelo. barrar: impede a mensagem.
# Ausente: barrar com dados pessoais ou sensiveis; avisar nos demais.
# acao = "avisar"

# Código do caso de uso cadastrado pelo gestor no painel. Liga o gasto deste
# repositório ao caso de uso, sem enviar o nome do projeto.
# caso_de_uso = "atendimento-clientes"

# Servidores MCP e plugins aprovados para o projeto. Com esta seção, os demais
# aparecem como não aprovados em "metron extensoes" e falham em "metron verificar".
[extensoes]
aprovadas = []
`
