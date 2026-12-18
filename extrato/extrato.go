// SPDX-License-Identifier: FSL-1.1-ALv2

// Package extrato guarda os números auditáveis em uma sequência encadeada e assinada
// (decisões 3C, 22A e 23A). Cada registro leva a impressão digital do anterior: mudar,
// tirar ou trocar de lugar qualquer um quebra a sequência. Nunca guarda texto de conversa.
package extrato

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"time"

	"metron.agnostica.dev/nucleo"
)

// Tipos de registro.
const (
	Inicio     = "inicio"     // chave pública que assina os próximos registros
	Economia   = "economia"   // uma economia, com a conta aberta
	Consumo    = "consumo"    // fechamento de um dia
	Fornecedor = "fornecedor" // auditoria de uma conversa
	Execucao   = "execucao"   // uma execução de automação
	CienciaT   = "ciencia"    // a pessoa disse ter lido a política de IA do time (decisão 43A)
)

// Ciencia guarda que versão de que política foi lida, e quando. O texto fica com o time.
type Ciencia struct {
	Time   string `json:"time"`
	Versao int    `json:"versao"`
	SHA256 string `json:"sha256"`
}

// Auditoria é o resultado da decisão 22A para uma conversa.
type Auditoria struct {
	Conversa       string  `json:"conversa"`
	Medido         float64 `json:"usd_no_log"`
	Cobrado        float64 `json:"usd_cobrado"`
	Tabela         float64 `json:"usd_pela_tabela,omitempty"`
	PrecoConferido bool    `json:"preco_conferido"`
	Resultado      string  `json:"resultado"`
	PrecosEm       string  `json:"precos_consultados_em"`
}

// Rodada é uma execução de automação. O nome é o que o usuário deu a ela.
type Rodada struct {
	ID        string    `json:"id"`
	Nome      string    `json:"nome"`
	Inicio    time.Time `json:"inicio"`
	Fim       time.Time `json:"fim"`
	Impedida  bool      `json:"impedida,omitempty"` // não começou, porque o limite já tinha estourado
	Codigo    int       `json:"codigo_de_saida"`
	Conversas []string  `json:"conversas,omitempty"`
	Pedidos   int64     `json:"pedidos"`
	Tokens    [5]int64  `json:"tokens_entrada_saida_escrita5m_escrita1h_leitura"`
	USD       float64   `json:"usd"`
	Repeticao float64   `json:"usd_repeticao,omitempty"`
	SemPreco  int64     `json:"pedidos_sem_preco,omitempty"`
	Modelo    string    `json:"modelo_trocado_para,omitempty"`
	Alertas   []string  `json:"alertas,omitempty"`
	Incerta   bool      `json:"atribuicao_incerta,omitempty"` // outra execução rodava na mesma pasta
	RegrasV   string    `json:"versao_regras"`
	PrecosEm  string    `json:"precos_consultados_em"`
}

// Sucesso diz se a execução rodou e terminou sem erro.
func (r *Rodada) Sucesso() bool { return !r.Impedida && r.Codigo == 0 }

type corpo struct {
	N        int             `json:"n"`
	Anterior string          `json:"anterior"`
	Quando   time.Time       `json:"quando"`
	Tipo     string          `json:"tipo"`
	Dados    json.RawMessage `json:"dados"`
}

type registro struct {
	Corpo      json.RawMessage `json:"corpo"`
	Hash       string          `json:"hash"`
	Assinatura string          `json:"assinatura"`
}

type dadosInicio struct {
	Chave  string `json:"chave_publica"`
	Versao string `json:"versao"`
}

// Estado é o extrato já lido e conferido. Vale sempre a última versão de cada item.
type Estado struct {
	N         int    // registros
	Ponta     string // impressão digital do último
	Chaves    int    // chaves usadas; mais de uma indica troca
	Desde     time.Time
	Creditos  map[string]nucleo.Credito
	Dias      map[string]nucleo.Fechamento
	Auditadas map[string]Auditoria
	Rodadas   []Rodada
	Ciencias  []Ciencia
	hashes    map[string]int
	chave     ed25519.PublicKey
}

func vazio() *Estado {
	return &Estado{Creditos: map[string]nucleo.Credito{}, Dias: map[string]nucleo.Fechamento{},
		Auditadas: map[string]Auditoria{}, hashes: map[string]int{}}
}

func idCredito(c *nucleo.Credito) string { return c.Conversa + "|" + c.Aviso.Format(time.RFC3339Nano) }

// Lista devolve as economias da mais nova para a mais antiga.
func (e *Estado) Lista() []nucleo.Credito {
	cs := make([]nucleo.Credito, 0, len(e.Creditos))
	for _, c := range e.Creditos {
		cs = append(cs, c)
	}
	sort.Slice(cs, func(a, b int) bool {
		if !cs[a].Quando.Equal(cs[b].Quando) {
			return cs[a].Quando.After(cs[b].Quando)
		}
		return idCredito(&cs[a]) < idCredito(&cs[b])
	})
	return cs
}

// Extrato é a pasta onde os registros ficam.
type Extrato struct{ Dir string }

func (x *Extrato) arq(n string) string { return filepath.Join(x.Dir, n) }

const nomeArquivo = "extrato.jsonl"

// ErroDeSequencia diz em que registro a conferência parou.
type ErroDeSequencia struct {
	Linha  int
	Motivo string
}

func (e *ErroDeSequencia) Error() string {
	return fmt.Sprintf("extrato alterado ou danificado no registro %d: %s", e.Linha, e.Motivo)
}

// Ler confere a sequência inteira. resto é o pedaço final deixado por uma gravação interrompida.
func (x *Extrato) Ler() (e *Estado, resto int64, err error) {
	e = vazio()
	f, err := os.Open(x.arq(nomeArquivo))
	if errors.Is(err, fs.ErrNotExist) {
		return e, 0, nil
	}
	if err != nil {
		return e, 0, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 1<<16)
	for n := 1; ; n++ {
		b, err := br.ReadBytes('\n')
		if err == io.EOF {
			return e, int64(len(b)), nil
		}
		if err != nil {
			return e, 0, err
		}
		if m := e.juntar(b); m != "" {
			return e, 0, &ErroDeSequencia{n, m}
		}
	}
}

func digital(anterior string, c []byte) []byte {
	h := sha256.New()
	fmt.Fprintf(h, "gestaotokens\x00%s\x00", anterior)
	h.Write(c)
	return h.Sum(nil)
}

// juntar confere um registro e devolve o problema, ou vazio.
func (e *Estado) juntar(b []byte) string {
	var r registro
	var c corpo
	if json.Unmarshal(b, &r) != nil || json.Unmarshal(r.Corpo, &c) != nil {
		return "registro ilegível"
	}
	if c.N != e.N+1 || c.Anterior != e.Ponta {
		return "não é a continuação do anterior"
	}
	h := digital(c.Anterior, r.Corpo)
	if hex.EncodeToString(h) != r.Hash {
		return "o conteúdo não corresponde à impressão digital"
	}
	if c.Tipo == Inicio {
		var d dadosInicio
		k, err := []byte(nil), json.Unmarshal(c.Dados, &d)
		if err == nil {
			k, err = hex.DecodeString(d.Chave)
		}
		if err != nil || len(k) != ed25519.PublicKeySize {
			return "chave pública inválida"
		}
		e.chave = k
		e.Chaves++
		if e.N == 0 {
			e.Desde = c.Quando
		}
	}
	s, err := hex.DecodeString(r.Assinatura)
	if err != nil || len(e.chave) == 0 || !ed25519.Verify(e.chave, h, s) {
		return "assinatura inválida"
	}
	ok := true
	switch c.Tipo {
	case Inicio:
	case Economia:
		var d nucleo.Credito
		ok = json.Unmarshal(c.Dados, &d) == nil
		e.Creditos[idCredito(&d)] = d
	case Consumo:
		var d nucleo.Fechamento
		ok = json.Unmarshal(c.Dados, &d) == nil
		e.Dias[d.Dia] = d
	case Fornecedor:
		var d Auditoria
		ok = json.Unmarshal(c.Dados, &d) == nil
		e.Auditadas[d.Conversa] = d
	case Execucao:
		var d Rodada
		ok = json.Unmarshal(c.Dados, &d) == nil
		e.Rodadas = append(e.Rodadas, d)
	case CienciaT:
		var d Ciencia
		ok = json.Unmarshal(c.Dados, &d) == nil
		e.Ciencias = append(e.Ciencias, d)
	default:
		return "tipo desconhecido: gravado por uma versão mais nova"
	}
	if !ok {
		return "dados ilegíveis"
	}
	e.N, e.Ponta = c.N, r.Hash
	e.hashes[r.Hash] = c.N
	return ""
}

// chavePrivada lê ou cria a chave, que nunca sai da máquina.
func (x *Extrato) chavePrivada() (ed25519.PrivateKey, error) {
	b, err := os.ReadFile(x.arq("extrato.chave"))
	if err == nil {
		s, err := hex.DecodeString(string(bytes.TrimSpace(b)))
		if err != nil || len(s) != ed25519.SeedSize {
			return nil, errors.New("a chave do extrato está danificada")
		}
		return ed25519.NewKeyFromSeed(s), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return k, os.WriteFile(x.arq("extrato.chave"), []byte(hex.EncodeToString(k.Seed())+"\n"), 0o600)
}

// travar impede duas gravações ao mesmo tempo. Trava velha é de um programa interrompido.
func (x *Extrato) travar() (func(), error) {
	t := x.arq("extrato.trava")
	for i := 0; ; i++ {
		f, err := os.OpenFile(t, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f.Close()
			return func() { os.Remove(t) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if s, e := os.Stat(t); e == nil && time.Since(s.ModTime()) > time.Minute {
			os.Remove(t)
			continue
		}
		if i == 100 {
			return nil, errors.New("outro programa está gravando o extrato")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Registrar acrescenta só o que é novo ou cresceu. Log apagado nunca reduz o que já foi
// registrado. Se a sequência estiver quebrada, não grava nada por cima.
func (x *Extrato) Registrar(m *nucleo.Medicao, versao string, agora time.Time) (*Estado, error) {
	return x.gravar(versao, agora, func(e *Estado, add func(string, any)) {
		for _, c := range m.Creditos() {
			if v, ok := e.Creditos[idCredito(&c)]; !ok || c.Pedidos() > v.Pedidos() {
				add(Economia, c)
			}
		}
		for _, d := range m.Fechamentos() {
			if v, ok := e.Dias[d.Dia]; !ok || d.Pedidos > v.Pedidos {
				add(Consumo, d)
			}
		}
		r := m.Relatorio(0)
		for _, d := range r.Conferencia.Detalhe {
			a := Auditoria{d.Conversa, d.Medido, d.Agente, d.Esperado, d.PrecoConferido, d.Resultado, r.PrecosEm}
			if v, ok := e.Auditadas[a.Conversa]; !ok || !mesma(a, v) && a.Cobrado >= v.Cobrado-1e-9 {
				add(Fornecedor, a)
			}
		}
	})
}

// RegistrarRodada acrescenta uma execução de automação, uma única vez.
func (x *Extrato) RegistrarRodada(r Rodada, versao string, agora time.Time) (*Estado, error) {
	return x.gravar(versao, agora, func(e *Estado, add func(string, any)) {
		for i := range e.Rodadas {
			if e.Rodadas[i].ID == r.ID {
				return
			}
		}
		add(Execucao, r)
	})
}

// RegistrarCiencia acrescenta a ciência de uma versão da política, uma única vez.
func (x *Extrato) RegistrarCiencia(c Ciencia, versao string, agora time.Time) (*Estado, error) {
	return x.gravar(versao, agora, func(e *Estado, add func(string, any)) {
		for _, v := range e.Ciencias {
			if v == c {
				return
			}
		}
		add(CienciaT, c)
	})
}

func (x *Extrato) gravar(versao string, agora time.Time, f func(*Estado, func(string, any))) (*Estado, error) {
	if err := os.MkdirAll(x.Dir, 0o700); err != nil {
		return nil, err
	}
	soltar, err := x.travar()
	if err != nil {
		return nil, err
	}
	defer soltar()
	e, resto, err := x.Ler()
	if err != nil {
		return e, err
	}
	k, err := x.chavePrivada()
	if err != nil {
		return e, err
	}
	arq, err := os.OpenFile(x.arq(nomeArquivo), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return e, err
	}
	defer arq.Close()
	fim, err := arq.Seek(-resto, io.SeekEnd)
	if err != nil {
		return e, err
	}
	var novos bytes.Buffer
	add := func(tipo string, v any) {
		if err != nil {
			return
		}
		var d, c, l []byte
		if d, err = json.Marshal(v); err != nil {
			return
		}
		if c, err = json.Marshal(corpo{e.N + 1, e.Ponta, agora.UTC(), tipo, d}); err != nil {
			return
		}
		h := digital(e.Ponta, c)
		if l, err = json.Marshal(registro{c, hex.EncodeToString(h), hex.EncodeToString(ed25519.Sign(k, h))}); err != nil {
			return
		}
		if p := e.juntar(l); p != "" {
			err = fmt.Errorf("registro novo recusado: %s", p)
			return
		}
		novos.Write(append(l, '\n'))
	}
	if pub := k.Public().(ed25519.PublicKey); !bytes.Equal(pub, e.chave) {
		add(Inicio, dadosInicio{hex.EncodeToString(pub), versao})
	}
	f(e, add)
	if err != nil || novos.Len() == 0 {
		return e, err
	}
	if resto > 0 { // sobra de uma gravação interrompida: nunca chegou a ser um registro
		if err := arq.Truncate(fim); err != nil {
			return e, err
		}
	}
	if _, err := arq.Write(novos.Bytes()); err != nil {
		return e, err
	}
	return e, arq.Sync()
}

func mesma(a, b Auditoria) bool {
	perto := func(x, y float64) bool { return math.Abs(x-y) < 1e-9 }
	ok := perto(a.Medido, b.Medido) && perto(a.Cobrado, b.Cobrado) && perto(a.Tabela, b.Tabela)
	a.Medido, a.Cobrado, a.Tabela = b.Medido, b.Cobrado, b.Tabela
	return ok && reflect.DeepEqual(a, b)
}

// Verificacao é o resultado de refazer todas as contas.
type Verificacao struct {
	Estado      *Estado
	Economias   int // contas refeitas
	DiasLog     int // dias medidos de novo no log
	DiasSemLog  int // dias cujo log já foi apagado, no todo ou em parte
	Divergencia []string
}

// Conferir refaz as contas guardadas e mede de novo o que ainda está no log.
func (x *Extrato) Conferir(m *nucleo.Medicao) (*Verificacao, error) {
	e, _, err := x.Ler()
	v := &Verificacao{Estado: e}
	if err != nil {
		return v, err
	}
	diz := func(f string, a ...any) { v.Divergencia = append(v.Divergencia, fmt.Sprintf(f, a...)) }
	perto := func(a, b float64) bool { return math.Abs(a-b) <= 1e-9+1e-9*math.Abs(b) }
	agora := map[string]nucleo.Credito{}
	atuais := map[string]nucleo.Fechamento{}
	if m != nil {
		for _, c := range m.Creditos() {
			agora[idCredito(&c)] = c
		}
		for _, d := range m.Fechamentos() {
			atuais[d.Dia] = d
		}
	}
	for _, c := range e.Lista() {
		v.Economias++
		q := c.Quando.Local().Format("02/01/2006 15:04")
		if g, u, t := c.Refazer(); !perto(g, c.Gasto) || !perto(u, c.USD) || t != c.Tokens {
			diz("economia de %s: a conta refeita dá outro resultado", q)
		}
		if a, ok := agora[idCredito(&c)]; ok && a.Pedidos() == c.Pedidos() && a.RegrasV == c.RegrasV && a.Referencia != c.Referencia {
			diz("economia de %s: os registros de origem no log mudaram", q)
		}
	}
	for _, d := range e.Dias {
		a, ok := atuais[d.Dia]
		if !ok || a.Pedidos < d.Pedidos || a.Fuso != d.Fuso {
			v.DiasSemLog++
			continue
		}
		v.DiasLog++
		if a.Pedidos > d.Pedidos {
			continue // chegou registro novo; entra na próxima gravação
		}
		if a.Tokens != d.Tokens || a.RegrasV == d.RegrasV && !perto(a.Total, d.Total) {
			diz("consumo de %s: o log mostra outro valor", d.Dia)
		}
	}
	sort.Strings(v.Divergencia)
	return v, nil
}
