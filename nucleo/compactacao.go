// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var marca = regexp.MustCompile(`^\[linha acima repetida mais (\d+) vezes\]$`)

// Compactar agrupa linhas idênticas seguidas. Só devolve true quando o texto
// encolhe e a reconstrução é idêntica ao original.
// Na v0.1 é usada apenas para simular o ganho; nunca altera a saída real.
func Compactar(s string, minimo int) (string, bool) {
	if minimo < 2 || strings.Count(s, "\n") < minimo-1 {
		return s, false
	}
	if !temRepeticao(s, minimo) {
		return s, false
	}
	var b strings.Builder
	mudou, ant, n, primeira := false, "", 0, true
	solta := func() {
		if n == 0 {
			return
		}
		rep := 1
		if n >= minimo {
			mudou = true
		} else {
			rep = n
		}
		for i := 0; i < rep; i++ {
			if !primeira {
				b.WriteByte('\n')
			}
			primeira = false
			b.WriteString(ant)
		}
		if n >= minimo {
			fmt.Fprintf(&b, "\n[linha acima repetida mais %d vezes]", n-1)
		}
	}
	for l := range strings.SplitSeq(s, "\n") {
		if n > 0 && l == ant {
			n++
			continue
		}
		solta()
		ant, n = l, 1
	}
	solta()
	if !mudou {
		return s, false
	}
	c := b.String()
	if len(c) >= len(s) || Reconstruir(c) != s {
		return s, false
	}
	return c, true
}

func temRepeticao(s string, minimo int) bool {
	ant, n := "", 0
	for l := range strings.SplitSeq(s, "\n") {
		if n > 0 && l == ant {
			if n++; n >= minimo {
				return true
			}
			continue
		}
		ant, n = l, 1
	}
	return false
}

// Reconstruir desfaz Compactar.
func Reconstruir(c string) string {
	var b strings.Builder
	ant, primeira := "", true
	for l := range strings.SplitSeq(c, "\n") {
		if m := marca.FindStringSubmatch(l); m != nil && !primeira {
			n, err := strconv.Atoi(m[1])
			if err == nil && n < 1<<28 {
				for i := 0; i < n; i++ {
					b.WriteByte('\n')
					b.WriteString(ant)
				}
				continue
			}
		}
		if !primeira {
			b.WriteByte('\n')
		}
		primeira = false
		b.WriteString(l)
		ant = l
	}
	return b.String()
}
