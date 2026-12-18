// SPDX-License-Identifier: FSL-1.1-ALv2

package claudecode

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"metron.agnostica.dev/adaptadores/comum"
	"metron.agnostica.dev/nucleo"
)

func TestProgramaNuncaTrazArgumentos(t *testing.T) {
	for cmd, quer := range map[string]string{
		"npm test -- --token=abc":                     "npm test",
		"SENHA=segredo123 ./deploy.sh prod":           "deploy.sh",
		"cd /home/x/cliente-secreto && go test ./...": "go test",
		"/usr/bin/python3 -c 'print(1)'":              "python3",
		"git -C /segredo log":                         "git",
		"curl -H 'Authorization: x' https://a":        "curl",
		"$(cat senha)":                                "outro",
		"":                                            "outro",
		"export A=1; cat /etc/x | grep y":             "cat",
		"docker compose up":                           "docker compose",
	} {
		if g := comum.Programa(cmd); g != quer {
			t.Errorf("%q: %q, esperado %q", cmd, g, quer)
		}
	}
}

func TestHashIgnoraOrdemDasChaves(t *testing.T) {
	if string(comum.Canonico([]byte(`{"a":1,"b":2}`))) != string(comum.Canonico([]byte(`{"b":2, "a":1}`))) {
		t.Error("ordem mudou o hash")
	}
}

func TestNomeDoProjeto(t *testing.T) {
	for dir, quer := range map[string]string{"-home-ana-b-loja": "loja", "-home-ana-b": "pasta pessoal", "-srv-x": "-srv-x", "-home-ana-bia": "-home-ana-bia"} {
		if g := comum.NomeDoProjeto(dir, "/home/ana.b"); g != quer {
			t.Errorf("%s: %s", dir, g)
		}
	}
}

func TestConclusao(t *testing.T) {
	for cmd, quer := range map[string]nucleo.Conclusao{
		"npm test": nucleo.Conclui, "cd api && pytest -q 2>&1": nucleo.Conclui, "go test ./...": nucleo.Conclui, "./mvnw -B verify": nucleo.Conclui,
		"python3 -m unittest discover": nucleo.Conclui, "npm run test:unit": nucleo.Conclui, "git add -A && git commit -m 'a; b | c'": nucleo.Conclui,
		"npm test | tail -5": nucleo.Incerto, "pytest || true": nucleo.Incerto, "pytest; echo fim": nucleo.Incerto, "pytest &": nucleo.Incerto, "pytest\necho ok": nucleo.Incerto, "x; git commit -m a": nucleo.Incerto,
		"ls": nucleo.NaoConclui, "cat pytest.ini": nucleo.NaoConclui, "git log": nucleo.NaoConclui, "mkdir test": nucleo.NaoConclui, "grep test a.go": nucleo.NaoConclui,
	} {
		if g := comum.ConclusaoDe(cmd); g != quer {
			t.Errorf("%q: %v, esperado %v", cmd, g, quer)
		}
	}
}

func TestLinhaTruncadaNaoPassa(t *testing.T) {
	s := `{"type":"user","message":{"content":[{"type":"tool_result","content":"a\"b"}]},"n":1}`
	for i := 1; i < len(s); i++ {
		if _, ok := decodificar([]byte(s[:i])); ok {
			t.Fatalf("aceitou %q", s[:i])
		}
	}
	if _, ok := decodificar([]byte(s)); !ok {
		t.Fatal("rejeitou a linha completa")
	}
}

// Do log até a medição: o comando vem no pedido; a saída, na linha seguinte.
func TestProvaDoLogAteAMedicao(t *testing.T) {
	r, err := nucleo.CarregarRegras()
	if err != nil {
		t.Fatal(err)
	}
	raiz := t.TempDir()
	log := `{"type":"user","timestamp":"2026-12-10T10:00:00Z","message":{"content":"x"}}` + "\n"
	for i, s := range []string{"6 passed in 0.02s", "1 failed, 5 passed in 0.02s", "sem resumo"} {
		n := string(rune('1' + i))
		log += `{"type":"assistant","timestamp":"2026-12-10T10:0` + n + `:00Z","message":{"id":"m` + n + `","model":"claude-opus-5-5","usage":{"input_tokens":1,"output_tokens":9,"cache_read_input_tokens":30000},"content":[{"type":"tool_use","id":"t` + n + `","name":"Bash","input":{"command":"pytest 2>&1 | tail -3"}}]}}` + "\n" +
			`{"type":"user","timestamp":"2026-12-10T10:0` + n + `:30Z","message":{"content":[{"type":"tool_result","tool_use_id":"t` + n + `","is_error":false,"content":"` + s + `"}]}}` + "\n"
	}
	if err := os.MkdirAll(filepath.Join(raiz, "p"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raiz, "p", "a.jsonl"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &Adaptador{Raiz: raiz, Regras: r}
	fs, err := a.Fontes()
	if err != nil {
		t.Fatal(err)
	}
	d := nucleo.Medir(a, fs, r, time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), time.UTC).Relatorio(0).Diagnostico
	if d.Seguros != 1 || d.Incertos != 1 || d.Provas[nucleo.Aprovado] != 1 || d.Provas[nucleo.Reprovado] != 1 || d.Provas[nucleo.SemResumo] != 1 {
		t.Fatalf("%+v", d)
	}
}
