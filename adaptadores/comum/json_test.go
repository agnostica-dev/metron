// SPDX-License-Identifier: FSL-1.1-ALv2

package comum

import (
	"encoding/json"
	"testing"
)

// O leitor próprio precisa entender todo JSON válido como a biblioteca padrão.
func FuzzIgualABibliotecaPadrao(f *testing.F) {
	for _, s := range []string{`{"a":"x\n\"\\ç😀\ud83d","b":[1,{"c":null}],"d":-1.5e3}`, `{}`, `{"a":"\\\\"}`, `{"a":{"}":"]"}}`, ` { "a" : true , "b" : [ ] } `, `{"a":"`, `{"a":1}x`, `{"a":1e999}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		var m map[string]json.RawMessage
		if !json.Valid([]byte(s)) || json.Unmarshal([]byte(s), &m) != nil || m == nil {
			Percorrer([]byte(s), func(_ string, v []byte) { Texto(v); Inteiro(v) }) // não pode travar
			return
		}
		meu := map[string]string{}
		if !Percorrer([]byte(s), func(k string, v []byte) { meu[string([]rune(Texto([]byte(`"`+k+`"`))))] = string(v) }) {
			t.Fatalf("rejeitou JSON válido: %q", s)
		}
		for k, v := range m {
			if meu[k] != string(v) {
				t.Fatalf("%q: %q, esperado %q", k, meu[k], v)
			}
			var x string
			if v[0] == '"' && json.Unmarshal(v, &x) == nil && x != string([]rune(Texto(v))) {
				t.Fatalf("texto %q, esperado %q", Texto(v), x)
			}
		}
	})
}
