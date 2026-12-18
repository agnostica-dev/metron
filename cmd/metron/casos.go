// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"metron.agnostica.dev/envio"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/projeto"
)

// Casos de uso (decisão 43C, com 45.2C): vale o caso_de_uso do metron.toml do repositório; sem ele, o que a
// pessoa informou para a pasta com "metron caso". Na máquina fica só um resumo irreversível da pasta.

const arquivoDeCasos = "casos.json"

type casosLocais struct {
	Pastas   map[string]string `json:"pastas"`   // resumo da pasta -> código
	Avisados map[string]string `json:"avisados"` // resumo da pasta -> dia do último lembrete
}

func resumoDaPasta(d string) string {
	h := sha256.Sum256([]byte("metron-caso\x00" + d))
	return hex.EncodeToString(h[:16])
}

func lerCasosLocais(p *local.Pasta) casosLocais {
	var c casosLocais
	if b, err := os.ReadFile(filepath.Join(p.Dir, arquivoDeCasos)); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Pastas == nil {
		c.Pastas = map[string]string{}
	}
	if c.Avisados == nil {
		c.Avisados = map[string]string{}
	}
	return c
}

func gravarCasosLocais(p *local.Pasta, c casosLocais) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return local.Trocar(filepath.Join(p.Dir, arquivoDeCasos), b, 0o600)
}

// pastasAcima devolve a pasta e as de cima, até a raiz.
func pastasAcima(pasta string) []string {
	d, err := filepath.Abs(pasta)
	if err != nil {
		return nil
	}
	var out []string
	for {
		out = append(out, d)
		cima := filepath.Dir(d)
		if cima == d {
			return out
		}
		d = cima
	}
}

// classificador liga uma pasta ao caso de uso e ao nível de dados. Arquivo inválido não classifica.
func classificador(p *local.Pasta) func(pasta string) (caso, dados string) {
	c := lerCasosLocais(p)
	return func(pasta string) (string, string) {
		caso, dados, _ := casoDaPasta(c, pasta)
		return caso, dados
	}
}

// casoDaPasta diz também de onde veio o caso: "arquivo", "pessoa" ou "".
func casoDaPasta(c casosLocais, pasta string) (caso, dados, origem string) {
	if pol, err := projeto.Achar(pasta); err == nil && pol != nil {
		dados = pol.Dados
		if pol.CasoDeUso != "" {
			return pol.CasoDeUso, dados, "arquivo"
		}
	}
	for _, d := range pastasAcima(pasta) {
		if x := c.Pastas[resumoDaPasta(d)]; x != "" {
			return x, dados, "pessoa"
		}
	}
	return "", dados, ""
}

func listaDeCasos(a *envio.Autorizacao) string {
	var xs []string
	for i, c := range a.Casos {
		if i == 10 {
			xs = append(xs, fmt.Sprintf("e mais %d", len(a.Casos)-10))
			break
		}
		xs = append(xs, fmt.Sprintf("%s (%s)", c.Codigo, c.Nome))
	}
	return strings.Join(xs, ", ")
}

// lembreteDeCaso, no início da conversa: a pasta não tem caso de uso do time. Uma vez por dia e por pasta.
func lembreteDeCaso(p *local.Pasta, a *envio.Autorizacao, pasta string) string {
	if len(a.Casos) == 0 || pasta == "" {
		return ""
	}
	c := lerCasosLocais(p)
	caso, _, _ := casoDaPasta(c, pasta)
	if a.TemCaso(caso) {
		return ""
	}
	abs, err := filepath.Abs(pasta)
	if err != nil {
		return ""
	}
	k, hoje := resumoDaPasta(abs), time.Now().Format(time.DateOnly)
	if c.Avisados[k] == hoje {
		return ""
	}
	for x, d := range c.Avisados { // guarda só os lembretes recentes
		if d < time.Now().AddDate(0, 0, -7).Format(time.DateOnly) {
			delete(c.Avisados, x)
		}
	}
	c.Avisados[k] = hoje
	if gravarCasosLocais(p, c) != nil {
		return ""
	}
	inicio := "Esta pasta não tem caso de uso do time " + a.Time + "."
	if caso != "" {
		inicio = fmt.Sprintf("O caso de uso %q não existe no time %s.", caso, a.Time)
	}
	return inicio + " Para informar, nesta pasta: ~/.metron/bin/metron caso CODIGO. Códigos: " + listaDeCasos(a) + "."
}

var errUsoCaso = errors.New("use: caso (mostra o desta pasta), caso CODIGO ou caso remover")

func comandoCaso(args []string) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	pasta, err := os.Getwd()
	if err != nil {
		return err
	}
	var a envio.Autorizacao
	if cl := clienteDoTime(p); cl != nil {
		if x, err := cl.Ler(); err == nil && cl.Ligada(&x) {
			a = x
		}
	}
	if a.Codigo == "" {
		return errors.New("você não participa de nenhum time; o caso de uso só serve para o painel do gestor")
	}
	c := lerCasosLocais(p)
	switch {
	case len(args) == 0:
		caso, _, origem := casoDaPasta(c, pasta)
		switch {
		case caso == "":
			fmt.Println("Esta pasta não tem caso de uso.")
		case !a.TemCaso(caso):
			fmt.Printf("Esta pasta está como %q, que não existe no time %s: o gasto conta como sem caso de uso.\n", caso, a.Time)
		case origem == "arquivo":
			fmt.Printf("Caso de uso: %s, definido no metron.toml do repositório.\n", caso)
		default:
			fmt.Printf("Caso de uso: %s, informado por você para esta pasta.\n", caso)
		}
		if len(a.Casos) == 0 {
			fmt.Println("O gestor do time ainda não cadastrou casos de uso.")
		} else {
			fmt.Println("Casos do time:", listaDeCasos(&a))
		}
		return nil
	case len(args) == 1 && args[0] == "remover":
		for _, d := range pastasAcima(pasta) {
			if k := resumoDaPasta(d); c.Pastas[k] != "" {
				delete(c.Pastas, k)
				if err := gravarCasosLocais(p, c); err != nil {
					return err
				}
				fmt.Println("Removido. O gasto desta pasta volta a contar como sem caso de uso, a menos que o metron.toml diga outro.")
				return nil
			}
		}
		fmt.Println("Esta pasta não tinha caso de uso informado por você.")
		return nil
	case len(args) == 1:
		codigo := strings.ToLower(strings.TrimSpace(args[0]))
		if !a.TemCaso(codigo) {
			if len(a.Casos) == 0 {
				return errors.New("o gestor do time ainda não cadastrou casos de uso")
			}
			return fmt.Errorf("o time %s não tem o caso %q. Códigos: %s", a.Time, codigo, listaDeCasos(&a))
		}
		abs, err := filepath.Abs(pasta)
		if err != nil {
			return err
		}
		c.Pastas[resumoDaPasta(abs)] = codigo
		if err := gravarCasosLocais(p, c); err != nil {
			return err
		}
		fmt.Printf("Esta pasta e as de dentro passam a contar no caso de uso %s. Sai só o código; nunca a pasta ou o projeto.\n", codigo)
		if pol, err := projeto.Achar(pasta); err == nil && pol != nil && pol.CasoDeUso != "" && pol.CasoDeUso != codigo {
			fmt.Printf("Atenção: o metron.toml do repositório diz %s, e o arquivo vale mais.\n", pol.CasoDeUso)
		}
		return nil
	}
	return errUsoCaso
}
