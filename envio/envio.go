// SPDX-License-Identifier: FSL-1.1-ALv2

// Package envio manda para a melhoria contínua só os números que o usuário autorizou
// (decisões 5C, 8A, 9C e 27A). Vem desligado.
package envio

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"runtime"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"metron.agnostica.dev/nucleo"
)

// VersaoDoAviso muda quando muda o que é enviado, para quê ou por quanto tempo.
// Com versão nova, o envio para até a pessoa autorizar de novo.
const VersaoDoAviso = 2 // 2: inclui a publicação do índice trimestral de eficiência (decisões 43L e 46.1A)

// Funcoes que a pessoa pode declarar, se quiser.
var Funcoes = []struct{ Codigo, Nome string }{
	{"desenvolvimento", "desenvolvimento"}, {"qa", "QA"}, {"arquitetura", "arquitetura ou liderança técnica"}, {"devops", "DevOps"},
	{"dados", "dados e IA"}, {"produto", "produto"}, {"estudante", "estudante"}, {"nao-tecnico", "não técnico"}, {"outra", "outra"},
}

// FuncaoValida aceita também vazio, que é "prefiro não dizer".
func FuncaoValida(f string) bool {
	return f == "" || slices.ContainsFunc(Funcoes, func(x struct{ Codigo, Nome string }) bool { return x.Codigo == f })
}

// Autorizacao é o que fica guardado na máquina.
type Autorizacao struct {
	Codigo      string    `json:"codigo,omitempty"` // vazio: não autorizado
	Aviso       int       `json:"aviso,omitempty"`
	Quando      time.Time `json:"autorizado_em,omitzero"`
	Funcao      string    `json:"funcao,omitempty"`
	UltimoEnvio time.Time `json:"ultimo_envio,omitzero"`
	// Apagar guarda códigos revogados até o servidor confirmar a exclusão.
	Apagar []string `json:"apagar,omitempty"`
	// Respondeu evita repetir a pergunta da instalação.
	Respondeu int `json:"respondeu,omitempty"`
	// Do time em que a pessoa entrou, se for o caso.
	Convite string `json:"convite,omitempty"`
	Time    string `json:"time,omitempty"`
	Area    string `json:"area,omitempty"`
	// Politica é a lista de modelos do time, como o gestor definiu (decisão 37).
	Politica Politica `json:"politica,omitzero"`
	// Fim diz por que o envio ao time parou sem a pessoa pedir.
	Fim string `json:"fim,omitempty"`
	// PoliticaIA é a política publicada pelo gestor; Ciencia, a versão que a pessoa disse ter lido.
	PoliticaIA *PoliticaIA `json:"politica_ia,omitempty"`
	Ciencia    int         `json:"ciencia,omitempty"`
	// Casos são os casos de uso do time (decisão 43C), para ligar o gasto a eles sem mandar o projeto.
	Casos []Caso `json:"casos,omitempty"`
}

// Ligada diz se a autorização vale para o que esta versão envia.
func (c *Cliente) Ligada(a *Autorizacao) bool { return a.Codigo != "" && a.Aviso == c.Aviso }

// Envio é exatamente o que sai da máquina.
type Envio struct {
	Formato  int                   `json:"formato"`
	Codigo   string                `json:"codigo"`
	Aviso    int                   `json:"aviso"`
	Quando   string                `json:"autorizado_em"`
	Funcao   string                `json:"funcao"`
	Padrao   string                `json:"padrao"`
	Parcelas [4]float64            `json:"parcelas"`
	Modulo   string                `json:"modulo"`
	Regras   string                `json:"regras"`
	Sistema  string                `json:"sistema"` // sistema operacional e arquitetura, como windows/amd64 (decisão 49B)
	Dias     []nucleo.ConsumoDoDia `json:"dias"`
}

// Sistema é o sistema operacional e a arquitetura desta cópia do programa. Nunca a versão do sistema nem o nome da máquina.
var Sistema = runtime.GOOS + "/" + runtime.GOARCH

// Cliente fala com o servidor de coleta.
type Cliente struct {
	Dir      string
	Endereco string
	HTTP     *http.Client
	// Nome do arquivo da autorização e versão do aviso: cada finalidade tem os seus.
	Nome  string
	Aviso int
}

// Novo recusa redirecionamento: os dados só vão para o endereço conhecido.
func Novo(dir, endereco string) *Cliente {
	return &Cliente{Dir: dir, Endereco: endereco, Nome: "dados.json", Aviso: VersaoDoAviso, HTTP: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("redirecionamento recusado")
	}}}
}

func (c *Cliente) arq() string { return filepath.Join(c.Dir, c.Nome) }

// Ler devolve a autorização guardada. Arquivo ilegível é erro, nunca autorização.
func (c *Cliente) Ler() (a Autorizacao, err error) {
	b, err := os.ReadFile(c.arq())
	if errors.Is(err, fs.ErrNotExist) {
		return a, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &a)
	}
	if err != nil {
		return Autorizacao{}, fmt.Errorf("autorização de envio ilegível em %s: %w", c.arq(), err)
	}
	return a, nil
}

// alterar lê, muda e troca o arquivo de uma vez, um processo por vez.
func (c *Cliente) alterar(f func(*Autorizacao)) (a Autorizacao, err error) {
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return a, err
	}
	trava := c.arq() + ".trava"
	for i := 0; ; i++ {
		if err = os.Mkdir(trava, 0o700); err == nil {
			break
		}
		if x, e := os.Stat(trava); e == nil && time.Since(x.ModTime()) > 10*time.Second {
			os.Remove(trava) // sobra de um processo interrompido
			continue
		}
		if i == 100 {
			return a, fmt.Errorf("autorização de envio em uso: %w", err)
		}
		time.Sleep(30 * time.Millisecond)
	}
	defer os.Remove(trava)
	if a, err = c.Ler(); err != nil {
		return a, err
	}
	f(&a)
	b, err := json.Marshal(a)
	if err != nil {
		return a, err
	}
	t, err := os.CreateTemp(c.Dir, "dados-*")
	if err != nil {
		return a, err
	}
	_, err = t.Write(b)
	if err = errors.Join(err, t.Close()); err == nil {
		err = os.Rename(t.Name(), c.arq())
	}
	if err != nil {
		os.Remove(t.Name())
	}
	return a, err
}

// NovoCodigo sorteia o código da instalação. Só quem o tem pode apagar os dados.
func NovoCodigo() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Autorizar liga o envio. Quem já autorizou mantém o código.
func (c *Cliente) Autorizar(codigo, funcao string, agora time.Time) (Autorizacao, error) {
	return c.alterar(func(a *Autorizacao) {
		if a.Codigo == "" {
			a.Codigo = codigo
		}
		a.Aviso, a.Quando, a.Funcao, a.Respondeu, a.UltimoEnvio = c.Aviso, agora.UTC(), funcao, c.Aviso, time.Time{}
	})
}

// MudarFuncao troca ou apaga a função declarada; vale no próximo envio.
func (c *Cliente) MudarFuncao(f string) error {
	_, err := c.alterar(func(a *Autorizacao) { a.Funcao, a.UltimoEnvio = f, time.Time{} })
	return err
}

// Recusar guarda que a pessoa respondeu não.
func (c *Cliente) Recusar() error {
	_, err := c.alterar(func(a *Autorizacao) { a.Respondeu = c.Aviso })
	return err
}

// Revogar para o envio na hora, mesmo sem internet, e pede a exclusão.
func (c *Cliente) Revogar(ctx context.Context) error {
	if _, err := c.alterar(func(a *Autorizacao) {
		if a.Codigo != "" {
			a.Apagar = append(a.Apagar, a.Codigo)
		}
		*a = Autorizacao{Apagar: a.Apagar, Respondeu: c.Aviso}
	}); err != nil {
		return err
	}
	return c.Excluir(ctx)
}

// Excluir pede ao servidor que apague os códigos revogados.
func (c *Cliente) Excluir(ctx context.Context) error {
	a, err := c.Ler()
	if err != nil {
		return err
	}
	for _, cod := range a.Apagar {
		if _, _, err := c.pedir(ctx, http.MethodDelete, map[string]string{"codigo": cod}); err != nil {
			return err
		}
		if _, err := c.alterar(func(a *Autorizacao) {
			a.Apagar = slices.DeleteFunc(a.Apagar, func(x string) bool { return x == cod })
		}); err != nil {
			return err
		}
	}
	return nil
}

// janela é quantos dias enviar: 30 na primeira vez; depois, o que falta e mais uma semana,
// porque a economia de um aviso cresce depois do dia dele.
func janela(a *Autorizacao, agora time.Time) int {
	if a.UltimoEnvio.IsZero() {
		return 30
	}
	return min(max(int(agora.Sub(a.UltimoEnvio).Hours()/24), 0)+7, 30)
}

// Montar prepara o que será enviado. Serve também para mostrar o exemplo exato.
func Montar(a *Autorizacao, m *nucleo.Medicao, r *nucleo.Regras, modulo string, agora time.Time) *Envio {
	e := &Envio{Formato: 2, Codigo: a.Codigo, Aviso: a.Aviso, Quando: a.Quando.UTC().Format("2006-01-02"), Funcao: a.Funcao,
		Modulo: modulo, Regras: r.Versao, Sistema: Sistema, Dias: m.ConsumoPorDia(janela(a, agora))}
	e.Padrao, e.Parcelas = m.Padrao()
	return e
}

// Enviar manda uma vez por dia, se autorizado, e termina exclusões pendentes.
func (c *Cliente) Enviar(ctx context.Context, m *nucleo.Medicao, r *nucleo.Regras, modulo string, agora time.Time) error {
	return c.mandar(ctx, agora, func(a *Autorizacao) any { return Montar(a, m, r, modulo, agora) })
}

func (c *Cliente) mandar(ctx context.Context, agora time.Time, corpo func(*Autorizacao) any) error {
	a, err := c.Ler()
	if err != nil {
		return err
	}
	if len(a.Apagar) > 0 {
		if err := c.Excluir(ctx); err != nil {
			return err
		}
	}
	if !c.Ligada(&a) || a.UltimoEnvio.Local().Format(time.DateOnly) == agora.Local().Format(time.DateOnly) {
		return nil
	}
	status, resposta, err := c.pedir(ctx, http.MethodPost, corpo(&a))
	if err != nil && status != http.StatusGone {
		return err
	}
	revogado := false
	if _, e := c.alterar(func(x *Autorizacao) {
		switch {
		case x.Codigo != a.Codigo: // revogado enquanto o envio estava a caminho
			revogado = true
			if !slices.Contains(x.Apagar, a.Codigo) {
				x.Apagar = append(x.Apagar, a.Codigo)
			}
		case status == http.StatusGone && a.Convite != "": // o gestor apagou o time ou a área
			*x = Autorizacao{Apagar: x.Apagar, Fim: "o time " + a.Time + " ou a área " + a.Area + " não existe mais"}
		case err == nil && x.Quando.Equal(a.Quando) && x.Funcao == a.Funcao:
			x.UltimoEnvio = agora.UTC()
			if a.Convite != "" {
				x.Politica = lerPolitica(resposta)
				x.PoliticaIA = lerPoliticaIA(resposta, x.PoliticaIA)
				x.Casos = lerCasos(resposta)
			}
		}
	}); e != nil {
		return e
	}
	if revogado {
		return c.Excluir(ctx)
	}
	if status == http.StatusGone && a.Convite != "" {
		return nil // já ficou registrado em Fim
	}
	return err
}

var segredo = regexp.MustCompile(`[0-9a-f]{64}`)

func (c *Cliente) pedir(ctx context.Context, metodo string, v any) (status int, resposta []byte, err error) {
	b, err := json.Marshal(v)
	if err != nil {
		return 0, nil, err
	}
	q, err := http.NewRequestWithContext(ctx, metodo, c.Endereco, bytes.NewReader(b))
	if err != nil {
		return 0, nil, err
	}
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("User-Agent", "metron")
	q.Header.Set("x-region", "sa-east-1") // processa em São Paulo (decisão 27A)
	p, err := c.HTTP.Do(q)
	if err != nil {
		return 0, nil, err
	}
	defer p.Body.Close()
	var x struct {
		OK   bool   `json:"ok"`
		Erro string `json:"erro"`
	}
	b, err = io.ReadAll(io.LimitReader(p.Body, 4096))
	if err != nil {
		return p.StatusCode, nil, err
	}
	_ = json.Unmarshal(b, &x)
	if p.StatusCode != http.StatusOK || !x.OK { // uma página de rede pública também responde 200
		return p.StatusCode, nil, fmt.Errorf("o servidor respondeu %d: %s", p.StatusCode, segredo.ReplaceAllString(x.Erro, "…"))
	}
	return p.StatusCode, b, nil
}
