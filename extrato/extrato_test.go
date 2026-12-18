// SPDX-License-Identifier: FSL-1.1-ALv2

package extrato

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"metron.agnostica.dev/nucleo"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

type log map[string][]nucleo.Evento

func (log) Nome() string                    { return "falso" }
func (log) Fontes() ([]nucleo.Fonte, error) { return nil, nil }
func (l log) Ler(f nucleo.Fonte) (*nucleo.Leitura, error) {
	return &nucleo.Leitura{Fios: [][]nucleo.Evento{l[f.Conversa]},
		Custo: &nucleo.CustoDoAgente{PorModelo: map[string]nucleo.UsoDoAgente{"claude-opus-5-5": {USD: 100, Tokens: [5]int64{0, 5e6, 0, 0, 0}}}}}, nil
}
func em(h int) time.Time { return t0.Add(time.Duration(h) * time.Hour) }
func ped(id string, h int, w5, lei int64) nucleo.Evento {
	return nucleo.Evento{Tipo: nucleo.Chamada, Quando: em(h), Pedido: &nucleo.Pedido{ID: id, Modelo: "claude-opus-5-5", Quando: em(h), Saida: 10, Escrita5m: w5, Leitura: lei}}
}

// base: aviso seguido de resumo, com n pedidos depois, e uso em dias diferentes.
func base(n int) log {
	evs := []nucleo.Evento{ped("a", 0, 0, 400000), {Tipo: nucleo.Compactou, Quando: em(2)}, ped("b", 3, 30000, 0)}
	for i := range n {
		evs = append(evs, ped("c"+string(rune('a'+i)), 26+i, 1000, 30000))
	}
	return log{"x": evs}
}

func medir(t *testing.T, l log) *nucleo.Medicao {
	t.Helper()
	r, err := nucleo.CarregarRegras()
	if err != nil {
		t.Fatal(err)
	}
	var fs []nucleo.Fonte
	for k := range l {
		fs = append(fs, nucleo.Fonte{Projeto: "segredo", Conversa: k})
	}
	m := nucleo.Medir(l, fs, r, em(24*10), time.UTC)
	m.CreditarEconomia([]nucleo.AvisoEmitido{{Conversa: "x", Quando: em(1)}}, nil)
	return m
}

func reg(t *testing.T, x *Extrato, l log) *Estado {
	t.Helper()
	e, err := x.Registrar(medir(t, l), "teste", em(240))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestRegistrarSoONovo(t *testing.T) {
	x := &Extrato{t.TempDir()}
	e := reg(t, x, base(2))
	// chave + 1 economia + 2 dias + 1 auditoria
	if e.N != 5 || len(e.Creditos) != 1 || len(e.Dias) != 2 || len(e.Auditadas) != 1 {
		t.Fatalf("%+v", e)
	}
	if reg(t, x, base(2)).N != 5 {
		t.Fatal("gravou repetido")
	}
	e = reg(t, x, base(4)) // a economia e o dia cresceram
	if e.N != 7 && e.N != 8 {
		t.Fatal(e.N)
	}
	if c := e.Lista()[0]; c.Pedidos() != 5 {
		t.Fatalf("%+v", c)
	}
	n := e.N
	e = reg(t, x, log{"x": base(0)["x"][:1]}) // o log foi apagado quase todo
	if c := e.Lista()[0]; c.Pedidos() != 5 || len(e.Dias) != 2 || e.N > n+1 {
		t.Fatalf("log apagado reduziu o histórico: %+v", e)
	}
	g := medir(t, base(4)).Relatorio(0).Geral
	if d := e.Lista()[0].USD - g.Economia; d > 1e-9 || d < -1e-9 || e.Lista()[0].Tokens != g.TokEconomia {
		t.Fatal("o extrato não bate com o relatório")
	}
	b, _ := os.ReadFile(x.arq(nomeArquivo))
	if bytes.Contains(b, []byte("segredo")) {
		t.Fatal("nome de projeto no extrato")
	}
}

// Qualquer mudança em qualquer lugar do arquivo precisa ser percebida.
func TestAlteracaoSempreAparece(t *testing.T) {
	x := &Extrato{t.TempDir()}
	reg(t, x, base(2))
	orig, _ := os.ReadFile(x.arq(nomeArquivo))
	tenta := func(b []byte) error {
		if err := os.WriteFile(x.arq(nomeArquivo), b, 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := x.Ler()
		return err
	}
	for i := range orig[:len(orig)-1] { // o último byte é a quebra de linha
		b := slices.Clone(orig)
		b[i] ^= 1
		if tenta(b) == nil {
			// Só é aceitável se a mudança não alterar nenhum dado nem o conteúdo assinado.
			e, _, _ := x.Ler()
			y := &Extrato{t.TempDir()}
			os.WriteFile(y.arq(nomeArquivo), orig, 0o600)
			o, _, _ := y.Ler()
			if e.Ponta != o.Ponta || e.N != o.N {
				t.Fatalf("byte %d alterado sem aviso", i)
			}
		}
	}
	ls := bytes.SplitAfter(orig, []byte("\n"))
	if tenta(bytes.Join(append(slices.Clone(ls[:2]), ls[3:]...), nil)) == nil {
		t.Fatal("registro retirado sem aviso")
	}
	tr := slices.Clone(ls)
	tr[2], tr[3] = tr[3], tr[2]
	if tenta(bytes.Join(tr, nil)) == nil {
		t.Fatal("registros trocados sem aviso")
	}
	// Com a sequência quebrada, nada é gravado por cima.
	antes, _ := os.ReadFile(x.arq(nomeArquivo))
	if _, err := x.Registrar(medir(t, base(4)), "teste", em(240)); err == nil {
		t.Fatal("gravou sobre extrato alterado")
	}
	if d, _ := os.ReadFile(x.arq(nomeArquivo)); !bytes.Equal(antes, d) {
		t.Fatal("mexeu no arquivo alterado")
	}
}

func TestGravacaoInterrompida(t *testing.T) {
	x := &Extrato{t.TempDir()}
	reg(t, x, base(2))
	f, _ := os.OpenFile(x.arq(nomeArquivo), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"corpo":{"n":6,"ante`)
	f.Close()
	if e := reg(t, x, base(4)); e.N < 7 {
		t.Fatal(e.N)
	}
	if _, resto, err := x.Ler(); err != nil || resto != 0 {
		t.Fatal(resto, err)
	}
}

func TestGravacoesAoMesmoTempo(t *testing.T) {
	x := &Extrato{t.TempDir()}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := x.Registrar(medir(t, base(1+i%4)), "teste", em(240)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	e, resto, err := x.Ler()
	if err != nil || resto != 0 || e.Lista()[0].Pedidos() != 5 || e.Chaves != 1 {
		t.Fatal(e, resto, err)
	}
}

func TestConferir(t *testing.T) {
	x := &Extrato{t.TempDir()}
	reg(t, x, base(3))
	v, err := x.Conferir(medir(t, base(3)))
	if err != nil || len(v.Divergencia) != 0 || v.Economias != 1 || v.DiasLog != 2 || v.DiasSemLog != 0 {
		t.Fatalf("%+v %v", v, err)
	}
	if v, _ = x.Conferir(nil); len(v.Divergencia) != 0 || v.DiasSemLog != 2 {
		t.Fatalf("%+v", v)
	}
	l := base(3) // o log foi mexido, com a mesma quantidade de pedidos
	l["x"][0].Pedido.Leitura -= 1000
	if v, _ = x.Conferir(medir(t, l)); len(v.Divergencia) != 2 {
		t.Fatalf("%+v", v.Divergencia)
	}
	// Uma conta errada, mesmo assinada com a chave certa, aparece ao refazer.
	m := medir(t, base(3))
	m.Creditos()[0].USD += 1
	y := &Extrato{t.TempDir()}
	if _, err := y.Registrar(m, "teste", em(240)); err != nil {
		t.Fatal(err)
	}
	if v, _ = y.Conferir(nil); len(v.Divergencia) != 1 {
		t.Fatalf("%+v", v.Divergencia)
	}
}

func TestAuditoria(t *testing.T) {
	c := medir(t, base(1)).Relatorio(0).Conferencia
	// A leitura de cache do log não está no total cobrado: divergente.
	if c.Divergentes != 1 || c.Detalhe[0].Resultado != nucleo.TokensAMenos {
		t.Fatalf("%+v", c)
	}
	for _, q := range []struct {
		usd    float64
		busca  int64
		quer   string
		confer bool
	}{{10.08, 0, nucleo.Coerente, true}, {10.5, 0, nucleo.PrecoDivergente, true}, {10.5, 3, nucleo.Coerente, false}} {
		l := cobrado{log{"y": {ped("a", 0, 0, 400000)}}, nucleo.UsoDoAgente{USD: q.usd, Buscas: q.busca, Tokens: [5]int64{0, 5e5, 0, 0, 4e5}}}
		r, _ := nucleo.CarregarRegras()
		d := nucleo.Medir(l, []nucleo.Fonte{{Conversa: "y"}}, r, em(99), time.UTC).Relatorio(0).Conferencia.Detalhe[0]
		if d.Resultado != q.quer || d.PrecoConferido != q.confer {
			t.Errorf("%v: %+v", q, d)
		}
	}
}

// Preço por faixa: pequeno, dá para conferir; grande, vale o intervalo entre as duas faixas.
func TestAuditoriaComPrecoPorFaixa(t *testing.T) {
	r, _ := nucleo.CarregarRegras()
	for _, q := range []struct {
		ent  int64
		usd  float64
		quer string
	}{{50000, .005, nucleo.Coerente}, {50000, .025, nucleo.PrecoDivergente}, {1e6, .1, nucleo.Coerente}, {1e6, .3, nucleo.Coerente}, {1e6, .5, nucleo.Coerente}, {1e6, .6, nucleo.PrecoDivergente}, {1e6, .05, nucleo.PrecoDivergente}} {
		l := haiku{log{"y": {}}, nucleo.UsoDoAgente{USD: q.usd, Tokens: [5]int64{q.ent}}}
		l.log["y"] = []nucleo.Evento{{Tipo: nucleo.Chamada, Quando: em(0), Pedido: &nucleo.Pedido{ID: "a", Modelo: "claude-haiku-5-5", Quando: em(0)}}}
		d := nucleo.Medir(l, []nucleo.Fonte{{Conversa: "y"}}, r, em(99), time.UTC).Relatorio(0).Conferencia.Detalhe[0]
		if d.Resultado != q.quer || !d.PrecoConferido {
			t.Errorf("%v: %+v", q, d)
		}
	}
}

type haiku struct {
	log
	u nucleo.UsoDoAgente
}

func (c haiku) Ler(f nucleo.Fonte) (*nucleo.Leitura, error) {
	return &nucleo.Leitura{Fios: [][]nucleo.Evento{c.log[f.Conversa]}, Custo: &nucleo.CustoDoAgente{PorModelo: map[string]nucleo.UsoDoAgente{"claude-haiku-5-5": c.u}}}, nil
}

type cobrado struct {
	log
	u nucleo.UsoDoAgente
}

func (c cobrado) Ler(f nucleo.Fonte) (*nucleo.Leitura, error) {
	return &nucleo.Leitura{Fios: [][]nucleo.Evento{c.log[f.Conversa]}, Custo: &nucleo.CustoDoAgente{PorModelo: map[string]nucleo.UsoDoAgente{"claude-opus-5-5": c.u}}}, nil
}

// Prova real, do repositório do OpenTimestamps: bloco 912095 do Bitcoin.
const provaReal = "AE9wZW5UaW1lc3RhbXBzAABQcm9vZgC/ieLohOiSlAEIxwlyoSkItzwkB9nMaEK6KgIgOmkPMJDNKfMMRfDP2T3xYwIAAAACNTE71JgdZnkaPFuV+2vxQ/RN/h8czDvYS6kv5zdgPxYAAAAAAP3///83p2gTClYGpmscCXzWIlTMElmD4tqhQBvJkfaDaJ5FqgAAAAAA/f///wIAAAAAAAAAACJqIPAj0loAAAAAAAAWABRDl3KafBOqk0Nu+4ksMYw7bwcWvN3qDQAICPAgzzw8OIr2Yxk9/yM8NDxjG1U+0RCETQncte39In61nsMICPAg68bwcQyQUQuYasjGB5L14cxdsAlHObcQhzO+v21KsbAICPAgtSXmkM5drcxSKB30q55twcuWsqF60FwTs2dNDdqng3QICPAgW1UrDoX6DElEam+1/6yXVz128HRoO3G7A951S1qipisICPEgS2nFHl/N49NQXnQRigjfX3/+r9YvZF9h8QKkguioyWoICPEgX41KoznMZPU8VfQjJW42hNsiKGQE5c19DOXEq347QVUICPAgvfbt1B3tAU1H49b1Sm5efJhN/1wjPeBtIwBwzus+yYMICPEg5dqmZ9ra0Rl/rcx3LZmws2EOrLE6s0Ib2Ni/1iTuoKQICPEg+fFVnN/woD6FeYcCQVgwW0vdwZy8qt52reIkAFQPzVcICPAgyQWo6q3OzcusNtFzd/iavdL4Crc5g5peTAh89r7iD6oICPAghd3TGA2Nw0wmtfekeRXk/Lwir4LALaNzCP/8ni/PyOYICPAguDrO7lkYnyEN88VTqKWERnco4K6LCyphvjgDuItvMmQICAAFiJYNc9cZAQPf1Tc="

func TestProvaReal(t *testing.T) {
	b, _ := base64.StdEncoding.DecodeString(provaReal)
	h, _ := hex.DecodeString("c70972a12908b73c2407d9cc6842ba2a02203a690f3090cd29f30c45f0cfd93d")
	n, err := lerProva(b, h)
	if err != nil {
		t.Fatal(err)
	}
	bs := n.blocos()
	if len(bs) != 1 || bs[0].Altura != 912095 || hex.EncodeToString(bs[0].Raiz) != "ae390025e12b85acb0cf0472c8e42ad40f78a9c6c1d832198e98294199316193" {
		t.Fatalf("%+v", bs)
	}
	if d, err := escreverProva(n); err != nil || !bytes.Equal(d, b) {
		t.Fatal("a regravação não ficou idêntica", err)
	}
	for i := range b {
		c := slices.Clone(b)
		c[i] ^= 1
		if n, err := lerProva(c, h[:]); err == nil {
			if bs := n.blocos(); len(bs) == 1 && bs[0].Altura == 912095 && hex.EncodeToString(bs[0].Raiz) == "ae390025e12b85acb0cf0472c8e42ad40f78a9c6c1d832198e98294199316193" {
				t.Fatalf("byte %d alterado, e a prova ainda vale", i)
			}
		}
	}
}

func FuzzProva(f *testing.F) {
	b, _ := base64.StdEncoding.DecodeString(provaReal)
	h, _ := hex.DecodeString("c70972a12908b73c2407d9cc6842ba2a02203a690f3090cd29f30c45f0cfd93d")
	f.Add(b)
	f.Fuzz(func(t *testing.T, b []byte) {
		if n, err := lerProva(b, h[:]); err == nil {
			if _, err := escreverProva(n); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// falsa simula servidores de calendário e exploradores de blocos.
func falsa(t *testing.T) (r *Rede, recebido *[][]byte, pronto *bool) {
	recebido, pronto = &[][]byte{}, new(bool)
	var mu sync.Mutex
	raizes := map[string]string{}
	var u string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch p := q.URL.Path; {
		case strings.HasSuffix(p, "/digest"):
			c, _ := io.ReadAll(q.Body)
			*recebido = append(*recebido, c)
			var b bytes.Buffer
			b.Write([]byte{opJunta, 2, 'n', p[1], opSHA256, 0})
			b.Write(marcaPend)
			var d bytes.Buffer
			poeBytes(&d, []byte(u+p[:2]))
			poeBytes(&b, d.Bytes())
			w.Write(b.Bytes())
		case strings.Contains(p, "/timestamp/"):
			if !*pronto {
				w.WriteHeader(404)
				return
			}
			c, _ := hex.DecodeString(p[strings.LastIndex(p, "/")+1:])
			h := sha256.Sum256(append([]byte("z"), c...))
			slices.Reverse(h[:])
			alt := uint64(800000 + int(p[1]-'a')) // cada servidor usa o seu bloco
			raizes[strconv.FormatUint(alt, 10)] = hex.EncodeToString(h[:])
			b := bytes.NewBuffer([]byte{opAntes, 1, 'z', opSHA256, 0})
			b.Write(marcaBTC)
			var d bytes.Buffer
			poeUint(&d, alt)
			poeBytes(b, d.Bytes())
			w.Write(b.Bytes())
		case strings.Contains(p, "/block-height/"):
			w.Write([]byte(strings.Repeat("0", 58) + p[strings.LastIndex(p, "/")+1:]))
		case strings.Contains(p, "/block/"):
			alt := p[len(p)-6:]
			n, _ := strconv.Atoi(alt)
			json.NewEncoder(w).Encode(map[string]any{"merkle_root": raizes[alt], "height": n, "timestamp": t0.Unix()})
		}
	}))
	t.Cleanup(s.Close)
	u = s.URL
	return &Rede{Agregadores: []string{u + "/a", u + "/b"}, Calendarios: regexp.MustCompile("^" + regexp.QuoteMeta(u) + "/[ab]$"),
		Exploradores: []string{u + "/e1", u + "/e2"}, Cliente: s.Client()}, recebido, pronto
}

func TestSelo(t *testing.T) {
	x, ctx := &Extrato{t.TempDir()}, context.Background()
	e := reg(t, x, base(2))
	r, recebido, pronto := falsa(t)
	agora := time.Now()
	if novo, _, err := x.Selar(ctx, r, agora, false); !novo || err != nil {
		t.Fatal(novo, err)
	}
	// O servidor não pode receber a impressão digital do extrato nem a do arquivo.
	ponta, _ := hex.DecodeString(e.Ponta)
	arq := sha256.Sum256([]byte(e.Ponta + "\n"))
	for _, c := range *recebido {
		if len(c) != 32 || bytes.Equal(c, ponta) || bytes.Equal(c, arq[:]) {
			t.Fatal("enviou o que não devia")
		}
	}
	if novo, _, _ := x.Selar(ctx, r, agora.Add(48*time.Hour), false); novo {
		t.Fatal("selou sem registro novo")
	}
	e = reg(t, x, base(4))
	if novo, _, _ := x.Selar(ctx, r, agora.Add(time.Hour), false); novo {
		t.Fatal("selou duas vezes no mesmo dia")
	}
	if s := x.ConferirSelos(ctx, e, r); len(s) != 1 || s[0].Ruim || s[0].Altura != 0 || s[0].N != 5 {
		t.Fatalf("%+v", s)
	}
	if d := os.Getenv("SELO_PARA_OTS"); d != "" { // conferido também pela ferramenta oficial
		for _, s := range x.selos() {
			a, _ := os.ReadFile(s)
			b, _ := os.ReadFile(strings.TrimSuffix(s, ".ots"))
			os.WriteFile(filepath.Join(d, "pendente.txt.ots"), a, 0o600)
			os.WriteFile(filepath.Join(d, "pendente.txt"), b, 0o600)
		}
	}
	*pronto = true
	if _, c, err := x.Selar(ctx, r, agora.Add(time.Hour), false); c != 1 || err != nil {
		t.Fatal(c, err)
	}
	s := x.ConferirSelos(ctx, e, r)
	if len(s) != 1 || s[0].Estado != "conferido" || !s[0].Data.Equal(t0) || s[0].Altura != 800000 {
		t.Fatalf("%+v", s)
	}
	if d := os.Getenv("SELO_PARA_OTS"); d != "" {
		a, _ := os.ReadFile(x.selos()[0])
		b, _ := os.ReadFile(strings.TrimSuffix(x.selos()[0], ".ots"))
		os.WriteFile(filepath.Join(d, "completo.txt.ots"), a, 0o600)
		os.WriteFile(filepath.Join(d, "completo.txt"), b, 0o600)
	}
	// O dono refaz o extrato inteiro com a chave dele: a sequência fecha, mas o selo denuncia.
	os.Remove(x.arq(nomeArquivo))
	e = reg(t, x, base(4))
	if s := x.ConferirSelos(ctx, e, r); !s[0].Ruim {
		t.Fatalf("extrato refeito passou: %+v", s)
	}
}

func TestSeloSemInternet(t *testing.T) {
	x := &Extrato{t.TempDir()}
	reg(t, x, base(1))
	r, _, _ := falsa(t)
	r.Agregadores = []string{"http://127.0.0.1:1", r.Agregadores[0]} // só um responde
	if novo, _, err := x.Selar(context.Background(), r, time.Now(), true); novo || err == nil || len(x.selos()) != 0 {
		t.Fatal(novo, err)
	}
}

func TestCalendarioDesconhecidoNaoEConsultado(t *testing.T) {
	c := RedePadrao().Calendarios
	for u, quer := range map[string]bool{"https://alice.btc.calendar.opentimestamps.org": true, "https://finney.calendar.eternitywall.com": true,
		"http://alice.btc.calendar.opentimestamps.org": false, "https://mau.com/x.calendar.opentimestamps.org": false, "https://calendar.opentimestamps.org.mau.com": false} {
		if c.MatchString(u) != quer {
			t.Error(u)
		}
	}
}

func TestSelarArquivo(t *testing.T) {
	ctx, f := context.Background(), filepath.Join(t.TempDir(), "evidências 1.html")
	r, recebido, pronto := falsa(t)
	if _, _, err := SelarArquivo(ctx, r, f); err == nil {
		t.Fatal("selou arquivo que não existe")
	}
	os.WriteFile(f, []byte("dados"), 0o600)
	ruim := *r
	ruim.Agregadores = []string{"http://127.0.0.1:1"}
	if _, _, err := SelarArquivo(ctx, &ruim, f); err == nil {
		t.Fatal("selou sem internet")
	} else if _, err := os.Stat(f + ".ots"); err == nil {
		t.Fatal("deixou selo pela metade")
	}
	if s, novo, err := SelarArquivo(ctx, r, f); !novo || err != nil || s.Altura != 0 {
		t.Fatal(s, novo, err)
	}
	h := sha256.Sum256([]byte("dados"))
	for _, c := range *recebido {
		if len(c) != 32 || bytes.Equal(c, h[:]) {
			t.Fatal("enviou o que não devia")
		}
	}
	if s, novo, err := SelarArquivo(ctx, r, f); novo || err != nil || s.Estado != "aguardando um bloco do Bitcoin" {
		t.Fatal(s, novo, err)
	}
	*pronto = true
	if s, novo, err := SelarArquivo(ctx, r, f); novo || err != nil || s.Estado != "conferido" || !s.Data.Equal(t0) {
		t.Fatal(s, novo, err)
	}
	b, _ := os.ReadFile(f + ".ots")
	os.WriteFile(f, []byte("dadoz"), 0o600)
	if _, _, err := SelarArquivo(ctx, r, f); err == nil || !strings.Contains(err.Error(), "mudou") {
		t.Fatal("arquivo alterado passou", err)
	}
	if c, _ := os.ReadFile(f + ".ots"); !bytes.Equal(b, c) {
		t.Fatal("mexeu no selo de arquivo alterado")
	}
}
