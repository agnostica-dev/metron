// SPDX-License-Identifier: FSL-1.1-ALv2

package comum

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"metron.agnostica.dev/nucleo"
)

// comandoDe associa cada saída real ao comando que a gerou.
var comandoDe = map[string]string{"pytest": "pytest", "unittest": "python3 -m unittest", "jest": "npm test", "vitest": "vitest run", "mocha": "npm test",
	"node": "node --test", "playwright": "playwright test", "go": "go test ./...", "cargo": "cargo test", "make": "make test", "ctest": "ctest",
	"tox": "tox", "commit": "git commit -m x", "maven": "mvn test"}

// Saídas reais, aprovadas ou reprovadas pelo código de saída da ferramenta.
// Nenhum corte do fim ("tail -n k") pode transformar uma falha em aprovação.
func TestNenhumaFalhaVirouAprovacao(t *testing.T) {
	arqs, _ := filepath.Glob("testdata/resumos/*.txt")
	if len(arqs) < 50 {
		t.Fatalf("faltam saídas reais: %d", len(arqs))
	}
	aprovadas, cortes := map[string]bool{}, 0
	for _, a := range arqs {
		b, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		nome := filepath.Base(a)
		ferr, _, _ := strings.Cut(nome, "_")
		falha := strings.Contains(nome, ".falha.") || nome == "maven_ignora.ok.txt"
		linhas := strings.SplitAfter(strings.TrimSuffix(string(b), "\n"), "\n")
		for k := 1; k <= len(linhas); k++ {
			cortes++
			p := ProvaDe(comandoDe[ferr]+" 2>&1 | tail -"+"9", []string{strings.Join(linhas[len(linhas)-k:], "")})
			if p == nucleo.Aprovado && falha {
				t.Errorf("%s: falha aprovada com tail -%d", nome, k)
			}
			if p == nucleo.Reprovado && !falha && !strings.Contains(nome, "instavel") {
				t.Errorf("%s: aprovado lido como falha com tail -%d", nome, k)
			}
			if p == nucleo.Aprovado {
				aprovadas[nome] = true
			}
		}
	}
	for _, a := range arqs {
		n := filepath.Base(a)
		semProva := strings.Contains(n, "so_pula") || strings.Contains(n, "vazio") || strings.Contains(n, "instavel") || strings.Contains(n, "sem_teste") || strings.Contains(n, "ignora")
		if strings.Contains(n, ".ok.") && aprovadas[n] == semProva {
			t.Errorf("%s: aprovada=%v", n, aprovadas[n])
		}
	}
	// Se uma saída "passa" tiver falhado ao ser gerada, o teste não prova nada.
	if len(aprovadas) < 21 {
		t.Errorf("poucas saídas aprovadas: %v", aprovadas)
	}
	t.Logf("%d saídas, %d cortes, %d aprovadas", len(arqs), cortes, len(aprovadas))
}

func TestProvaPorComando(t *testing.T) {
	const bom = "6 passed in 0.02s"
	for _, c := range []struct {
		cmd, saida string
		quer       nucleo.Prova
	}{
		{"pytest | tail -3", bom, nucleo.Aprovado},
		{"cd api && pytest -q 2>&1 | tail -3; echo fim", bom + "\nfim", nucleo.Aprovado},
		{"pytest || true", bom, nucleo.Aprovado},
		{"pytest | tee /tmp/a.log | tail -2", bom, nucleo.Aprovado},
		{"pytest > /tmp/a.log 2>&1; tail -3 /tmp/a.log", bom, nucleo.Aprovado},
		{"pytest > /tmp/a.log 2>&1; tail -3 /tmp/velho.log", bom, nucleo.Filtrado},
		{"pytest > /tmp/a.log 2>&1; grep passed /tmp/a.log", bom, nucleo.Filtrado},
		{"cat velho.log; pytest | tail", bom, nucleo.Filtrado},
		{"pytest | grep passed", bom, nucleo.Filtrado},
		{"pytest | head -20", bom, nucleo.Filtrado},
		{"pytest | tail -5 | grep -o passed", bom, nucleo.Filtrado},
		{"(cd a && pytest) | grep passed", bom, nucleo.Filtrado},
		{"(cd a; pytest; ls) | grep passed", bom, nucleo.Filtrado},
		{"pytest 2>/dev/null | tail", bom, nucleo.Filtrado},
		{"pytest &", bom, nucleo.Filtrado},
		{"for d in a b; do pytest $d | tail -1; done", bom, nucleo.VariosTestes},
		{"npm test --workspaces | tail", bom, nucleo.VariosTestes},
		{"pytest a | tail -1; pytest b | tail -1", bom, nucleo.SemResumo},
		{"pytest a | tail -1; pytest b | tail -1", bom + "\n" + bom, nucleo.Aprovado},
		{"pytest a | tail -1; pytest b | tail -1", bom + "\n1 failed, 5 passed in 0.1s", nucleo.Reprovado},
		{"go test ./a | tail -1; go test ./b | tail -1", "ok  \tx/a\t0.1s", nucleo.SemResumo},
		{"pytest | tail", "\x1b[32m=== \x1b[1m6 passed\x1b[0m\x1b[32m in 0.02s ===\x1b[0m", nucleo.Aprovado},
		{"pytest | tail", "... [900 lines truncated] ...\n" + bom, nucleo.SemResumo},
		{"pytest | tail", "6 passed", nucleo.SemResumo},
		{"pytest | tail", "bash: pytest: command not found", nucleo.Reprovado},
		{"npm test | tail", "tudo certo", nucleo.SemResumo},
		{"npm test | tail", "5 passed (3.2s)", nucleo.SemResumo},
		{"npm test; echo $?", "  5 passing (3ms)\nnpm error code 1", nucleo.Reprovado},
		{"x; git commit -m a", "[main abc1234] a\n 1 file changed", nucleo.Aprovado},
		{"x; git commit -m a", "nothing to commit, working tree clean", nucleo.SemResumo},
		{"pytest | tail -1; git commit -m a", "1 failed in 0.1s\n[main abc1234] a", nucleo.Reprovado},
	} {
		if g := ProvaDe(c.cmd, []string{c.saida}); g != c.quer {
			t.Errorf("%q / %q: %v, esperado %v", c.cmd, c.saida, g, c.quer)
		}
	}
	if ConclusaoDe("git commit -m 'a; b' | tail -3") != nucleo.Incerto || ConclusaoDe("git commit -m 'a; b | c' && git push") != nucleo.Conclui {
		t.Error("commit")
	}
}

func FuzzProva(f *testing.F) {
	f.Add("pytest | tail", "6 passed in 0.02s")
	f.Add("'\"\\", "")
	f.Fuzz(func(t *testing.T, cmd, s string) {
		// Qualquer saída que também traga uma falha explícita nunca é aprovada.
		if ProvaDe(cmd, []string{s + "\n1 failed, 2 passed in 0.1s\n"}) == nucleo.Aprovado {
			t.Errorf("%q %q", cmd, s)
		}
	})
}
