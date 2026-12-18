// SPDX-License-Identifier: FSL-1.1-ALv2

// Package automacao acompanha execuções sem ninguém olhando: mede o custo de cada uma e
// aplica os limites que o usuário autorizou antes (decisões 25A e 26). Nunca interrompe
// uma execução em andamento e nunca fica entre o agente e a fornecedora.
package automacao

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"metron.agnostica.dev/extrato"
	"metron.agnostica.dev/nucleo"
)

// O que fazer quando o limite do dia ou do mês já estourou.
const (
	Avisar  = "avisar"  // 26A, o padrão
	Impedir = "impedir" // 26B: a próxima execução não começa
	Trocar  = "trocar"  // 26D: a próxima execução usa um modelo mais barato
)

// Limite em dólares; zero é sem limite. O limite por execução só avisa.
type Limite struct {
	Execucao float64 `json:"usd_por_execucao,omitempty"`
	Dia      float64 `json:"usd_por_dia,omitempty"`
	Mes      float64 `json:"usd_por_mes,omitempty"`
	Acao     string  `json:"ao_estourar,omitempty"`
	Modelo   string  `json:"modelo_mais_barato,omitempty"`
}

var nomeValido = regexp.MustCompile(`^[\p{L}\d][\p{L}\d _.-]{0,39}$`)

// Validar recusa configuração que não teria efeito ou deixaria dúvida.
func (l Limite) Validar(nome string, r *nucleo.Regras) error {
	switch {
	case !nomeValido.MatchString(nome):
		return errors.New("o nome da automação aceita até 40 letras, números, espaços, ponto, hífen e sublinhado")
	case l.Execucao < 0 || l.Dia < 0 || l.Mes < 0:
		return errors.New("o limite precisa ser positivo")
	case l.Acao != Avisar && l.Acao != Impedir && l.Acao != Trocar:
		return errors.New("a ação precisa ser avisar, impedir ou trocar")
	case l.Acao != Avisar && l.Dia == 0 && l.Mes == 0:
		return fmt.Errorf("a ação %s precisa de um limite por dia ou por mês", l.Acao)
	case l.Acao == Trocar && l.Modelo == "":
		return errors.New("a ação trocar precisa de --modelo")
	case l.Acao != Trocar && l.Modelo != "":
		return errors.New("--modelo só vale com a ação trocar")
	}
	if l.Modelo != "" {
		if _, ok := r.PrecoDe(l.Modelo, 0, false); !ok {
			return fmt.Errorf("o modelo %s não está na tabela de preços", l.Modelo)
		}
	}
	return nil
}

// Pasta guarda limites e execuções em andamento.
type Pasta struct{ Dir string }

func (p *Pasta) arqLimites() string { return filepath.Join(p.Dir, "automacoes.json") }

// Limites lê a configuração.
func (p *Pasta) Limites() (map[string]Limite, error) {
	m := map[string]Limite{}
	b, err := os.ReadFile(p.arqLimites())
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]Limite{}, fmt.Errorf("configuração de automações ilegível: %w", err)
	}
	return m, nil
}

// SalvarLimite grava ou, se l for nulo, remove.
func (p *Pasta) SalvarLimite(nome string, l *Limite) error {
	m, err := p.Limites()
	if err != nil {
		return err
	}
	if l == nil {
		delete(m, nome)
	} else {
		m[nome] = *l
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p.arqLimites()+".novo", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p.arqLimites()+".novo", p.arqLimites())
}

// Aberta é uma execução que ainda não terminou.
type Aberta struct {
	ID     string    `json:"id"`
	Nome   string    `json:"nome"`
	PID    int       `json:"pid"`
	Pasta  string    `json:"pasta"`
	Inicio time.Time `json:"inicio"`
	Modelo string    `json:"modelo,omitempty"`
}

func (p *Pasta) arqAberta(id string) string {
	return filepath.Join(p.Dir, "rodando", id+".json")
}

// Abrir registra o começo.
func (p *Pasta) Abrir(a Aberta) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(p.Dir, "rodando"), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p.arqAberta(a.ID), b, 0o600)
}

// Fechar apaga o registro de andamento.
func (p *Pasta) Fechar(id string) { os.Remove(p.arqAberta(id)) }

// Abertas lista o que está em andamento, com viva dizendo se o processo ainda existe.
func (p *Pasta) Abertas() (as []Aberta) {
	ns, _ := filepath.Glob(filepath.Join(p.Dir, "rodando", "*.json"))
	for _, n := range ns {
		var a Aberta
		if b, err := os.ReadFile(n); err == nil && json.Unmarshal(b, &a) == nil && a.ID != "" {
			as = append(as, a)
		}
	}
	return as
}

// Viva diz se o processo que acompanha a execução ainda existe.
func (a *Aberta) Viva() bool {
	p, err := os.FindProcess(a.PID)
	if runtime.GOOS == "windows" { // lá, abrir um processo que não existe já falha, e não há sinal 0
		if err == nil {
			err = p.Release()
		}
		return err == nil
	}
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

// Atribuir escolhe as conversas de uma execução. Conversa ligada pelo plugin é certa. Sem
// ligação, vale a que rodou sem tela, na mesma pasta ou dentro dela, no mesmo intervalo.
func Atribuir(ts []nucleo.Trecho, a Aberta, ligadas map[string]string, outras []Aberta) (meus []nucleo.Trecho, incerta bool) {
	dentro := func(p, raiz string) bool { return p == raiz || strings.HasPrefix(p, strings.TrimSuffix(raiz, "/")+"/") }
	for _, t := range ts {
		if id, ok := ligadas[t.Conversa]; ok {
			if id == a.ID {
				meus = append(meus, t)
			}
			continue
		}
		if !t.SemTela || !dentro(t.Pasta, a.Pasta) {
			continue
		}
		meus = append(meus, t)
		for _, o := range outras {
			if o.ID != a.ID && dentro(t.Pasta, o.Pasta) {
				incerta = true
			}
		}
	}
	return meus, incerta
}

// Somar passa os trechos para a execução.
func Somar(r *extrato.Rodada, ts []nucleo.Trecho) {
	r.Conversas, r.Pedidos, r.Tokens, r.USD, r.Repeticao, r.SemPreco = nil, 0, [5]int64{}, 0, 0, 0
	for _, t := range ts {
		r.Conversas = append(r.Conversas, t.Conversa)
		r.Pedidos += t.Pedidos
		r.USD += t.USD
		r.Repeticao += t.Repeticao
		r.SemPreco += t.SemPreco
		for k := range r.Tokens {
			r.Tokens[k] += t.Tokens[k]
		}
	}
}

// Gasto soma o dia e o mês de uma automação, na hora local, pelo começo da execução.
func Gasto(rs []extrato.Rodada, nome string, agora time.Time) (dia, mes float64) {
	d, m := agora.Format("2006-01-02"), agora.Format("2006-01")
	for i := range rs {
		if rs[i].Nome != nome {
			continue
		}
		t := rs[i].Inicio.In(agora.Location())
		if t.Format("2006-01") == m {
			mes += rs[i].USD
		}
		if t.Format("2006-01-02") == d {
			dia += rs[i].USD
		}
	}
	return dia, mes
}

// Estourou diz qual limite do período já foi atingido; vazio se nenhum.
func (l Limite) Estourou(dia, mes float64) string {
	switch {
	case l.Dia > 0 && dia >= l.Dia:
		return "do dia"
	case l.Mes > 0 && mes >= l.Mes:
		return "do mês"
	}
	return ""
}

// Anormal compara com a mediana das execuções anteriores que deram certo.
func Anormal(rs []extrato.Rodada, nome string, usd float64, r *nucleo.Regras) (vezes float64, sim bool) {
	var vs []float64
	for i := range rs {
		if rs[i].Nome == nome && rs[i].Sucesso() && rs[i].USD > 0 {
			vs = append(vs, rs[i].USD)
		}
	}
	if len(vs) > 20 {
		vs = vs[len(vs)-20:]
	}
	if len(vs) < r.Automacao.Minimo {
		return 0, false
	}
	vs = slices.Clone(vs)
	sort.Float64s(vs)
	m := (vs[(len(vs)-1)/2] + vs[len(vs)/2]) / 2
	return usd / m, usd >= r.Automacao.Vezes*m
}

// ComModelo troca o modelo do comando. Para outros programas, usa a variável que o Claude
// Code respeita. ok é falso quando não há como trocar.
func ComModelo(args []string, modelo string) (novos, env []string, ok bool) {
	novos = slices.Clone(args)
	prog := filepath.Base(args[0])
	claude := strings.HasPrefix(modelo, "claude-")
	if prog != "claude" && prog != "codex" {
		return novos, []string{"ANTHROPIC_MODEL=" + modelo}, claude
	}
	if claude != (prog == "claude") {
		return novos, nil, false
	}
	for i := 1; i < len(novos); i++ {
		if novos[i] == "--" {
			break
		}
		if v, achou := strings.CutPrefix(novos[i], "--model="); achou && v != "" {
			novos[i] = "--model=" + modelo
			return novos, nil, true
		}
		if (novos[i] == "--model" || prog == "codex" && novos[i] == "-m") && i+1 < len(novos) {
			novos[i+1] = modelo
			return novos, nil, true
		}
	}
	i := 1
	if k := slices.Index(novos, "exec"); prog == "codex" && k > 0 {
		i = k + 1
	}
	return slices.Insert(novos, i, "--model", modelo), nil, true
}

// Resumo é uma automação no relatório.
type Resumo struct {
	Nome       string  `json:"n"`
	Execucoes  int     `json:"q"`
	Certas     int     `json:"ok"`
	Impedidas  int     `json:"imp"`
	Trocadas   int     `json:"tr"`
	Incertas   int     `json:"inc"`
	Alertas    int     `json:"al"`
	USD        float64 `json:"c"`
	Media      float64 `json:"m"`
	PorSucesso float64 `json:"s"` // gasto total dividido pelas que deram certo
	Maior      float64 `json:"x"`
	Dia        float64 `json:"dia"`
	Mes        float64 `json:"mes"`
	Limite     Limite  `json:"lim"`
}

// Resumir junta as execuções por automação, da mais cara para a mais barata.
func Resumir(rs []extrato.Rodada, limites map[string]Limite, agora time.Time) (out []Resumo) {
	por := map[string]*Resumo{}
	for i := range rs {
		r := &rs[i]
		s := por[r.Nome]
		if s == nil {
			s = &Resumo{Nome: r.Nome, Limite: limites[r.Nome]}
			por[r.Nome] = s
		}
		if r.Impedida {
			s.Impedidas++
			continue
		}
		s.Execucoes++
		s.USD += r.USD
		s.Maior = max(s.Maior, r.USD)
		s.Alertas += len(r.Alertas)
		if r.Sucesso() {
			s.Certas++
		}
		if r.Modelo != "" {
			s.Trocadas++
		}
		if r.Incerta {
			s.Incertas++
		}
	}
	for n, s := range por {
		if s.Execucoes > 0 {
			s.Media = s.USD / float64(s.Execucoes)
		}
		if s.Certas > 0 {
			s.PorSucesso = s.USD / float64(s.Certas)
		}
		s.Dia, s.Mes = Gasto(rs, n, agora)
		out = append(out, *s)
	}
	sort.Slice(out, func(a, b int) bool {
		return out[a].USD > out[b].USD || out[a].USD == out[b].USD && out[a].Nome < out[b].Nome
	})
	return out
}
