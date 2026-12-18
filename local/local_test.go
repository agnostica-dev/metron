// SPDX-License-Identifier: FSL-1.1-ALv2

package local

import (
	"sync"
	"testing"
	"time"
)

func TestEventosParalelosNaoSeMisturam(t *testing.T) {
	p := &Pasta{t.TempDir()}
	var g sync.WaitGroup
	for range 200 {
		g.Add(1)
		go func() {
			defer g.Done()
			if err := p.Gravar(Evento{Tipo: Aviso, Quando: time.Now(), Conversa: "c"}); err != nil {
				t.Error(err)
			}
		}()
	}
	g.Wait()
	es, q, err := p.Eventos()
	if len(es) != 200 || q != 0 || err != nil {
		t.Fatal(len(es), q, err)
	}
}

func TestSituacao(t *testing.T) {
	a, b := time.Unix(1, 0), time.Unix(2, 0)
	if s := SituacaoDe(nil); !s.Ligado {
		t.Error("deveria começar ligado")
	}
	if s := SituacaoDe([]Evento{{Tipo: Aviso, Quando: a}, {Tipo: Desligado, Quando: b, Motivo: "x"}}); s.Ligado || s.Motivo != "x" {
		t.Error(s)
	}
	if s := SituacaoDe([]Evento{{Tipo: Desligado, Quando: a}, {Tipo: Ligado, Quando: b}}); !s.Ligado || !s.Desde.Equal(b) {
		t.Error(s)
	}
}
