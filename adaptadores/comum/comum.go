// SPDX-License-Identifier: FSL-1.1-ALv2

// Package comum reúne o que os adaptadores compartilham: leitura rápida de JSON, nomes sem
// dados pessoais e reconhecimento de testes e commits.
package comum

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"metron.agnostica.dev/nucleo"
)

// Canonico ordena as chaves, para a mesma chamada ter sempre o mesmo hash.
func Canonico(r []byte) []byte {
	var v any
	dec := json.NewDecoder(bytes.NewReader(r))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return r
	}
	b, err := json.Marshal(v)
	if err != nil {
		return r
	}
	return b
}

func HashDe(partes ...[]byte) (h nucleo.Hash) {
	s := sha256.New()
	for _, p := range partes {
		fmt.Fprintf(s, "%d:", len(p))
		s.Write(p)
	}
	copy(h[:], s.Sum(nil))
	return h
}

// Programa extrai o programa (e o subcomando) sem argumentos, que podem ter segredos.
func Programa(cmd string) string {
	cmd = strings.NewReplacer("&&", "\n", "||", "\n", ";", "\n", "|", "\n").Replace(cmd)
	for seg := range strings.SplitSeq(cmd, "\n") {
		ps := strings.Fields(seg)
		for len(ps) > 0 && (strings.Contains(ps[0], "=") || ps[0] == "sudo" || ps[0] == "time" || ps[0] == "env") {
			ps = ps[1:]
		}
		if len(ps) == 0 || strings.HasPrefix(ps[0], "#") {
			continue
		}
		prog := ps[0]
		if i := strings.LastIndexAny(prog, `/\`); i >= 0 {
			prog = prog[i+1:]
		}
		if prog == "cd" || prog == "export" || prog == "source" || prog == "set" || !simples(prog) {
			continue
		}
		if len(ps) > 1 && comSub[prog] && simples(ps[1]) && ps[1][0] != '-' {
			return prog + " " + ps[1]
		}
		return prog
	}
	return "outro"
}

var comSub = map[string]bool{"git": true, "npm": true, "npx": true, "pnpm": true, "yarn": true, "go": true,
	"cargo": true, "docker": true, "kubectl": true, "gh": true, "dotnet": true, "mvn": true, "gradle": true, "pip": true}

func simples(s string) bool {
	if s == "" || len(s) > 30 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_.:", c)) {
			return false
		}
	}
	return true
}

// NomeDoProjeto tira a pasta pessoal do nome que o Claude Code dá ao projeto,
// em que todo caractere especial do caminho vira hífen.
func NomeDoProjeto(dir, casa string) string {
	pref := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, casa)
	if casa == "" || pref == "-" {
		return dir
	}
	if dir == pref {
		return "pasta pessoal"
	}
	if s, ok := strings.CutPrefix(dir, pref+"-"); ok && s != "" {
		return s
	}
	return dir
}

var (
	teste  = regexp.MustCompile(`(^|[\s/(])(pytest|phpunit|rspec|jest|vitest|mocha|ctest|tox|(npm|pnpm|yarn|bun)( run)? test\S*|(go|cargo|dotnet|flutter|composer|rails|playwright|mvnw?|gradlew?)( \S+)*? (test|verify|check)|go test|node( \S+)*? --test|make (test|check)|unittest)([\s;|&)]|$)`)
	commit = regexp.MustCompile(`(^|[\s(])git( -C \S+)? commit(\s|$)`)
	// Depois destes, o código de saída não é mais o do teste.
	esconde = regexp.MustCompile(`\||;|[^&]&\s*$|\n`)
)

// ConclusaoDe só aceita teste ou commit cujo código de saída chega intacto ao log.
// Em "teste | tail", o Claude Code registra sucesso mesmo quando o teste falha.
func ConclusaoDe(cmd string) nucleo.Conclusao {
	cmd = strings.TrimSpace(cmd)
	if i := commit.FindStringIndex(cmd); i != nil {
		// A mensagem pode ter qualquer caractere: vale só o que vem antes dela.
		// Depois da mensagem, um "| tail" também esconderia o resultado.
		ts := trechos(cmd[i[0]:])
		if !esconde.MatchString(cmd[:i[0]]) && len(ts) > 0 && !slices.ContainsFunc(ts, func(t trecho) bool { return t.sep != "" && t.sep != "&&" }) {
			return nucleo.Conclui
		}
		return nucleo.Incerto
	}
	if !teste.MatchString(cmd) {
		return nucleo.NaoConclui
	}
	if esconde.MatchString(strings.ReplaceAll(cmd, "2>&1", "")) {
		return nucleo.Incerto
	}
	return nucleo.Conclui
}

// Linhas entrega cada linha não vazia do arquivo, sem limite de tamanho.
func Linhas(r io.Reader, f func([]byte)) error {
	br := bufio.NewReaderSize(r, 1<<16)
	var buf []byte
	for {
		buf = buf[:0]
		var err error
		for {
			parte, e := br.ReadSlice('\n')
			buf = append(buf, parte...)
			err = e
			if !errors.Is(e, bufio.ErrBufferFull) {
				break
			}
		}
		if len(bytes.TrimSpace(buf)) > 0 {
			f(buf)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if cap(buf) > 8<<20 { // não segura na memória o tamanho da maior linha
			buf = nil
		}
	}
}
