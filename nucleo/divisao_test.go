// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import "testing"

func serie(n, de int, ini, cresce int64) (evs []Evento) {
	for i := range n {
		evs = append(evs, ped(string(rune('A'+de/1000))+string(rune(1000+de+i)), de+i, 0, 0, 0, 0, ini+cresce*int64(i)))
	}
	return evs
}

func feito(id string, s int, c Conclusao, erro bool) []Evento {
	// O teste roda dentro do último pedido da série anterior.
	return []Evento{{Tipo: Resultado, FerramentaID: id, Quando: em(s), Erro: erro, Tokens: 1}}
}

func tarefa(c Conclusao, erro bool) []Evento {
	a := serie(100, 1, 20000, 4000) // termina em 416 mil
	a[99].Pedido.Ferramentas = []Ferramenta{{ID: "t", Hash: Hash{9}, Conclui: c}}
	evs := append([]Evento{usr(0)}, a...)
	evs = append(evs, feito("t", 101, c, erro)...)
	return append(evs, serie(100, 200, 416000, 0)...)
}

func TestDivisaoContaFeitaAMao(t *testing.T) {
	d := medir(t, tarefa(Conclui, false)).Divisao
	if d.Grandes != 1 || d.Divididas != 1 || d.Cortes != 1 || d.SemMomento != 0 {
		t.Fatalf("%+v", d)
	}
	// Corte: 416k - (20k + 8k) = 388k, por 100 pedidos a 0,2.
	// Gasto: 416k*0,2 + 8k*20 + 28k*5 (escrita de 5 min).
	igual(t, "sem releitura", d.Economia, 7.76-(.0832+.16+.14))
	// Com 25% relido: corte 291k; mais 97k escritos de novo.
	igual(t, "com releitura", d.EconomiaComRe, 5.82-(.0832+.16+.625))
}

func TestDivisaoNuncaEmMomentoInseguro(t *testing.T) {
	for n, evs := range map[string][]Evento{"teste falhou": tarefa(Conclui, true), "resultado escondido": tarefa(Incerto, false), "comando comum": tarefa(NaoConclui, false)} {
		d := medir(t, evs).Divisao
		if d.Cortes != 0 || d.Economia != 0 || d.SemMomento != 1 || (d.SoIncerto == 1) != (n == "resultado escondido") {
			t.Errorf("%s: %+v", n, d)
		}
	}
}

func TestTarefaPequenaNaoEGrande(t *testing.T) {
	evs := append([]Evento{usr(0)}, serie(30, 1, 20000, 1000)...)
	if d := medir(t, evs).Divisao; d.Grandes != 0 {
		t.Errorf("%+v", d)
	}
}

// Dividir no fim só gera gasto: o prejuízo precisa aparecer.
func TestDivisaoQueNaoSePagaEPrejuizo(t *testing.T) {
	evs := tarefa(Conclui, false)[:102]
	if d := medir(t, evs).Divisao; d.Cortes != 1 || d.Economia >= 0 {
		t.Errorf("%+v", d)
	}
}
