// SPDX-License-Identifier: FSL-1.1-ALv2

package comum

import (
	"bytes"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// Leitor de JSON de passagem única, sem cópias. A biblioteca padrão relê o
// mesmo texto a cada nível, o que dobrava o tempo em logs grandes.

func espaco(b []byte, i int) int {
	for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	return i
}

// fimTexto recebe a posição da aspa inicial e devolve a posição após a final, ou -1.
func fimTexto(b []byte, i int) int {
	i++
	for {
		j := bytes.IndexByte(b[i:], '"')
		if j < 0 {
			return -1
		}
		j += i
		n := 0
		for k := j - 1; k >= i && b[k] == '\\'; k-- {
			n++
		}
		if n%2 == 0 {
			return j + 1
		}
		i = j + 1
	}
}

// FimValor devolve a posição após o valor que começa em i, ou -1 se estiver incompleto.
func FimValor(b []byte, i int) int {
	if i >= len(b) {
		return -1
	}
	switch b[i] {
	case '"':
		return fimTexto(b, i)
	case '{', '[':
		var pilha []byte
		for i < len(b) {
			switch c := b[i]; c {
			case '"':
				if i = fimTexto(b, i); i < 0 {
					return -1
				}
				continue
			case '{', '[':
				pilha = append(pilha, c+2) // '{'+2 == '}' e '['+2 == ']'
			case '}', ']':
				if pilha[len(pilha)-1] != c {
					return -1
				}
				if pilha = pilha[:len(pilha)-1]; len(pilha) == 0 {
					return i + 1
				}
			}
			i++
		}
		return -1
	}
	j := i
	for j < len(b) && bytes.IndexByte([]byte(",]} \t\r\n"), b[j]) < 0 {
		j++
	}
	switch s := string(b[i:j]); s {
	case "true", "false", "null":
		return j
	default:
		if _, err := strconv.ParseFloat(s, 64); err != nil && !foraDeFaixa(err) {
			return -1
		}
		if c := s[0]; c != '-' && (c < '0' || c > '9') {
			return -1
		}
		return j
	}
}

func foraDeFaixa(err error) bool {
	e, ok := err.(*strconv.NumError)
	return ok && e.Err == strconv.ErrRange
}

// Percorrer visita os itens de um objeto ou lista. Devolve false se o JSON estiver quebrado.
func Percorrer(b []byte, visita func(chave string, v []byte)) bool {
	i := espaco(b, 0)
	if i >= len(b) || (b[i] != '{' && b[i] != '[') {
		return false
	}
	objeto, fim := b[i] == '{', b[i]+2
	i = espaco(b, i+1)
	if i < len(b) && b[i] == fim {
		return espaco(b, i+1) == len(b)
	}
	for i < len(b) {
		chave := ""
		if objeto {
			if b[i] != '"' {
				return false
			}
			f := fimTexto(b, i)
			if f < 0 {
				return false
			}
			chave = string(b[i+1 : f-1])
			if i = espaco(b, f); i >= len(b) || b[i] != ':' {
				return false
			}
			i = espaco(b, i+1)
		}
		f := FimValor(b, i)
		if f < 0 {
			return false
		}
		visita(chave, b[i:f])
		if i = espaco(b, f); i >= len(b) {
			return false
		}
		if b[i] == fim {
			return espaco(b, i+1) == len(b)
		}
		if b[i] != ',' {
			return false
		}
		i = espaco(b, i+1)
	}
	return false
}

func Texto(v []byte) string {
	if len(v) < 2 || v[0] != '"' {
		return ""
	}
	v = v[1 : len(v)-1]
	i := bytes.IndexByte(v, '\\')
	if i < 0 {
		return string(v)
	}
	s := make([]byte, 0, len(v))
	for {
		s = append(s, v[:i]...)
		if i+1 >= len(v) {
			return string(s)
		}
		c := v[i+1]
		v = v[i+2:]
		switch c {
		case 'n':
			s = append(s, '\n')
		case 't':
			s = append(s, '\t')
		case 'r':
			s = append(s, '\r')
		case 'b':
			s = append(s, '\b')
		case 'f':
			s = append(s, '\f')
		case 'u':
			r, ok := hex4(v)
			if !ok {
				s = utf8.AppendRune(s, utf8.RuneError)
				break
			}
			v = v[4:]
			if utf16.IsSurrogate(r) {
				r2, ok := rune(0), false
				if len(v) >= 6 && v[0] == '\\' && v[1] == 'u' {
					r2, ok = hex4(v[2:])
				}
				if d := utf16.DecodeRune(r, r2); ok && d != utf8.RuneError {
					r, v = d, v[6:]
				} else {
					r = utf8.RuneError
				}
			}
			s = utf8.AppendRune(s, r)
		default:
			s = append(s, c)
		}
		if i = bytes.IndexByte(v, '\\'); i < 0 {
			return string(append(s, v...))
		}
	}
}

func hex4(v []byte) (rune, bool) {
	if len(v) < 4 {
		return 0, false
	}
	n, err := strconv.ParseUint(string(v[:4]), 16, 32)
	return rune(n), err == nil
}

func Inteiro(v []byte) int64 {
	if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
		return max(n, 0)
	}
	return max(int64(Decimal(v)), 0)
}

func Decimal(v []byte) float64 {
	f, err := strconv.ParseFloat(string(v), 64)
	if err != nil {
		return 0
	}
	return f
}

func Verdade(v []byte) bool { return string(v) == "true" }
