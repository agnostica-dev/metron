// SPDX-License-Identifier: FSL-1.1-ALv2

package otel

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"metron.agnostica.dev/nucleo"
)

func TestEndereco(t *testing.T) {
	ok := map[string]string{"https://otlp.exemplo.com": "https://otlp.exemplo.com", "https://x.com/v1/metrics": "https://x.com", "http://localhost:4318/": "http://localhost:4318", "http://127.0.0.1:4318": "http://127.0.0.1:4318"}
	for e, s := range ok {
		if g, err := ConferirEndereco(e); err != nil || g != s {
			t.Errorf("%s: %q %v", e, g, err)
		}
	}
	for _, e := range []string{"http://coletor.empresa.com", "ftp://x", "https://u:s@x.com", "https://x.com?k=1", "x.com", ""} {
		if _, err := ConferirEndereco(e); err == nil {
			t.Errorf("%s aceito", e)
		}
	}
	if _, _, err := ConferirCabecalho("Authorization=Bearer abc"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"semigual", "=x", "A B=c", "X=a\nb"} {
		if _, _, err := ConferirCabecalho(c); err == nil {
			t.Errorf("%q aceito", c)
		}
	}
}

func TestMontar(t *testing.T) {
	t0 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	cs := []nucleo.PedidoMedido{
		{Quando: t0, Agente: "Claude Code", Modelo: "claude-opus-5-5", Entrada: 300000, Saida: 50, USD: 0.07},
		{Quando: t0.Add(time.Minute), Agente: "Claude Code", Modelo: "claude-opus-5-5", Entrada: 4, Saida: 1, USD: 0.01},
		{Quando: t0.Add(2 * time.Minute), Agente: "Codex", Modelo: "outro", Entrada: 10, Saida: 2, USD: 0},
	}
	b, n := Montar(cs, t0.Add(-time.Hour), t0.Add(2*time.Minute), "0.12.0")
	if n != 3 {
		t.Fatal(n)
	}
	var r struct {
		ResourceMetrics []struct {
			ScopeMetrics []struct {
				Metrics []struct {
					Name      string
					Histogram struct {
						AggregationTemporality int
						DataPoints             []struct {
							Attributes []struct {
								Key   string
								Value struct{ StringValue string }
							}
							Count        string
							Sum          float64
							BucketCounts []string
						}
					}
					Sum struct {
						DataPoints []struct{ AsDouble float64 }
					}
				}
			}
		}
	}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	ms := r.ResourceMetrics[0].ScopeMetrics[0].Metrics
	h := ms[0].Histogram
	if ms[0].Name != "gen_ai.client.token.usage" || h.AggregationTemporality != 1 || len(h.DataPoints) != 4 {
		t.Fatalf("%+v", ms[0])
	}
	p := h.DataPoints[0] // Claude Code, opus, input
	at := map[string]string{}
	for _, a := range p.Attributes {
		at[a.Key] = a.Value.StringValue
	}
	if at["gen_ai.provider.name"] != "anthropic" || at["gen_ai.token.type"] != "input" || p.Count != "2" || p.Sum != 300004 || p.BucketCounts[1] != "1" || p.BucketCounts[10] != "1" {
		t.Fatalf("%+v %v", p, at)
	}
	if ms[1].Name != "metron.cost" || len(ms[1].Sum.DataPoints) != 2 {
		t.Fatalf("%+v", ms[1])
	}
	if b, _ := Montar(nil, t0, t0, "x"); b != nil {
		t.Fatal("sem pedidos não envia")
	}
	for _, proibido := range []string{"projeto", "conversa", "pasta", "/home"} {
		if strings.Contains(string(b), proibido) {
			t.Fatal("dado proibido no envio:", proibido)
		}
	}
}
