// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"math"
	"math/rand"
	"testing"
)

func pontosAoAcaso(rng *rand.Rand, n int) (ps []ponto) {
	ctx := int64(20000)
	for range n {
		ctx += rng.Int63n(40000)
		g := &registro{ctx: ctx, pLeitura: .2, pSaida: 20, escrita: 8, fresco: 1000}
		if rng.Intn(6) == 0 {
			g.fresco = ctx // o cache expirou
		}
		ps = append(ps, ponto{g: g, seguro: rng.Intn(3) == 0, incerto: rng.Intn(3) == 0, fim: rng.Intn(3) == 0})
	}
	return ps
}

// O teto precisa ser igual ao melhor resultado de todas as combinações possíveis.
func TestTetoIgualAForcaBruta(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	achou := 0
	for k := range 300 {
		ps := pontosAoAcaso(rng, 1+rng.Intn(12))
		for q := SoSeguro; q < nMomentos; q++ {
			melhor := 0.0
			for mask := range 1 << len(ps) {
				var c cortada
				v, ok := 0.0, true
				for i := range ps {
					v += c.poupado(ps[i].g)
					if mask>>i&1 == 1 {
						var g float64
						ok = ok && ps[i].permite(q)
						c, g = c.dividir(ps[i].g, 20000, 8000, 0)
						v -= g
					}
				}
				if ok {
					melhor = max(melhor, v)
				}
			}
			v, n, _ := teto(ps, q, 20000, 8000, 0)
			if math.Abs(v-melhor) > 1e-9 || (n == 0) != (v == 0) {
				t.Fatalf("%d/%d: %v, força bruta %v", k, q, v, melhor)
			}
			if v > 0 {
				achou++
			}
		}
	}
	if achou < 200 {
		t.Fatalf("poucos casos com economia: %d", achou)
	}
}

func TestDiagnosticoCoerente(t *testing.T) {
	for _, evs := range [][]Evento{tarefa(Conclui, false), tarefa(Conclui, true), tarefa(Incerto, false), tarefa(NaoConclui, false), append(tarefa(Conclui, false), append([]Evento{usr(500)}, serie(80, 501, 416000, 1000)...)...)} {
		r := medir(t, evs)
		d, x := r.Divisao, r.Diagnostico
		if x.Regra[SoSeguro].Cortes != d.Cortes {
			t.Fatalf("divisões: %+v %+v", x, d)
		}
		igual(t, "regra", x.Regra[SoSeguro].Economia, d.Economia)
		igual(t, "regra com releitura", x.Regra[SoSeguro].EconomiaComRe, d.EconomiaComRe)
		for q := range x.Teto {
			if x.Teto[q].Economia < x.Regra[q].Economia-1e-9 || x.Teto[q].Economia > x.Teto[QualquerHora].Economia+1e-9 {
				t.Errorf("teto menor que a regra: %+v", x)
			}
		}
	}
}

// Conteúdo retirado que o cache já tinha perdido vale o preço de escrita.
func TestPoupadoQuandoOCacheExpira(t *testing.T) {
	c := cortada{corte: 100000, novo: 30000}
	g := registro{ctx: 150000, pLeitura: .2, escrita: 8}
	igual(t, "no cache", c.poupado(&g), .02)
	g.fresco = 150000
	igual(t, "expirado", c.poupado(&g), .8)
	g.fresco = 80000 // lidos 70 mil: 40 mil do retirado
	igual(t, "parte", c.poupado(&g), .008+.48)
}
