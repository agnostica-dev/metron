// SPDX-License-Identifier: FSL-1.1-ALv2

// Package otel exporta o consumo no padrão GenAI do OpenTelemetry (decisão 12D), por OTLP/HTTP
// em JSON, para a ferramenta de monitoramento que a empresa escolher. Só números: nada de
// conversa, projeto, pasta ou nome de pessoa.
//
// O padrão GenAI ainda está em desenvolvimento no OpenTelemetry; os nomes seguem a versão 1.43.
package otel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"metron.agnostica.dev/nucleo"
)

// Config fica em otel.json, só legível pela pessoa: os cabeçalhos podem ter a chave da ferramenta.
type Config struct {
	Endereco   string            `json:"endereco"`
	Cabecalhos map[string]string `json:"cabecalhos,omitempty"`
	Ate        time.Time         `json:"enviado_ate,omitzero"` // última chamada já enviada
}

const arquivo = "otel.json"

// Limites das faixas recomendados pelo padrão para gen_ai.client.token.usage.
var faixas = []float64{1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216, 67108864}

func Ler(dir string) (*Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, arquivo))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s ilegível: %w", arquivo, err)
	}
	return &c, nil
}

func Gravar(dir string, c *Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, arquivo+".novo")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, arquivo))
}

func Desligar(dir string) error {
	err := os.Remove(filepath.Join(dir, arquivo))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ConferirEndereco aceita https, ou http só na própria máquina (um coletor local).
func ConferirEndereco(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("endereço inválido; exemplo: https://otlp.exemplo.com ou http://localhost:4318")
	}
	if u.Scheme == "http" {
		h := u.Hostname()
		if ip := net.ParseIP(h); !(h == "localhost" || ip != nil && ip.IsLoopback()) {
			return "", errors.New("http só é aceito para um coletor nesta máquina; use https")
		}
	} else if u.Scheme != "https" {
		return "", errors.New("use https://")
	}
	u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), "/v1/metrics")
	return u.String(), nil
}

func ConferirCabecalho(s string) (string, string, error) {
	k, v, ok := strings.Cut(s, "=")
	k, v = strings.TrimSpace(k), strings.TrimSpace(v)
	if !ok || k == "" || v == "" || strings.ContainsAny(k+v, "\r\n") || strings.ContainsAny(k, " :") {
		return "", "", errors.New("cabeçalho no formato Nome=valor, por exemplo Authorization=Bearer abc")
	}
	return k, v, nil
}

type atributo struct {
	Key   string         `json:"key"`
	Value map[string]any `json:"value"`
}

func txt(k, v string) atributo { return atributo{k, map[string]any{"stringValue": v}} }

func provedor(modelo, agente string) string {
	switch {
	case strings.HasPrefix(modelo, "claude"):
		return "anthropic"
	case strings.HasPrefix(modelo, "gpt") || strings.HasPrefix(modelo, "o1") || strings.HasPrefix(modelo, "o3") || strings.HasPrefix(modelo, "o4") || strings.HasPrefix(modelo, "codex"):
		return "openai"
	case agente == "Codex":
		return "openai"
	case agente == "Claude Code":
		return "anthropic"
	}
	return "outro"
}

type serie struct {
	agente, modelo, tipo string
	n                    int64
	soma                 float64
	min, max             float64
	contas               []int64
	usd                  float64
}

// Montar transforma as chamadas de (inicio, fim] em um pedido OTLP. Os valores são deltas:
// cada envio conta só o que veio depois do anterior.
func Montar(cs []nucleo.PedidoMedido, inicio, fim time.Time, versao string) ([]byte, int) {
	por := map[[3]string]*serie{}
	custo := map[[2]string]float64{}
	for _, c := range cs {
		for _, x := range []struct {
			tipo string
			v    int64
		}{{"input", c.Entrada}, {"output", c.Saida}} {
			k := [3]string{c.Agente, c.Modelo, x.tipo}
			s := por[k]
			if s == nil {
				s = &serie{agente: c.Agente, modelo: c.Modelo, tipo: x.tipo, min: float64(x.v), max: float64(x.v), contas: make([]int64, len(faixas)+1)}
				por[k] = s
			}
			v := float64(x.v)
			s.n++
			s.soma += v
			s.min, s.max = min(s.min, v), max(s.max, v)
			i := sort.SearchFloat64s(faixas, v) // faixa (limite anterior, limite]
			s.contas[i]++
		}
		custo[[2]string{c.Agente, c.Modelo}] += c.USD
	}
	ini, f := strconv.FormatInt(inicio.UnixNano(), 10), strconv.FormatInt(fim.UnixNano(), 10)
	var pontos []map[string]any
	ks := make([][3]string, 0, len(por))
	for k := range por {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return strings.Join(ks[i][:], "\x00") < strings.Join(ks[j][:], "\x00") })
	for _, k := range ks {
		s := por[k]
		contas := make([]string, len(s.contas))
		for i, n := range s.contas {
			contas[i] = strconv.FormatInt(n, 10)
		}
		pontos = append(pontos, map[string]any{
			"attributes":        []atributo{txt("gen_ai.operation.name", "chat"), txt("gen_ai.provider.name", provedor(s.modelo, s.agente)), txt("gen_ai.request.model", s.modelo), txt("gen_ai.token.type", s.tipo), txt("metron.agente", s.agente)},
			"startTimeUnixNano": ini, "timeUnixNano": f, "count": strconv.FormatInt(s.n, 10), "sum": s.soma, "min": s.min, "max": s.max,
			"bucketCounts": contas, "explicitBounds": faixas})
	}
	var custos []map[string]any
	cks := make([][2]string, 0, len(custo))
	for k := range custo {
		cks = append(cks, k)
	}
	sort.Slice(cks, func(i, j int) bool { return cks[i][0]+"\x00"+cks[i][1] < cks[j][0]+"\x00"+cks[j][1] })
	for _, k := range cks {
		custos = append(custos, map[string]any{"attributes": []atributo{txt("gen_ai.provider.name", provedor(k[1], k[0])), txt("gen_ai.request.model", k[1]), txt("metron.agente", k[0])},
			"startTimeUnixNano": ini, "timeUnixNano": f, "asDouble": custo[k]})
	}
	if len(pontos) == 0 {
		return nil, 0
	}
	corpo := map[string]any{"resourceMetrics": []any{map[string]any{
		"resource": map[string]any{"attributes": []atributo{txt("service.name", "metron"), txt("service.version", versao)}},
		"scopeMetrics": []any{map[string]any{"scope": map[string]any{"name": "metron.agnostica.dev", "version": versao},
			"metrics": []any{
				map[string]any{"name": "gen_ai.client.token.usage", "unit": "{token}", "description": "Tokens por pedido ao modelo, medidos nos registros do agente",
					"histogram": map[string]any{"aggregationTemporality": 1, "dataPoints": pontos}},
				map[string]any{"name": "metron.cost", "unit": "USD", "description": "Custo estimado pela tabela pública de preços",
					"sum": map[string]any{"aggregationTemporality": 1, "isMonotonic": true, "dataPoints": custos}},
			}}}}}}
	b, _ := json.Marshal(corpo)
	return b, len(cs)
}

// Enviar manda as chamadas novas e só avança a marca se o coletor aceitar.
func Enviar(ctx context.Context, dir string, m *nucleo.Medicao, agora time.Time, versao string) (int, error) {
	c, err := Ler(dir)
	if err != nil || c == nil {
		return 0, err
	}
	desde := c.Ate
	if desde.IsZero() || agora.Sub(desde) > 7*24*time.Hour {
		desde = agora.Add(-24 * time.Hour) // primeiro envio ou muito tempo parado: só o último dia
	}
	// Uma margem: o agente grava a resposta pouco depois do pedido.
	ate := agora.Add(-30 * time.Second)
	cs := m.PedidosMedidos(desde, ate)
	if len(cs) == 0 {
		return 0, nil
	}
	ultimo := cs[len(cs)-1].Quando
	corpo, n := Montar(cs, desde, ultimo, versao)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endereco+"/v1/metrics", bytes.NewReader(corpo))
	if err != nil {
		return 0, err
	}
	r.Header.Set("Content-Type", "application/json")
	for k, v := range c.Cabecalhos {
		r.Header.Set(k, v)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cli.Do(r)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		return 0, fmt.Errorf("o coletor respondeu %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	c.Ate = ultimo
	return n, Gravar(dir, c)
}
