// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"strings"
	"testing"
	"time"
)

// A tabela de preços é aberta (decisão 43K): todo preço precisa dizer de onde veio e quando.
func TestFontesDosPrecos(t *testing.T) {
	r, err := CarregarRegras()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Fontes) == 0 {
		t.Fatal("sem fontes")
	}
	for n, f := range r.Fontes {
		if !strings.HasPrefix(f.Endereco, "https://") {
			t.Errorf("fonte %s sem endereço https", n)
		}
		if _, err := time.Parse(time.DateOnly, f.Em); err != nil {
			t.Errorf("fonte %s sem data de consulta: %v", n, err)
		}
	}
	for m, p := range r.Modelos {
		if _, ok := r.Fontes[p.Fonte]; !ok {
			t.Errorf("%s: fonte %q não está em fontes", m, p.Fonte)
		}
		if p.Entrada <= 0 || p.Saida <= 0 || p.Leitura <= 0 || p.Escrita5m <= 0 || p.Escrita1h <= 0 {
			t.Errorf("%s: preço zerado ou negativo", m)
		}
		if p.Leitura > p.Entrada || p.Escrita5m < p.Entrada {
			t.Errorf("%s: leitura de cache acima da entrada, ou escrita abaixo", m)
		}
	}
}
