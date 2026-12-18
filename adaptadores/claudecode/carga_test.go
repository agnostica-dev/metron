// SPDX-License-Identifier: FSL-1.1-ALv2

package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"metron.agnostica.dev/nucleo"
)

func BenchmarkLer(b *testing.B) {
	r, err := nucleo.CarregarRegras()
	if err != nil {
		b.Fatal(err)
	}
	p := filepath.Join(b.TempDir(), "a.jsonl")
	var s strings.Builder
	for i := range 2000 {
		c, _ := json.Marshal(strings.Repeat("linha ç igual\n", 900) + strings.Repeat("x", 12000))
		fmt.Fprintf(&s, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"c%d","content":%s}]}}`+"\n", i, c)
	}
	if err := os.WriteFile(p, []byte(s.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(s.Len()))
	a := &Adaptador{Regras: r}
	for b.Loop() {
		if _, err := a.Ler(nucleo.Fonte{Caminho: p}); err != nil {
			b.Fatal(err)
		}
	}
}
