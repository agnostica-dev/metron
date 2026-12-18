// SPDX-License-Identifier: FSL-1.1-ALv2

package comum

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"metron.agnostica.dev/nucleo"
)

// Decisão 19A: quando o código de saída do teste fica escondido ("teste | tail"),
// lê o resumo que a própria ferramenta de teste escreveu. Só aprova com prova
// explícita e nenhum sinal de falha. Na dúvida, não aprova.

// trecho é um comando simples e o que o liga ao próximo.
type trecho struct{ cmd, sep string }

// trechos separa a linha de comando respeitando aspas.
func trechos(cmd string) (ts []trecho) {
	var b strings.Builder
	var aspas byte
	corta := func(sep string) {
		if s := strings.TrimSpace(b.String()); s != "" {
			ts = append(ts, trecho{s, sep})
		}
		b.Reset()
	}
	for i := 0; i < len(cmd); i++ {
		c := cmd[i]
		switch {
		case c == '\\' && aspas != '\'' && i+1 < len(cmd):
			if cmd[i+1] != '\n' {
				b.WriteString(cmd[i : i+2])
			}
			i++
			continue
		case aspas != 0:
			if c == aspas {
				aspas = 0
			}
		case c == '\'' || c == '"':
			aspas = c
		case c == ';' || c == '\n':
			corta(string(c))
			continue
		case c == '|' || c == '&':
			if c == '&' && (i > 0 && cmd[i-1] == '>' || i+1 < len(cmd) && cmd[i+1] == '>') { // 2>&1, &>
				break
			}
			if i+1 < len(cmd) && (cmd[i+1] == c || c == '|' && cmd[i+1] == '&') {
				sep := "|"
				if cmd[i+1] == c {
					sep = cmd[i : i+2]
				}
				corta(sep)
				i++
				continue
			}
			corta(string(c))
			continue
		}
		b.WriteByte(c)
	}
	corta("")
	return ts
}

// leitura diz se a saída de um comando permite confiar no resumo que aparecer.
type leitura struct {
	motivo nucleo.Prova // NaoLido quando pode ser lida
	testes int          // quantos testes o comando roda
	commit bool
}

var (
	laco     = regexp.MustCompile(`(^|[\s;&|(])(for|while|until|xargs|parallel|watch|timeout -k)\s|-exec\b`)
	varios   = regexp.MustCompile(`\s(--workspaces?|-ws|-r|--recursive|--no-bail|--if-present)(\s|=|$)|\b(lerna|turbo|nx|concurrently|run-p|npm-run-all|cypress)\b|testFailureIgnore|failure\.ignore|-fae|-fn\b`)
	passa    = regexp.MustCompile(`^(tail|tee|cat)(\s|$)`)
	guarda   = regexp.MustCompile(`(?:^|[^&0-9>])(?:[12&])?>>?\s*([^\s&>|;]+)`)
	leArq    = regexp.MustCompile(`^(sudo )?(cat|tail|head|less|more|grep|egrep|rg|sed|awk|cut)\s`)
	arqSaida = regexp.MustCompile(`\.(log|txt|out|tmp|json|xml)\b|/tmp/`)
	heredoc  = regexp.MustCompile(`<<-?\s*['"\\]?\w`)
)

func analisar(cmd string) (l leitura) {
	cmd = strings.TrimSpace(cmd)
	if i := commit.FindStringIndex(cmd); i != nil {
		l.commit = true // a prova é a linha que o git escreve ao gravar
		return l
	}
	if heredoc.MatchString(cmd) || laco.MatchString(cmd) || varios.MatchString(cmd) {
		l.motivo = nucleo.VariosTestes
		return l
	}
	ts := trechos(cmd)
	grupo := strings.ContainsAny(cmd, "{}") || strings.Contains(strings.ReplaceAll(cmd, "$(", ""), "(")
	destino, visto := "", false
	for i := 0; i < len(ts); i++ {
		t := ts[i]
		ehTeste := teste.MatchString(t.cmd)
		if ehTeste {
			visto = true
			l.testes++
			if t.sep == "&" || strings.Contains(t.cmd, "/dev/null") {
				l.motivo = nucleo.Filtrado
				return l
			}
			if g := guarda.FindStringSubmatch(strings.ReplaceAll(t.cmd, "2>&1", "")); g != nil {
				destino = strings.Trim(g[1], `"'`)
			}
		}
		// Só serve o que deixa passar o fim da saída. Um filtro pode esconder a falha.
		for j := i; (ehTeste || grupo && visto) && j < len(ts)-1 && ts[j].sep == "|"; j++ {
			if !passa.MatchString(ts[j+1].cmd) {
				l.motivo = nucleo.Filtrado
				return l
			}
		}
		// Arquivo antigo na mesma saída poderia trazer o resumo de outra execução.
		if !ehTeste && leArq.MatchString(t.cmd) && arqSaida.MatchString(t.cmd) || destino != "" && !ehTeste && leArq.MatchString(t.cmd) {
			if destino == "" || !strings.Contains(t.cmd, destino) || !passa.MatchString(t.cmd) || t.sep == "|" && i+1 < len(ts) && !passa.MatchString(ts[i+1].cmd) {
				l.motivo = nucleo.Filtrado
				return l
			}
		}
	}
	return l
}

var (
	ansi    = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")
	cortado = regexp.MustCompile(`(?i)truncated|persisted-output|output too large|full output saved`)
	falhou  = regexp.MustCompile(`(?im)\b[1-9]\d* (tests? |specs? |suites? )?(failed|failing|failures?|errors?|flaky|did not run|interrupted|broken|timed ?out)\b` +
		`|(failures|errors): *[1-9]|^(npm (err!|error)|.*\belifecycle\b)|error command failed|\*\*\*.*\berror\b|not remade because|\berror \d+ \(ignored\)` +
		`|^error(\[\w+\])?:|evaluation failed|there were failing tests|command not found|^[#ℹ] (fail|cancelled) [1-9]|traceback \(most|unhandled (error|rejection)`)
	falhouM = regexp.MustCompile(`(?m)\bFAILED\b|\bFAILURES?!?\b|^\s*(--- )?FAIL\b|\bERRORS?!|^panic:|BUILD FAILURE|[✖✗✘❌]`)

	rPytest = regexp.MustCompile(`(?m)^=*\s*((?:\d+ [a-z]+, )*\d+ [a-z]+) in [\d.]+s(?: \([\d:]+\))?\s*=*\s*$`)
	passou  = regexp.MustCompile(`(?:^|\s)([1-9]\d*) passed`)
	rUnit   = regexp.MustCompile(`(?m)^Ran ([1-9]\d*) tests? in [\d.]+s\s*\n\s*\nOK( \([a-z= \d,]+\))?\s*$`)
	rJest   = regexp.MustCompile(`(?m)^\s*Test Suites:\s+(?:\d+ skipped, )?[1-9]\d* passed, (?:\d+ of )?\d+ total\s*\n\s*Tests:\s+(?:\d+ (?:skipped|todo), )*[1-9]\d* passed, \d+ total\s*$`)
	rVitest = regexp.MustCompile(`(?m)^\s*Test Files\s+[1-9]\d* passed(?: \| \d+ skipped)? \(\d+\)\s*\n\s*Tests\s+[1-9]\d* passed(?: \| \d+ (?:skipped|todo))* \(\d+\)\s*(?:\n.*)*?\n\s*Duration\s`)
	rMocha  = regexp.MustCompile(`(?m)^\s+[1-9]\d* passing \([\d.]+m?[sm]\)\s*$`)
	rNode   = regexp.MustCompile(`(?m)^([#ℹ]) pass [1-9]\d*\s*\n[#ℹ] fail 0\s*\n[#ℹ] cancelled 0\s*$`)
	rPwTot  = regexp.MustCompile(`(?m)^Running (\d+) tests? using \d+ workers?`)
	rPw     = regexp.MustCompile(`(?m)^\s+([1-9]\d*) passed \([\d.]+m?[smh]\)\s*$`)
	rPwPula = regexp.MustCompile(`(?m)^\s+(\d+) skipped\s*$`)
	rGo     = regexp.MustCompile(`(?m)^ok  \t\S+\t(?:[\d.]+s|\(cached\))(?:\s+coverage: .*)?\s*$`)
	rCargo  = regexp.MustCompile(`(?m)^test result: ok\. [1-9]\d* passed; 0 failed;`)
	rCtest  = regexp.MustCompile(`(?m)^100% tests passed(?:, 0 tests failed)? out of [1-9]\d*\s*$`)
	rMaven  = regexp.MustCompile(`(?m)Tests run: [1-9]\d*, Failures: 0, Errors: 0, Skipped: \d+\s*$`)
	rTox    = regexp.MustCompile(`(?m)^\s+congratulations :\)`)
	rCommit = regexp.MustCompile(`(?m)^\[[^\]\n]+ [0-9a-f]{7,40}\] `)
	temTox  = regexp.MustCompile(`(^|[\s/])tox(\s|$)`)
)

// O Claude Code já corta saídas bem menores que isto.
const maxSaida = 64 << 10

func (l leitura) ler(cmd, s string) nucleo.Prova {
	if len(s) > maxSaida {
		return nucleo.SemResumo
	}
	s = strings.ReplaceAll(ansi.ReplaceAllString(s, ""), "\r", "")
	ruim := falhou.MatchString(s) || falhouM.MatchString(s)
	if l.motivo != nucleo.NaoLido {
		return l.motivo
	}
	if ruim {
		return nucleo.Reprovado
	}
	if cortado.MatchString(s) {
		return nucleo.SemResumo
	}
	if l.commit {
		if rCommit.MatchString(s) {
			return nucleo.Aprovado
		}
		return nucleo.SemResumo
	}
	n := 0
	for _, g := range rPytest.FindAllStringSubmatch(s, -1) {
		if passou.MatchString(g[1]) {
			n++
		}
	}
	for _, r := range []*regexp.Regexp{rUnit, rJest, rVitest, rMocha, rNode, rCtest} {
		n += len(r.FindAllStringIndex(s, -1))
	}
	// Go e Cargo escrevem uma linha por pacote: não dá para contar quantos testes foram.
	if l.testes == 1 && (rGo.MatchString(s) || rCargo.MatchString(s)) {
		n++
	}
	if rMaven.MatchString(s) && strings.Contains(s, "BUILD SUCCESS") {
		n++
	}
	n += playwright(s)
	if temTox.MatchString(cmd) && !rTox.MatchString(s) {
		n = 0
	}
	if n > 0 && n >= l.testes {
		return nucleo.Aprovado
	}
	return nucleo.SemResumo
}

// O Playwright escreve as falhas antes dos aprovados: um corte pode escondê-las.
// Só vale quando o total anunciado no início também aparece e a soma fecha.
func playwright(s string) int {
	t, p := rPwTot.FindAllStringSubmatch(s, -1), rPw.FindAllStringSubmatch(s, -1)
	if len(t) != 1 || len(p) != 1 {
		return 0
	}
	soma := Inteiro([]byte(p[0][1]))
	for _, x := range rPwPula.FindAllStringSubmatch(s, -1) {
		soma += Inteiro([]byte(x[1]))
	}
	if strconv.FormatInt(soma, 10) != t[0][1] {
		return 0
	}
	return 1
}

// ProvaDe lê o resultado de um comando com o código de saída escondido.
func ProvaDe(cmd string, saida []string) nucleo.Prova {
	return analisar(cmd).ler(cmd, strings.Join(slices.Clone(saida), "\n"))
}
