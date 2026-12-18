// SPDX-License-Identifier: FSL-1.1-ALv2

package envio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"metron.agnostica.dev/nucleo"
)

// VersaoDoAvisoDoTime tem o mesmo papel de VersaoDoAviso, para o que vai ao gestor.
// 2: passou a enviar as contagens de modelo fora da regra, o extrato adulterado e a ciência da política (0.14.0)
// o gasto por código de caso de uso (0.15.0) e o sistema operacional (0.16.0). Nada disso foi publicado antes, então a
// versão do aviso é a mesma.
const VersaoDoAvisoDoTime = 2

// NovoTime usa outro arquivo e outro código: nada liga o time à melhoria contínua.
func NovoTime(dir, endereco string) *Cliente {
	c := Novo(dir, endereco)
	c.Nome, c.Aviso = "time.json", VersaoDoAvisoDoTime
	return c
}

// EnvioAoTime é exatamente o que sai da máquina.
type EnvioAoTime struct {
	Formato int                `json:"formato"`
	Codigo  string             `json:"codigo"`
	Convite string             `json:"convite"`
	Aviso   int                `json:"aviso"`
	Quando  string             `json:"autorizado_em"`
	Modulo  string             `json:"modulo"`
	Sistema string             `json:"sistema"`
	Dias    []nucleo.DiaDoTime `json:"dias"`
	// ExtratoQuebrado: o programa encontrou a sequência do extrato alterada.
	ExtratoQuebrado bool `json:"extrato_quebrado"`
	// Ciencia é a versão da política de IA que a pessoa disse ter lido; nulo se nenhuma.
	Ciencia *int `json:"ciencia"`
}

// Local reúne o que só a máquina sabe e entra no envio.
type Local struct {
	Fora            map[string]nucleo.ForaDaRegra // por dia, no fuso da máquina
	ExtratoQuebrado bool
	// Classificar liga a pasta ao caso de uso e ao nível de dados (decisão 43C). A pasta nunca sai.
	Classificar nucleo.Classificador
}

// Caso é um caso de uso cadastrado pelo gestor: só o código e o nome.
type Caso struct {
	Codigo string `json:"codigo"`
	Nome   string `json:"nome"`
}

var codigoDeCaso = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)

// conferirCasos descarta o que não for código válido e limpa o nome, que vem de outra pessoa.
func conferirCasos(xs []Caso) []Caso {
	var out []Caso
	for _, c := range xs {
		if codigoDeCaso.MatchString(c.Codigo) && len(out) < 200 {
			n := visivel(c.Nome)
			if len(n) > 120 {
				n = n[:120]
			}
			out = append(out, Caso{c.Codigo, strings.ToValidUTF8(n, "")})
		}
	}
	return out
}

func lerCasos(b []byte) []Caso {
	var x struct {
		Casos []Caso `json:"casos"`
	}
	if json.Unmarshal(b, &x) != nil {
		return nil
	}
	return conferirCasos(x.Casos)
}

// TemCaso diz se o código está entre os casos de uso do time.
func (a *Autorizacao) TemCaso(codigo string) bool {
	for _, c := range a.Casos {
		if c.Codigo == codigo {
			return true
		}
	}
	return false
}

// MontarParaOTime prepara o que será enviado. Serve também para mostrar o exemplo exato.
func MontarParaOTime(a *Autorizacao, m *nucleo.Medicao, l Local, modulo string, agora time.Time) *EnvioAoTime {
	cl := func(pasta string) (string, string) {
		if l.Classificar == nil {
			return "", ""
		}
		caso, dados := l.Classificar(pasta)
		if !a.TemCaso(caso) { // código que o time não tem conta como sem caso de uso
			caso = ""
		}
		return caso, dados
	}
	e := &EnvioAoTime{Formato: 4, Codigo: a.Codigo, Convite: a.Convite, Aviso: a.Aviso, Quando: a.Quando.UTC().Format(time.DateOnly),
		Modulo: modulo, Sistema: Sistema, Dias: m.ParaOTime(janela(a, agora), cl), ExtratoQuebrado: l.ExtratoQuebrado}
	for i := range e.Dias {
		e.Dias[i].Fora = l.Fora[e.Dias[i].Dia]
	}
	if a.Ciencia > 0 {
		v := a.Ciencia
		e.Ciencia = &v
	}
	return e
}

// EnviarAoTime manda uma vez por dia, se a pessoa entrou em um time.
func (c *Cliente) EnviarAoTime(ctx context.Context, m *nucleo.Medicao, l Local, modulo string, agora time.Time) error {
	return c.mandar(ctx, agora, func(a *Autorizacao) any { return MontarParaOTime(a, m, l, modulo, agora) })
}

// PoliticaIA é a política de uso de IA publicada pelo gestor (decisão 43A).
type PoliticaIA struct {
	Versao int    `json:"versao"`
	Texto  string `json:"texto"`
	SHA256 string `json:"sha256"`
}

// lerPoliticaIA só aceita texto íntegro e de tamanho razoável: em dúvida, fica a anterior.
func lerPoliticaIA(b []byte, antes *PoliticaIA) *PoliticaIA {
	var x struct {
		P *PoliticaIA `json:"politica_ia"`
	}
	if json.Unmarshal(b, &x) != nil {
		return antes
	}
	p := x.P
	if p == nil {
		return nil // o gestor apagou o time ou ainda não publicou
	}
	h := sha256.Sum256([]byte(p.Texto))
	if p.Versao < 1 || p.Versao > 100000 || len(p.Texto) == 0 || len(p.Texto) > 40000 || hex.EncodeToString(h[:]) != p.SHA256 || !utf8.ValidString(p.Texto) {
		return antes
	}
	return p
}

// RegistrarCiencia guarda a versão lida e faz o próximo envio sair já, para o gestor ver.
func (c *Cliente) RegistrarCiencia(versao int) error {
	_, err := c.alterar(func(a *Autorizacao) {
		if a.PoliticaIA != nil && a.PoliticaIA.Versao == versao {
			a.Ciencia, a.UltimoEnvio = versao, time.Time{}
		}
	})
	return err
}

// Convite diz quem vai receber os números.
type Convite struct {
	Time        string   `json:"time"`
	Area        string   `json:"area"`
	Gestor      string   `json:"gestor"`
	MinPessoas  int      `json:"min_pessoas"`
	MesesGuarda int      `json:"meses_guarda"`
	Politica    Politica `json:"politica"`
	Casos       []Caso   `json:"casos"`
}

// Politica diz que modelos a empresa contratou. Modelos nil: sem lista.
type Politica struct {
	Modelos []string `json:"modelos"`
	Barrar  bool     `json:"barrar"`
}

func (p Politica) IsZero() bool { return p.Modelos == nil && !p.Barrar }

var nomeDeModelo = regexp.MustCompile(`^[a-z0-9.-]{1,60}$`)

func lerPolitica(b []byte) Politica {
	var x struct {
		Politica Politica `json:"politica"`
	}
	if json.Unmarshal(b, &x) != nil {
		return Politica{}
	}
	return x.Politica.conferida()
}

// conferida descarta a lista inteira se algum nome for estranho: em dúvida, não barra.
func (p Politica) conferida() Politica {
	for _, m := range p.Modelos {
		if !nomeDeModelo.MatchString(m) {
			return Politica{}
		}
	}
	return p
}

// fimDoNome é o que pode vir depois do nome: data, versão do provedor ou tamanho de contexto.
var fimDoNome = regexp.MustCompile(`^(-\d{8})?(-v\d+(:\d+)?)?(@[\w.-]+)?(\[1m\])?$`)

// Permite compara nomes inteiros: "claude-opus-5" não libera "claude-opus-5-5".
func (p Politica) Permite(modelo string) bool {
	for _, m := range p.Modelos {
		// Provedores de nuvem põem região e fornecedora antes do nome.
		if i := strings.LastIndex(modelo, m); i >= 0 && (i == 0 || modelo[i-1] == '.' || modelo[i-1] == '/') && fimDoNome.MatchString(modelo[i+len(m):]) {
			return true
		}
	}
	return false
}

var conviteValido = regexp.MustCompile(`^[A-HJ-NP-Z2-9]{12}$`)

// LimparConvite aceita espaços, hifens e minúsculas.
func LimparConvite(s string) (string, bool) {
	s = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(s))
	return s, conviteValido.MatchString(s)
}

// Consultar pergunta ao servidor de que time é o convite. Não envia nada da pessoa.
func (c *Cliente) Consultar(ctx context.Context, convite string) (v Convite, err error) {
	_, b, err := c.pedir(ctx, http.MethodPost, map[string]string{"convite": convite})
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	// O nome vem de outra pessoa: sem caracteres de controle, não mexe no terminal.
	v.Politica = v.Politica.conferida()
	v.Casos = conferirCasos(v.Casos)
	v.Time, v.Area, v.Gestor = visivel(v.Time), visivel(v.Area), visivel(v.Gestor)
	return v, err
}

func visivel(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r >= 0x7f && r < 0xa0 || r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return -1
		}
		return r
	}, s)
}

// Entrar guarda a autorização da pessoa para este time.
func (c *Cliente) Entrar(codigo, convite string, v Convite, agora time.Time) error {
	_, err := c.alterar(func(a *Autorizacao) {
		*a = Autorizacao{Codigo: codigo, Aviso: c.Aviso, Quando: agora.UTC(), Convite: convite, Time: v.Time, Area: v.Area, Politica: v.Politica, Casos: v.Casos, Apagar: a.Apagar}
	})
	return err
}
