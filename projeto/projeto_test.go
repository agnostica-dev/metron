// SPDX-License-Identifier: FSL-1.1-ALv2

package projeto

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func escrever(t *testing.T, d, s string) string {
	t.Helper()
	c := filepath.Join(d, Arquivo)
	if err := os.WriteFile(c, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLer(t *testing.T) {
	d := t.TempDir()
	casos := []struct{ texto, erro string }{
		{`modelos = ["claude-sonnet-5-5"]` + "\n" + `dados = "pessoais"`, ""},
		{`dados = "pessoais"`, "precisa listar"},
		{`dados = "secreto"`, "use publicos"},
		{`acao = "parar"`, "use avisar"},
		{`modelo = ["x"]`, "campo desconhecido"},
		{`modelos = ["Claude Opus"]`, "nome de modelo"},
		{`modelos = [`, "metron.toml"},
		{"[extensoes]\naprovadas = [\"github\", \"bad name\"]", "nome de extensão"},
		{Modelo, ""},
		{`caso_de_uso = "atendimento-clientes"`, ""},
		{`caso_de_uso = "Atendimento"`, "caso_de_uso"},
		{`caso_de_uso = "a"`, "caso_de_uso"},
		{`caso_de_uso = "-x"`, "caso_de_uso"},
		{`caso_de_uso = "` + strings.Repeat("a", 41) + `"`, "caso_de_uso"},
		{"", ""},
	}
	for _, c := range casos {
		_, err := Ler(escrever(t, d, c.texto))
		if (c.erro == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.erro) {
			t.Errorf("%q: erro %v, esperado %q", c.texto, err, c.erro)
		}
	}
}

func TestPadroesEPermite(t *testing.T) {
	d := t.TempDir()
	p, err := Ler(escrever(t, d, `modelos = ["claude-sonnet-5-5", "gpt-5"]`+"\n"+`dados = "sensiveis"`))
	if err != nil || !p.Barrar {
		t.Fatal(err, p)
	}
	for m, ok := range map[string]bool{"claude-sonnet-5-5": true, "claude-sonnet-5-5-20261101": true, "us.anthropic.claude-sonnet-5-5-v1:0": true,
		"claude-sonnet-5": false, "claude-opus-5-5": false, "gpt-5": true, "gpt-5-mini": false, "GPT-5": true} {
		if p.Permite(m) != ok {
			t.Errorf("%s: %v", m, !ok)
		}
	}
	p, _ = Ler(escrever(t, d, `modelos = ["gpt-5"]`))
	if p.Barrar || p.Aprova("qualquer") != true {
		t.Fatal("sem dados sensíveis só avisa; sem lista de extensões aprova tudo")
	}
	p, _ = Ler(escrever(t, d, "[extensoes]\naprovadas = []"))
	if !p.TemLista || p.Aprova("github") {
		t.Fatal("lista vazia declarada não aprova nada")
	}
	var nada *Politica
	if !nada.Permite("x") || !nada.Aprova("x") {
		t.Fatal("sem política tudo passa")
	}
}

func TestAchar(t *testing.T) {
	casa := t.TempDir()
	t.Setenv("HOME", casa)
	escrever(t, casa, `dados = "publicos"`) // na pasta pessoal ainda vale
	repo := filepath.Join(casa, "repo")
	sub := filepath.Join(repo, "a", "b")
	os.MkdirAll(sub, 0o755)
	p, err := Achar(sub)
	if err != nil || p == nil || p.Dados != "publicos" {
		t.Fatal(p, err)
	}
	escrever(t, repo, `dados = "internos"`)
	if p, _ = Achar(sub); p.Dados != "internos" {
		t.Fatal("vale o arquivo mais próximo")
	}
	fora := t.TempDir()
	if p, err = Achar(fora); p != nil || err != nil {
		t.Fatal("fora da pasta pessoal, sem arquivo:", p, err)
	}
}
