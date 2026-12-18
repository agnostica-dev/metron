// SPDX-License-Identifier: FSL-1.1-ALv2

package extrato

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Selo de data na blockchain do Bitcoin, no formato aberto OpenTimestamps (decisão 23B).
// Só uma impressão digital embaralhada sai da máquina, e só com o selo ligado.

var (
	magica    = []byte("\x00OpenTimestamps\x00\x00Proof\x00\xbf\x89\xe2\xe8\x84\xe8\x92\x94\x01")
	marcaBTC  = []byte{0x05, 0x88, 0x96, 0x0d, 0x73, 0xd7, 0x19, 0x01}
	marcaPend = []byte{0x83, 0xdf, 0xe3, 0x0d, 0x2e, 0xf9, 0x0c, 0x8e}
)

const (
	opSHA256  = 0x08
	opJunta   = 0xf0 // acrescenta no fim
	opAntes   = 0xf1 // acrescenta no começo
	maxSelo   = 10000
	profundo  = 256
	maxProva  = 1 << 20
	maxOpArg  = 4096
	maxAtesta = 8192
)

// no é um ponto da prova: a mensagem, o que a atesta e as operações seguintes.
type no struct {
	msg     []byte
	atestas []atesta
	ramos   []ramo
}
type atesta struct{ marca, dados []byte }
type ramo struct {
	op  byte
	arg []byte
	no  *no
}

type leitorBin struct{ b []byte }

var errProva = errors.New("prova ilegível")

func (l *leitorBin) byte() (byte, error) {
	if len(l.b) == 0 {
		return 0, errProva
	}
	c := l.b[0]
	l.b = l.b[1:]
	return c, nil
}
func (l *leitorBin) uint() (v uint64, err error) {
	for s := 0; s < 63; s += 7 {
		c, err := l.byte()
		if err != nil {
			return 0, err
		}
		v |= uint64(c&0x7f) << s
		if c < 0x80 {
			return v, nil
		}
	}
	return 0, errProva
}
func (l *leitorBin) bytes(maximo int) ([]byte, error) {
	n, err := l.uint()
	if err != nil || n > uint64(maximo) || n > uint64(len(l.b)) {
		return nil, errProva
	}
	b := l.b[:n]
	l.b = l.b[n:]
	return b, nil
}
func poeUint(b *bytes.Buffer, v uint64) {
	for ; v >= 0x80; v >>= 7 {
		b.WriteByte(byte(v) | 0x80)
	}
	b.WriteByte(byte(v))
}
func poeBytes(b *bytes.Buffer, v []byte) { poeUint(b, uint64(len(v))); b.Write(v) }

func aplicar(op byte, arg, msg []byte) ([]byte, error) {
	switch op {
	case opSHA256:
		s := sha256.Sum256(msg)
		return s[:], nil
	case opJunta:
		return slices.Concat(msg, arg), nil
	case opAntes:
		return slices.Concat(arg, msg), nil
	}
	return nil, fmt.Errorf("prova com operação não aceita: %#x", op)
}

func lerNo(l *leitorBin, msg []byte, nivel int) (*no, error) {
	if nivel > profundo || len(msg) > maxOpArg {
		return nil, errProva
	}
	n := &no{msg: msg}
	for {
		t, err := l.byte()
		if err != nil {
			return nil, err
		}
		mais := t == 0xff
		if mais {
			if t, err = l.byte(); err != nil {
				return nil, err
			}
		}
		if t == 0 {
			if len(l.b) < 8 {
				return nil, errProva
			}
			m := l.b[:8]
			l.b = l.b[8:]
			d, err := l.bytes(maxAtesta)
			if err != nil {
				return nil, err
			}
			n.atestas = append(n.atestas, atesta{m, d})
		} else {
			var arg []byte
			if t == opJunta || t == opAntes {
				if arg, err = l.bytes(maxOpArg); err != nil {
					return nil, err
				}
			}
			r, err := aplicar(t, arg, msg)
			if err != nil {
				return nil, err
			}
			f, err := lerNo(l, r, nivel+1)
			if err != nil {
				return nil, err
			}
			n.ramos = append(n.ramos, ramo{t, arg, f})
		}
		if !mais {
			return n, nil
		}
	}
}

func (n *no) gravar(b *bytes.Buffer) error {
	total := len(n.atestas) + len(n.ramos)
	if total == 0 {
		return errProva
	}
	i := 0
	antes := func() {
		if i++; i < total {
			b.WriteByte(0xff)
		}
	}
	// A ferramenta oficial espera os itens em ordem.
	sort.SliceStable(n.atestas, func(x, y int) bool {
		return bytes.Compare(slices.Concat(n.atestas[x].marca, n.atestas[x].dados), slices.Concat(n.atestas[y].marca, n.atestas[y].dados)) < 0
	})
	for _, a := range n.atestas {
		antes()
		b.WriteByte(0)
		b.Write(a.marca)
		poeBytes(b, a.dados)
	}
	sort.SliceStable(n.ramos, func(x, y int) bool {
		if n.ramos[x].op != n.ramos[y].op {
			return n.ramos[x].op < n.ramos[y].op
		}
		return bytes.Compare(n.ramos[x].arg, n.ramos[y].arg) < 0
	})
	for _, r := range n.ramos {
		antes()
		b.WriteByte(r.op)
		if r.op == opJunta || r.op == opAntes {
			poeBytes(b, r.arg)
		}
		if err := r.no.gravar(b); err != nil {
			return err
		}
	}
	return nil
}

// unir junta o que outro servidor respondeu para a mesma mensagem.
func (n *no) unir(o *no) {
	for _, a := range o.atestas {
		if !slices.ContainsFunc(n.atestas, func(b atesta) bool { return bytes.Equal(a.marca, b.marca) && bytes.Equal(a.dados, b.dados) }) {
			n.atestas = append(n.atestas, a)
		}
	}
	for _, r := range o.ramos {
		if i := slices.IndexFunc(n.ramos, func(b ramo) bool { return r.op == b.op && bytes.Equal(r.arg, b.arg) }); i >= 0 {
			n.ramos[i].no.unir(r.no)
		} else {
			n.ramos = append(n.ramos, r)
		}
	}
}

func (n *no) percorrer(f func(*no)) {
	f(n)
	for _, r := range n.ramos {
		r.no.percorrer(f)
	}
}

func lerProva(b, resumo []byte) (*no, error) {
	if len(b) > maxProva || !bytes.HasPrefix(b, magica) {
		return nil, errProva
	}
	l := &leitorBin{b[len(magica):]}
	if op, err := l.byte(); err != nil || op != opSHA256 || len(l.b) < 32 {
		return nil, errProva
	}
	if !bytes.Equal(l.b[:32], resumo) {
		return nil, errors.New("a prova é de outro conteúdo")
	}
	l.b = l.b[32:]
	n, err := lerNo(l, resumo, 0)
	if err == nil && len(l.b) > 0 {
		err = errProva
	}
	return n, err
}

func escreverProva(n *no) ([]byte, error) {
	b := bytes.NewBuffer(slices.Clone(magica))
	b.WriteByte(opSHA256)
	b.Write(n.msg)
	err := n.gravar(b)
	return b.Bytes(), err
}

// bloco é um ponto da prova que precisa ser igual à raiz de um bloco do Bitcoin.
type bloco struct {
	Altura uint64
	Raiz   []byte
}

func (n *no) blocos() (bs []bloco) {
	n.percorrer(func(x *no) {
		for _, a := range x.atestas {
			if bytes.Equal(a.marca, marcaBTC) && len(x.msg) == 32 {
				l := &leitorBin{a.dados}
				if h, err := l.uint(); err == nil && len(l.b) == 0 {
					bs = append(bs, bloco{h, x.msg})
				}
			}
		}
	})
	sort.Slice(bs, func(a, b int) bool { return bs[a].Altura < bs[b].Altura })
	return bs
}

// Rede reúne os endereços usados. Os testes trocam por servidores locais.
type Rede struct {
	Agregadores  []string
	Calendarios  *regexp.Regexp // só estes podem completar uma prova
	Exploradores []string       // consultados só ao conferir
	Cliente      *http.Client
}

// RedePadrao usa os servidores públicos do projeto OpenTimestamps.
func RedePadrao() *Rede {
	return &Rede{
		Agregadores: []string{"https://a.pool.opentimestamps.org", "https://b.pool.opentimestamps.org",
			"https://a.pool.eternitywall.com", "https://ots.btc.catallaxy.com"},
		Calendarios:  regexp.MustCompile(`^https://[a-z0-9.-]+\.calendar\.(opentimestamps\.org|eternitywall\.com|catallaxy\.com)$`),
		Exploradores: []string{"https://blockstream.info/api", "https://mempool.space/api"},
		Cliente: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 3 || r.URL.Scheme != "https" || r.URL.Host != via[0].URL.Host {
				return errors.New("redirecionamento recusado")
			}
			return nil
		}},
	}
}

func (r *Rede) pedir(ctx context.Context, metodo, endereco string, corpo []byte) ([]byte, int, error) {
	q, err := http.NewRequestWithContext(ctx, metodo, endereco, bytes.NewReader(corpo))
	if err != nil {
		return nil, 0, err
	}
	q.Header.Set("Accept", "application/vnd.opentimestamps.v1")
	q.Header.Set("User-Agent", "metron")
	if corpo != nil {
		q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	p, err := r.Cliente.Do(q)
	if err != nil {
		return nil, 0, err
	}
	defer p.Body.Close()
	b, err := io.ReadAll(io.LimitReader(p.Body, maxSelo+1))
	if err == nil && len(b) > maxSelo {
		err = errors.New("resposta grande demais")
	}
	return b, p.StatusCode, err
}

// carimbar pede o selo a todos os servidores; bastam dois.
func (r *Rede) carimbar(ctx context.Context, resumo []byte) (*no, error) {
	sal := make([]byte, 16)
	if _, err := rand.Read(sal); err != nil {
		return nil, err
	}
	meio := slices.Concat(resumo, sal)
	s := sha256.Sum256(meio) // o servidor só vê isto
	raiz := &no{msg: s[:]}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var erros []error
	n := 0
	for _, a := range r.Agregadores {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, st, err := r.pedir(ctx, "POST", a+"/digest", s[:])
			if err == nil && st != 200 {
				err = fmt.Errorf("resposta %d", st)
			}
			var x *no
			if err == nil {
				l := &leitorBin{b}
				if x, err = lerNo(l, s[:], 0); err == nil && len(l.b) > 0 {
					err = errProva
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				erros = append(erros, fmt.Errorf("%s: %w", a, err))
				return
			}
			raiz.unir(x)
			n++
		}()
	}
	wg.Wait()
	if n < 2 {
		return nil, fmt.Errorf("menos de dois servidores responderam: %w", errors.Join(erros...))
	}
	return &no{msg: resumo, ramos: []ramo{{opJunta, sal, &no{msg: meio, ramos: []ramo{{opSHA256, nil, raiz}}}}}}, nil
}

// completar troca promessas de servidores pelo caminho até o bloco do Bitcoin.
func (r *Rede) completar(ctx context.Context, n *no) (mudou bool) {
	var pend []*no
	n.percorrer(func(x *no) {
		if len(x.atestas) > 0 {
			pend = append(pend, x)
		}
	})
	for _, x := range pend {
		for _, a := range slices.Clone(x.atestas) {
			if !bytes.Equal(a.marca, marcaPend) {
				continue
			}
			l := &leitorBin{a.dados}
			u, err := l.bytes(1000)
			if err != nil || !r.Calendarios.MatchString(strings.TrimSuffix(string(u), "/")) {
				continue
			}
			b, st, err := r.pedir(ctx, "GET", strings.TrimSuffix(string(u), "/")+"/timestamp/"+hex.EncodeToString(x.msg), nil)
			if err != nil || st != 200 {
				continue // ainda sem bloco, ou servidor fora do ar: tenta na próxima
			}
			l = &leitorBin{b}
			y, err := lerNo(l, x.msg, 0)
			if err != nil || len(l.b) > 0 || len(y.blocos()) == 0 {
				continue
			}
			x.unir(y)
			mudou = true
		}
	}
	return mudou
}

// raizDoBloco pergunta a raiz e a data do bloco. Todos os exploradores precisam concordar.
func (r *Rede) raizDoBloco(ctx context.Context, altura uint64) (raiz string, quando time.Time, err error) {
	for _, e := range r.Exploradores {
		h, st, err := r.pedir(ctx, "GET", e+"/block-height/"+strconv.FormatUint(altura, 10), nil)
		if err != nil || st != 200 || !regexp.MustCompile(`^[0-9a-f]{64}$`).Match(bytes.TrimSpace(h)) {
			return "", quando, fmt.Errorf("%s não respondeu sobre o bloco %d", e, altura)
		}
		b, st, err := r.pedir(ctx, "GET", e+"/block/"+url.PathEscape(string(bytes.TrimSpace(h))), nil)
		var x struct {
			Raiz   string `json:"merkle_root"`
			Altura uint64 `json:"height"`
			Quando int64  `json:"timestamp"`
		}
		if err != nil || st != 200 || json.Unmarshal(b, &x) != nil || x.Altura != altura || x.Raiz == "" {
			return "", quando, fmt.Errorf("%s não respondeu sobre o bloco %d", e, altura)
		}
		if raiz != "" && raiz != x.Raiz {
			return "", quando, fmt.Errorf("os exploradores discordam sobre o bloco %d", altura)
		}
		raiz, quando = x.Raiz, time.Unix(x.Quando, 0)
	}
	if raiz == "" {
		return "", quando, errors.New("nenhum explorador configurado")
	}
	return raiz, quando, nil
}

// Selo é uma data de registro externa do extrato.
type Selo struct {
	N      int // até qual registro
	Altura uint64
	Data   time.Time // data do bloco, só depois de conferida na rede
	Estado string
	Ruim   bool
}

func (x *Extrato) selos() (ns []string) {
	ns, _ = filepath.Glob(filepath.Join(x.Dir, "selos", "*.txt.ots"))
	sort.Strings(ns)
	return ns
}

func escrever(nome string, b []byte) error {
	if err := os.WriteFile(nome+".novo", b, 0o600); err != nil {
		return err
	}
	return os.Rename(nome+".novo", nome)
}

// Selar carimba a ponta do extrato, se houver registro novo e o último selo tiver mais de
// um dia, e completa os selos que esperavam bloco. forcar ignora o prazo.
func (x *Extrato) Selar(ctx context.Context, r *Rede, agora time.Time, forcar bool) (novo bool, completos int, err error) {
	e, _, err := x.Ler()
	if err != nil {
		return false, 0, err
	}
	ultimo, quando := "", time.Time{}
	for _, s := range x.selos() {
		txt, err1 := os.ReadFile(strings.TrimSuffix(s, ".ots"))
		b, err2 := os.ReadFile(s)
		if err1 != nil || err2 != nil {
			continue
		}
		if i, err := os.Stat(strings.TrimSuffix(s, ".ots")); err == nil {
			ultimo, quando = strings.TrimSpace(string(txt)), i.ModTime()
		}
		h := sha256.Sum256(txt)
		n, err := lerProva(b, h[:])
		if err != nil || len(n.blocos()) > 0 {
			continue
		}
		if r.completar(ctx, n) {
			b, err := escreverProva(n)
			if err == nil {
				err = escrever(s, b)
			}
			if err != nil {
				return false, completos, err
			}
			completos++
		}
	}
	if e.N == 0 || e.Ponta == ultimo || !forcar && agora.Sub(quando) < 24*time.Hour {
		return false, completos, nil
	}
	txt := []byte(e.Ponta + "\n")
	h := sha256.Sum256(txt)
	n, err := r.carimbar(ctx, h[:])
	if err != nil {
		return false, completos, err
	}
	b, err := escreverProva(n)
	if err != nil {
		return false, completos, err
	}
	if err := os.MkdirAll(filepath.Join(x.Dir, "selos"), 0o700); err != nil {
		return false, completos, err
	}
	nome := filepath.Join(x.Dir, "selos", fmt.Sprintf("%08d.txt", e.N))
	if err := escrever(nome, txt); err != nil {
		return false, completos, err
	}
	return true, completos, escrever(nome+".ots", b)
}

// ConferirSelos confere cada selo com o extrato e, se r não for nulo, com a blockchain.
func (x *Extrato) ConferirSelos(ctx context.Context, e *Estado, r *Rede) (ss []Selo) {
	for _, s := range x.selos() {
		k := Selo{}
		txt, err1 := os.ReadFile(strings.TrimSuffix(s, ".ots"))
		b, err2 := os.ReadFile(s)
		h := sha256.Sum256(txt)
		var n *no
		err := errors.Join(err1, err2)
		if err == nil {
			n, err = lerProva(b, h[:])
		}
		ok := false
		if k.N, ok = e.hashes[strings.TrimSpace(string(txt))]; err != nil {
			k.Estado, k.Ruim = err.Error(), true
		} else if !ok {
			k.Estado, k.Ruim = "o registro selado não existe mais no extrato", true
		} else {
			r.conferirBloco(ctx, n, &k)
		}
		ss = append(ss, k)
	}
	return ss
}

// SelarArquivo carimba um arquivo qualquer, ou completa e confere o selo que ele já tem (decisão 39D).
// O selo fica ao lado do arquivo, no formato que a ferramenta oficial do OpenTimestamps lê.
func SelarArquivo(ctx context.Context, r *Rede, nome string) (s Selo, novo bool, err error) {
	f, err := os.Open(nome)
	if err != nil {
		return s, false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return s, false, err
	}
	resumo := h.Sum(nil)
	b, err := os.ReadFile(nome + ".ots")
	if errors.Is(err, os.ErrNotExist) {
		n, err := r.carimbar(ctx, resumo)
		if err != nil {
			return s, false, err
		}
		if b, err = escreverProva(n); err != nil {
			return s, false, err
		}
		s.Estado = "aguardando um bloco do Bitcoin"
		return s, true, escrever(nome+".ots", b)
	}
	if err != nil {
		return s, false, err
	}
	n, err := lerProva(b, resumo)
	if err != nil {
		return s, false, fmt.Errorf("o arquivo mudou depois do selo, ou o selo é de outro arquivo: %w", err)
	}
	if len(n.blocos()) == 0 && r.completar(ctx, n) {
		if b, err = escreverProva(n); err != nil {
			return s, false, err
		}
		if err := escrever(nome+".ots", b); err != nil {
			return s, false, err
		}
	}
	r.conferirBloco(ctx, n, &s)
	return s, false, nil
}

// conferirBloco compara a prova com a blockchain. r nulo: sem consultar a rede.
func (r *Rede) conferirBloco(ctx context.Context, n *no, k *Selo) {
	bs := n.blocos()
	if len(bs) == 0 {
		k.Estado = "aguardando um bloco do Bitcoin"
		return
	}
	if k.Altura = bs[0].Altura; r == nil {
		k.Estado = "bloco informado na prova, ainda não conferido na rede"
		return
	}
	raiz, t, err := r.raizDoBloco(ctx, k.Altura)
	if err != nil {
		k.Estado = err.Error()
		return
	}
	inv := slices.Clone(bs[0].Raiz) // os exploradores mostram os bytes invertidos
	slices.Reverse(inv)
	if hex.EncodeToString(inv) != raiz {
		k.Estado, k.Ruim = "a prova não corresponde ao bloco", true
		return
	}
	k.Data, k.Estado = t, "conferido"
}
