// SPDX-License-Identifier: FSL-1.1-ALv2

package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"metron.agnostica.dev/automacao"
	"metron.agnostica.dev/extrato"
	"metron.agnostica.dev/local"
	"metron.agnostica.dev/nucleo"
)

// codigoDeSaida leva o código da automação até o fim do programa, sem mensagem própria.
type codigoDeSaida int

func (c codigoDeSaida) Error() string { return "código " + strconv.Itoa(int(c)) }

const (
	varExecucao    = "METRON_EXECUCAO"
	codigoImpedida = 75 // o mesmo que os programas usam para "tente mais tarde"
)

func diz(f string, a ...any) { fmt.Fprintf(os.Stderr, "metron: "+f+"\n", a...) }

func num2(v float64) string {
	if v != 0 && math.Abs(v) < .01 {
		return num(v, 4)
	}
	return num(v, 2)
}

func comandoAutomacao(args []string) error {
	p, err := local.Abrir()
	if err != nil {
		return err
	}
	ap := &automacao.Pasta{Dir: p.Dir}
	if len(args) == 0 {
		ls, err := ap.Limites()
		if err != nil {
			return err
		}
		if len(ls) == 0 {
			fmt.Println("Nenhum limite definido. Use: automacao limite NOME --dia 5 --acao impedir")
		}
		for _, n := range slices.Sorted(maps.Keys(ls)) {
			fmt.Printf("%s: %s\n", n, textoDoLimite(ls[n]))
		}
		return nil
	}
	if args[0] != "limite" && args[0] != "remover" || len(args) < 2 {
		return errors.New("use: automacao limite NOME [--execucao US$] [--dia US$] [--mes US$] [--acao avisar|impedir|trocar] [--modelo MODELO], ou automacao remover NOME")
	}
	if args[0] == "remover" {
		if err := ap.SalvarLimite(args[1], nil); err != nil {
			return err
		}
		fmt.Printf("Limites de %s removidos. O histórico foi mantido.\n", args[1])
		return nil
	}
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return err
	}
	var l automacao.Limite
	fs := flag.NewFlagSet("automacao limite", flag.ContinueOnError)
	fs.Float64Var(&l.Execucao, "execucao", 0, "limite em dólares por execução; só avisa")
	fs.Float64Var(&l.Dia, "dia", 0, "limite em dólares por dia")
	fs.Float64Var(&l.Mes, "mes", 0, "limite em dólares por mês")
	fs.StringVar(&l.Acao, "acao", automacao.Avisar, "ao estourar o dia ou o mês: avisar, impedir ou trocar")
	fs.StringVar(&l.Modelo, "modelo", "", "modelo mais barato, para a ação trocar")
	if err := fs.Parse(args[2:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("argumento desconhecido: %s", fs.Arg(0))
	}
	if err := l.Validar(args[1], r); err != nil {
		return err
	}
	if err := ap.SalvarLimite(args[1], &l); err != nil {
		return err
	}
	fmt.Printf("%s: %s\n", args[1], textoDoLimite(l))
	if l.Acao == automacao.Trocar {
		fmt.Println("Atenção: um modelo mais barato pode mudar a qualidade do resultado.")
	}
	return nil
}

func textoDoLimite(l automacao.Limite) string {
	var ps []string
	for _, x := range []struct {
		v float64
		n string
	}{{l.Execucao, "por execução (só avisa)"}, {l.Dia, "por dia"}, {l.Mes, "por mês"}} {
		if x.v > 0 {
			ps = append(ps, "US$ "+num2(x.v)+" "+x.n)
		}
	}
	if len(ps) == 0 {
		return "sem limite"
	}
	s := strings.Join(ps, ", ") + "; ao estourar, "
	switch l.Acao {
	case automacao.Impedir:
		return s + "impede a próxima execução"
	case automacao.Trocar:
		return s + "a próxima execução usa " + l.Modelo
	}
	return s + "só avisa"
}

// medirDesde lê só os logs alterados a partir de t: rápido mesmo com muito histórico.
func medirDesde(r *nucleo.Regras, t time.Time) (*nucleo.Medicao, error) {
	a, _, _, err := agentes(r)
	if err != nil {
		return nil, err
	}
	fontes, err := a.Fontes()
	if err != nil && len(fontes) == 0 {
		return nil, err
	}
	fontes = slices.DeleteFunc(fontes, func(f nucleo.Fonte) bool {
		i, err := os.Stat(f.Caminho)
		return err != nil || i.ModTime().Before(t.Add(-2*time.Second))
	})
	return nucleo.Medir(a, fontes, r, time.Now(), time.Local), nil
}

type acompanhamento struct {
	r      *nucleo.Regras
	p      *local.Pasta
	ap     *automacao.Pasta
	mu     sync.Mutex
	outras []automacao.Aberta
}

func (c *acompanhamento) ligadas() map[string]string {
	es, _, _ := c.p.Eventos()
	m := map[string]string{}
	for _, e := range es {
		if e.Tipo == local.Ligacao {
			m[e.Conversa] = e.Execucao
		}
	}
	return m
}

// medir soma o que a execução gastou até agora.
func (c *acompanhamento) medir(a automacao.Aberta, fim time.Time, fora map[string]bool) (rd extrato.Rodada, err error) {
	rd = extrato.Rodada{ID: a.ID, Nome: a.Nome, Inicio: a.Inicio, Fim: fim, Modelo: a.Modelo, RegrasV: c.r.Versao, PrecosEm: c.r.PrecosEm}
	m, err := medirDesde(c.r, a.Inicio)
	if err != nil {
		return rd, err
	}
	ts := slices.DeleteFunc(m.Trechos(a.Inicio, fim), func(t nucleo.Trecho) bool { return fora[t.Conversa] })
	c.mu.Lock()
	outras := slices.Clone(c.outras)
	c.mu.Unlock()
	meus, incerta := automacao.Atribuir(ts, a, c.ligadas(), outras)
	automacao.Somar(&rd, meus)
	rd.Incerta = incerta
	return rd, nil
}

func (c *acompanhamento) registrar(rd extrato.Rodada) (*extrato.Estado, error) {
	return abrirExtrato(c.p).RegistrarRodada(rd, versao, time.Now())
}

// vizinhas junta as execuções em andamento, para saber se a atribuição pode confundir.
func (c *acompanhamento) vizinhas(eu string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, a := range c.ap.Abertas() {
		if a.ID != eu && !slices.ContainsFunc(c.outras, func(b automacao.Aberta) bool { return a.ID == b.ID }) {
			c.outras = append(c.outras, a)
		}
	}
}

// encerrarMortas fecha execuções cujo acompanhamento foi derrubado, com o gasto até agora.
func (c *acompanhamento) encerrarMortas(e *extrato.Estado) *extrato.Estado {
	for _, a := range c.ap.Abertas() {
		if a.Viva() {
			continue
		}
		fora := map[string]bool{}
		for i := range e.Rodadas {
			for _, x := range e.Rodadas[i].Conversas {
				fora[x] = true
			}
		}
		rd, err := c.medir(a, time.Now(), fora)
		if err != nil {
			continue
		}
		rd.Codigo = -1
		rd.Alertas = []string{"o acompanhamento foi interrompido; o código de saída é desconhecido"}
		if n, err := c.registrar(rd); err == nil {
			e = n
			c.ap.Fechar(a.ID)
		}
	}
	return e
}

func rodarAutomacao(args []string) error {
	fs := flag.NewFlagSet("rodar", flag.ContinueOnError)
	nome := fs.String("nome", "", "nome da automação")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	cmd := fs.Args()
	if *nome == "" || len(cmd) == 0 {
		return errors.New("use: rodar --nome NOME -- COMANDO [ARGUMENTOS]")
	}
	if os.Getenv(varExecucao) != "" { // já está sendo medida pela execução de fora
		return executar(cmd, nil, nil)
	}
	r, err := nucleo.CarregarRegras()
	if err != nil {
		return err
	}
	if err := (automacao.Limite{Acao: automacao.Avisar}).Validar(*nome, r); err != nil {
		return err
	}
	// Daqui em diante, problema no acompanhamento nunca impede a automação de rodar.
	p, err := local.Abrir()
	if err != nil {
		diz("sem acompanhamento: %v", err)
		return executar(cmd, nil, nil)
	}
	c := &acompanhamento{r: r, p: p, ap: &automacao.Pasta{Dir: p.Dir}}
	limites, err := c.ap.Limites()
	if err != nil {
		diz("limites não aplicados: %v", err)
	}
	l := limites[*nome]
	e, _, err := abrirExtrato(p).Ler()
	if err != nil {
		diz("limites não aplicados, porque o gasto anterior não pôde ser conferido: %v", err)
		l, e = automacao.Limite{}, &extrato.Estado{}
	}
	e = c.encerrarMortas(e)
	agora := time.Now()
	dia, mes := automacao.Gasto(e.Rodadas, *nome, agora)
	for _, a := range c.ap.Abertas() { // o que já roda agora também conta
		if a.Nome == *nome && a.Viva() {
			if rd, err := c.medir(a, time.Now(), nil); err == nil {
				dd, mm := automacao.Gasto([]extrato.Rodada{rd}, *nome, agora)
				dia, mes = dia+dd, mes+mm
			}
		}
	}
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	pasta, err := os.Getwd()
	if err != nil {
		diz("pasta atual desconhecida: %v", err)
	}
	a := automacao.Aberta{ID: hex.EncodeToString(id), Nome: *nome, PID: os.Getpid(), Pasta: pasta, Inicio: agora}
	var env, alertas []string
	if qual := l.Estourou(dia, mes); qual != "" {
		gasto := fmt.Sprintf("%s: limite %s atingido (US$ %s no dia, US$ %s no mês)", *nome, qual, num2(dia), num2(mes))
		switch l.Acao {
		case automacao.Impedir:
			diz("%s. Esta execução não começou.", gasto)
			_, err := c.registrar(extrato.Rodada{ID: a.ID, Nome: *nome, Inicio: agora, Fim: agora, Impedida: true, Codigo: codigoImpedida,
				Alertas: []string{"limite " + qual + " atingido"}, RegrasV: r.Versao, PrecosEm: r.PrecosEm})
			if err != nil {
				diz("registro não gravado: %v", err)
			}
			return codigoDeSaida(codigoImpedida)
		case automacao.Trocar:
			if n, v, ok := automacao.ComModelo(cmd, l.Modelo); ok {
				cmd, env, a.Modelo = n, v, l.Modelo
				diz("%s. Esta execução usa %s.", gasto, l.Modelo)
			} else {
				diz("%s. Não foi possível trocar o modelo deste comando; a execução segue com o modelo original.", gasto)
			}
		default:
			diz("%s. A execução segue.", gasto)
		}
		alertas = append(alertas, "limite "+qual+" atingido antes de começar")
	}
	if err := c.ap.Abrir(a); err != nil {
		diz("sem acompanhamento: %v", err)
		return executar(cmd, env, nil)
	}
	c.vizinhas(a.ID)
	avisou := map[string]bool{}
	alertar := func(chave, texto string) {
		if !avisou[chave] {
			avisou[chave] = true
			alertas = append(alertas, texto)
			diz("%s: ALERTA: %s", *nome, texto)
		}
	}
	olhar := func(rd *extrato.Rodada) {
		if l.Execucao > 0 && rd.USD >= l.Execucao {
			alertar("execucao", fmt.Sprintf("esta execução já custa US$ %s; o limite por execução é US$ %s", num2(rd.USD), num2(l.Execucao)))
		}
		if q := l.Estourou(dia, mes); q == "" {
			if q = l.Estourou(dia+rd.USD, mes+rd.USD); q != "" {
				alertar("periodo", fmt.Sprintf("o limite %s foi atingido durante esta execução", q))
			}
		}
		if rd.Repeticao > 0 {
			alertar("repeticao", "o agente está repetindo a mesma chamada, com o mesmo resultado")
		}
	}
	intervalo := 30 * time.Second
	if v, err := time.ParseDuration(os.Getenv("METRON_INTERVALO")); err == nil && v > 0 {
		intervalo = v
	}
	parar, parou := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(parou)
		t := time.NewTicker(intervalo)
		defer t.Stop()
		for {
			select {
			case <-parar:
				return
			case <-t.C:
				c.vizinhas(a.ID)
				if rd, err := c.medir(a, time.Time{}, nil); err == nil {
					olhar(&rd)
				}
			}
		}
	}()
	saida := executar(cmd, append(env, varExecucao+"="+a.ID), func(err error) { diz("%v", err) })
	close(parar)
	<-parou
	c.vizinhas(a.ID)
	rd, err := c.medir(a, time.Now(), nil)
	if err != nil {
		diz("custo não medido: %v", err)
	}
	var cod codigoDeSaida
	if errors.As(saida, &cod) {
		rd.Codigo = int(cod)
	}
	olhar(&rd)
	if v, sim := automacao.Anormal(e.Rodadas, *nome, rd.USD, r); sim {
		alertar("anormal", fmt.Sprintf("esta execução custou %s vezes o valor típico", num(v, 1)))
	}
	if rd.SemPreco > 0 {
		alertar("preco", fmt.Sprintf("%d pedidos usaram um modelo sem preço na tabela e ficaram fora do custo", rd.SemPreco))
	}
	if rd.Pedidos == 0 {
		alertar("vazio", "nenhum uso de IA encontrado nos logs desta execução")
	}
	rd.Alertas = alertas
	if _, err := c.registrar(rd); err != nil {
		diz("registro não gravado: %v", err) // fica em andamento, e a próxima execução tenta de novo
		return saida
	}
	c.ap.Fechar(a.ID)
	diz("%s: US$ %s, %d pedidos, %s.", *nome, num2(rd.USD), rd.Pedidos, rd.Fim.Sub(rd.Inicio).Round(time.Second))
	return saida
}

// executar roda o comando com a mesma entrada e saída e devolve o mesmo código.
func executar(args, env []string, erro func(error)) error {
	cm := exec.Command(args[0], args[1:]...)
	cm.Stdin, cm.Stdout, cm.Stderr = os.Stdin, os.Stdout, os.Stderr
	cm.Env = append(os.Environ(), env...)
	sinais := make(chan os.Signal, 4)
	signal.Notify(sinais, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sinais)
	if err := cm.Start(); err != nil {
		if erro == nil {
			diz("%v", err)
		} else {
			erro(err)
		}
		return codigoDeSaida(127)
	}
	fim := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sinais:
				if s != os.Interrupt { // Ctrl+C já chega direto ao comando
					_ = cm.Process.Signal(s)
				}
			case <-fim:
				return
			}
		}
	}()
	err := cm.Wait()
	close(fim)
	var x *exec.ExitError
	if errors.As(err, &x) {
		if w, ok := x.Sys().(syscall.WaitStatus); ok && w.Signaled() {
			return codigoDeSaida(128 + int(w.Signal()))
		}
		return codigoDeSaida(x.ExitCode())
	}
	if err != nil {
		diz("%v", err)
		return codigoDeSaida(1)
	}
	return nil
}

// semTela diz se o gancho foi chamado por uma automação: ninguém leria a mensagem.
func semTela() bool {
	e := os.Getenv("CLAUDE_CODE_ENTRYPOINT")
	return os.Getenv(varExecucao) != "" || strings.HasPrefix(e, "sdk") || strings.HasSuffix(e, "action")
}

// textoDasAutomacoes mostra o custo por automação. Sem nomes, vira automacao-1, automacao-2.
func textoDasAutomacoes(rs []automacao.Resumo, soltas []nucleo.Trecho, nomes bool) string {
	if len(rs) == 0 && len(soltas) == 0 {
		return ""
	}
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	p("\nAUTOMAÇÕES (histórico completo) [medido]")
	for i, s := range rs {
		n := s.Nome
		if !nomes {
			n = fmt.Sprintf("automacao-%d", i+1)
		}
		p("  %s: US$ %s em %d execuções, %d com sucesso", n, num2(s.USD), s.Execucoes, s.Certas)
		ps := "sem nenhuma com sucesso"
		if s.Certas > 0 {
			ps = "US$ " + num2(s.PorSucesso) + " por sucesso"
		}
		p("    média US$ %s, %s, maior US$ %s | hoje US$ %s, no mês US$ %s", num2(s.Media), ps, num2(s.Maior), num2(s.Dia), num2(s.Mes))
		if l := textoDoLimite(s.Limite); l != "sem limite" {
			p("    limite: %s", l)
		}
		if s.Impedidas+s.Trocadas+s.Alertas+s.Incertas > 0 {
			p("    impedidas: %d | com modelo trocado: %d | alertas: %d | com custo incerto: %d", s.Impedidas, s.Trocadas, s.Alertas, s.Incertas)
		}
	}
	if len(soltas) > 0 {
		v := 0.0
		for _, t := range soltas {
			v += t.USD
		}
		p("  Sem nome: US$ %s em %d conversas que rodaram sem tela. Para identificar, use \"rodar --nome\".", num2(v), len(soltas))
	}
	return b.String()
}

// automacoesDe junta o histórico às conversas sem tela que nenhuma execução registrou.
func automacoesDe(p *local.Pasta, m *nucleo.Medicao, e *extrato.Estado, agora time.Time) ([]automacao.Resumo, []nucleo.Trecho) {
	ls, err := (&automacao.Pasta{Dir: p.Dir}).Limites()
	if err != nil {
		m.Avisos = append(m.Avisos, err.Error())
	}
	conhecidas := map[string]bool{}
	var rs []extrato.Rodada
	if e != nil {
		rs = e.Rodadas
	}
	for i := range rs {
		for _, c := range rs[i].Conversas {
			conhecidas[c] = true
		}
	}
	soltas := slices.DeleteFunc(m.Trechos(time.Time{}, time.Time{}), func(t nucleo.Trecho) bool { return !t.SemTela || conhecidas[t.Conversa] })
	return automacao.Resumir(rs, ls, agora), soltas
}
