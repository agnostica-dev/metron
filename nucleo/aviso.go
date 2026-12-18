// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"time"
)

// Equilibrio compara, em dólares, reler o contexto pelos próximos pedidos com
// resumir e recomeçar (decisão 7C). base é o contexto com que a conversa começou.
func (r *Regras) Equilibrio(p Preco, contexto, base int64, escrita1h bool) (reler, recomecar float64) {
	return r.equilibrio(p, contexto, base, escrita1h, r.Aviso.AFrente)
}

func (r *Regras) equilibrio(p Preco, contexto, base int64, escrita1h bool, n float64) (reler, recomecar float64) {
	escrita := p.Escrita5m
	if escrita1h {
		escrita = p.Escrita1h
	}
	novo := float64(base) + r.Aviso.Resumo
	reler = n * float64(contexto) * p.Leitura / 1e6
	recomecar = (float64(contexto)*p.Leitura + r.Aviso.Resumo*p.Saida + novo*escrita + n*novo*p.Leitura) / 1e6
	return reler, recomecar
}

// Estado resume a conversa aberta para decidir o aviso.
type Estado struct {
	// Incompleto: a última tarefa ainda não tem resposta no log.
	Incompleto      bool
	Modelo          string
	Contexto, Base  int64
	Rapido, Cache1h bool
	Tarefa          time.Time
	Pedidos         int       // desde o último recomeço
	Ultimo          time.Time // último pedido ao modelo
	Teste           Prova     // último teste ou commit: Aprovado, Reprovado ou sem prova
}

// Decisao é o resultado de comparar continuar com recomeçar.
type Decisao struct {
	Pergunta          bool // vale perguntar se a etapa terminou (decisões 17B e 24B)
	Pedidos           int  // pedidos esperados: o mesmo tanto já feito nesta etapa
	Continuar, Resumo float64
	Zerar             float64 // começar sem levar nada, com /clear
}

// Decidir vale para o fim de uma tarefa. Com o último teste reprovado, a etapa não
// terminou: só resta o aviso de conversa cara, pela regra 7C.
func (r *Regras) Decidir(p Preco, e *Estado) (d Decisao) {
	d.Pedidos = max(e.Pedidos, r.Divisao.ProjecaoMinima)
	if e.Teste == Reprovado {
		d.Pedidos = int(r.Aviso.AFrente)
	}
	d.Continuar, d.Resumo = r.equilibrio(p, e.Contexto, e.Base, e.Cache1h, float64(d.Pedidos))
	d.Pergunta = d.Continuar > d.Resumo
	return d
}

// Validade é por quanto tempo o cache da conversa vale sem uso.
func (e *Estado) Validade(p Preco) time.Duration {
	switch {
	case e.Cache1h:
		return time.Hour
	case p.MinutosCache > 0:
		return time.Duration(p.MinutosCache) * time.Minute
	}
	return 5 * time.Minute
}

// DecidirNaVolta vale depois de uma pausa que fez o cache expirar (decisão 21D). Continuar e
// resumir pagam uma vez a conversa inteira de novo; só o /clear escapa disso.
func (r *Regras) DecidirNaVolta(p Preco, e *Estado, agora time.Time) (d Decisao) {
	if e.Ultimo.IsZero() || agora.Sub(e.Ultimo) <= e.Validade(p) {
		return d
	}
	escrita := p.Escrita5m
	if e.Cache1h {
		escrita = p.Escrita1h
	}
	d.Pedidos = max(e.Pedidos, r.Divisao.ProjecaoMinima)
	n, ctx, base := float64(d.Pedidos), float64(e.Contexto), float64(e.Base)
	novo := base + r.Aviso.Resumo
	d.Continuar = (ctx*escrita + (n-1)*ctx*p.Leitura) / 1e6
	d.Resumo = (ctx*escrita + r.Aviso.Resumo*p.Saida + novo*escrita + (n-1)*novo*p.Leitura) / 1e6
	d.Zerar = (base*escrita + (n-1)*base*p.Leitura) / 1e6
	d.Pergunta = d.Continuar > d.Resumo
	return d
}

// EstadoDe lê a conversa principal.
func EstadoDe(l *Leitura) (e Estado, ok bool) {
	if l == nil || l.Principal < 0 {
		return e, false
	}
	concluem := map[string]Conclusao{}
	concluir := func(c Conclusao, ev *Evento) {
		switch {
		case c == NaoConclui:
		case ev.Erro || c == Incerto && ev.Prova == Reprovado:
			e.Teste = Reprovado
		case c == Conclui || ev.Prova == Aprovado:
			e.Teste = Aprovado
		default:
			e.Teste = NaoLido
		}
	}
	for i := range l.Fios[l.Principal] {
		switch ev := &l.Fios[l.Principal][i]; ev.Tipo {
		case Usuario:
			if ev.Tarefa {
				e.Tarefa, e.Incompleto = ev.Quando, true
			}
		case Compactou: // depois de limpar, vale só o que vier a seguir
			e.Contexto, e.Pedidos = 0, 0
		case Etapa:
			concluir(ev.Conclui, ev)
		case Resultado:
			concluir(concluem[ev.FerramentaID], ev)
		case Chamada:
			p := ev.Pedido
			e.Pedidos++
			if !p.Quando.IsZero() {
				e.Ultimo = p.Quando
			}
			for _, f := range p.Ferramentas {
				concluem[f.ID] = f.Conclui
			}
			e.Incompleto = false
			e.Modelo, e.Contexto, e.Rapido = p.Modelo, p.Contexto(), p.Rapido
			if p.Escrita5m+p.Escrita1h > 0 {
				e.Cache1h = p.Escrita1h > 0
			}
			if e.Base == 0 {
				e.Base = e.Contexto
			}
		}
	}
	return e, e.Contexto > 0
}

// AvisoEmitido é um aviso mostrado ao usuário.
type AvisoEmitido struct {
	Conversa string
	Quando   time.Time
}

// Limpeza liga a conversa encerrada com /clear à que começou no lugar.
type Limpeza struct {
	De, Para string
	Quando   time.Time
}

type emitido struct {
	quando  time.Time
	seguido bool
}

// CreditarEconomia calcula a economia líquida dos avisos seguidos (decisão 3C).
// Só credita quando o próprio usuário limpa o contexto logo após o aviso;
// compactação automática e limpeza sem aviso nunca contam.
func (m *Medicao) CreditarEconomia(avisos []AvisoEmitido, limpezas []Limpeza) {
	porID := map[string]*conversa{}
	for _, c := range m.conversas {
		porID[c.id] = c
	}
	avisos = append([]AvisoEmitido(nil), avisos...)
	sort.SliceStable(avisos, func(a, b int) bool { return avisos[a].Quando.Before(avisos[b].Quando) })
	for i, a := range avisos {
		em := emitido{quando: a.Quando}
		ate := time.Time{} // um aviso novo na mesma conversa substitui o anterior
		for _, b := range avisos[i+1:] {
			if b.Conversa == a.Conversa {
				ate = b.Quando
				break
			}
		}
		if c := porID[a.Conversa]; c != nil {
			em.seguido = m.creditar(c, porID, a.Quando, ate, limpezas)
		}
		m.emitidos = append(m.emitidos, em)
	}
}

func (m *Medicao) creditar(c *conversa, porID map[string]*conversa, aviso, ate time.Time, limpezas []Limpeza) bool {
	var clear *Limpeza
	for i := range limpezas {
		if l := &limpezas[i]; l.De == c.id && !l.Quando.Before(aviso) && (clear == nil || l.Quando.Before(clear.Quando)) {
			clear = l
		}
	}
	antes, tarefas := -1, 0
	var seguintes []marco
	resumiu := false
	var quando time.Time
	for i, mk := range c.marcos {
		if clear != nil && mk.quando.After(clear.Quando) {
			break
		}
		depois := mk.quando.After(aviso)
		if depois && !ate.IsZero() && !mk.quando.Before(ate) {
			return false
		}
		switch mk.tipo {
		case marcoPedido:
			if mk.reg >= 0 {
				antes = mk.reg
			}
		case marcoTarefa:
			if depois {
				if tarefas++; tarefas > m.r.Aviso.TarefasSeguir {
					return false
				}
			}
		case marcoAuto:
			if depois {
				return false
			}
		case marcoManual:
			if depois {
				resumiu, seguintes, quando = true, c.marcos[i+1:], mk.quando
			}
		}
		if resumiu {
			break
		}
	}
	if !resumiu {
		if clear == nil || !ate.IsZero() && !clear.Quando.Before(ate) {
			return false
		}
		if n := porID[clear.Para]; n != nil {
			seguintes = n.marcos
		}
	}
	if antes < 0 {
		return false
	}
	velho := &m.registros[antes]
	cr := Credito{Conversa: c.id, Aviso: aviso.UTC(), Acao: "clear", Modelo: velho.modelo, Antes: velho.ctx, Depois: velho.ctx,
		PrecoLeitura: velho.pLeitura, PrecoSaida: velho.pSaida, RegrasV: m.r.Versao, PrecosEm: m.r.PrecosEm}
	if resumiu { // o resumo relê a conversa e escreve o texto novo
		s := m.r.Aviso.Resumo
		cr.Acao, cr.Resumo, cr.Quando = "compact", s, quando.UTC()
		velho.t.Economia -= (float64(velho.ctx)*velho.pLeitura + s*velho.pSaida) / 1e6
		velho.t.TokEconomia -= velho.ctx + int64(s)
	} else {
		cr.Quando = clear.Quando.UTC()
	}
	origem := sha256.New()
	marca := func(g *registro) {
		fmt.Fprintf(origem, "%s|%s|%d|%d|%v\n", g.quando.UTC().Format(time.RFC3339Nano), g.modelo, g.ctx, g.fresco, g.t.Tokens)
	}
	marca(velho)
	var reducao int64
	primeiro := true
	for _, mk := range seguintes {
		if mk.tipo == marcoManual || mk.tipo == marcoAuto {
			break
		}
		if mk.tipo != marcoPedido || mk.reg < 0 {
			continue
		}
		g := &m.registros[mk.reg]
		if primeiro { // o cache é refeito uma vez
			primeiro = false
			reducao = max(velho.ctx-g.ctx, 0)
			cr.Depois, cr.Fresco, cr.Acrescimo = g.ctx, g.fresco, max(g.pFresco-g.pLeitura, 0)
			g.t.Economia -= float64(g.fresco) * cr.Acrescimo / 1e6
		}
		g.t.Economia += float64(reducao) * g.pLeitura / 1e6
		g.t.TokEconomia += reducao
		if n := len(cr.Seguintes); n > 0 && cr.Seguintes[n-1].Preco == g.pLeitura {
			cr.Seguintes[n-1].Pedidos++
		} else {
			cr.Seguintes = append(cr.Seguintes, Leituras{g.pLeitura, 1})
		}
		marca(g)
	}
	cr.Gasto, cr.USD, cr.Tokens = cr.Refazer()
	cr.Referencia = hex.EncodeToString(origem.Sum(nil))
	m.creditos = append(m.creditos, cr)
	return true
}

// Perfil traz o que decide se o aviso serve a este usuário.
type Perfil struct {
	Pedidos  int64
	Longo    float64 // parcela do custo em contexto longo
	Economia float64 // saldo desde a data pedida
	Desde    int64   // pedidos desde a data pedida
}

// PerfilDesde calcula o perfil e o saldo do aviso a partir de uma data. O aviso é de um
// agente só: o uso dos outros não conta.
func (m *Medicao) PerfilDesde(t time.Time, agente string) (p Perfil) {
	var custo, longo float64
	for i := range m.registros {
		g := &m.registros[i]
		if o := m.conversas[g.conversa].origem; o != "" && o != agente {
			continue
		}
		p.Pedidos++
		custo += g.t.Custo
		longo += g.t.ContextoGrande
		if !t.IsZero() && !g.quando.Before(t) {
			p.Desde++
			p.Economia += g.t.Economia
		}
	}
	if custo > 0 {
		p.Longo = longo / custo
	}
	return p
}
