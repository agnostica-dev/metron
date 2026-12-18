// SPDX-License-Identifier: FSL-1.1-ALv2

// Package local guarda, na máquina do usuário, os avisos emitidos e o estado do
// módulo. Só números, datas e identificadores de conversa; nunca texto.
package local

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"metron.agnostica.dev/nucleo"
)

// Tipos de evento.
const (
	Aviso        = "aviso"
	FimClear     = "fim_clear"
	Inicio       = "inicio_clear"
	Avaliado     = "avaliado"
	Desligado    = "desligado"
	Ligado       = "ligado"
	SeloLigar    = "selo_ligado"
	SeloDesligar = "selo_desligado"
	Ligacao      = "execucao" // a conversa pertence a uma execução de automação
	AvisoLimite  = "aviso_limite"
	ForaDaRegra  = "fora_da_regra" // modelo fora da lista do time ou do projeto: barrado ou avisado
)

// Evento é uma linha de eventos.jsonl.
type Evento struct {
	Tipo     string    `json:"tipo"`
	Quando   time.Time `json:"quando"`
	Conversa string    `json:"conversa,omitempty"`
	Pasta    string    `json:"pasta,omitempty"` // resumo irreversível da pasta, para ligar as duas pontas do /clear
	Contexto int64     `json:"contexto,omitempty"`
	Tarefa   int64     `json:"tarefa,omitempty"`
	Motivo   string    `json:"motivo,omitempty"`
	Execucao string    `json:"execucao,omitempty"`
	Janela   string    `json:"janela,omitempty"`  // limite avisado: agente, duração e renovação
	Momento  string    `json:"momento,omitempty"` // "volta" quando o aviso veio depois de uma pausa
	Nivel    string    `json:"nivel,omitempty"`   // nível de dado do projeto; nunca o nome dele
}

// Estado é recalculado de tempos em tempos a partir dos logs.
type Estado struct {
	CalculadoEm time.Time `json:"calculado_em"`
	Pedidos     int64     `json:"pedidos"`
	Longo       float64   `json:"parcela_contexto_longo"`
}

// Pasta é a pasta do módulo.
type Pasta struct{ Dir string }

// PastaAntiga é a de até a 0.10.0. O instalar a renomeia.
const (
	PastaAtual  = ".metron"
	PastaAntiga = ".gestaotokens"
)

// Abrir localiza ~/.metron, sem criar nada. Antes da migração, usa a pasta antiga: o histórico
// e o extrato nunca ficam divididos em dois lugares.
func Abrir() (*Pasta, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	nova, antiga := filepath.Join(h, PastaAtual), filepath.Join(h, PastaAntiga)
	if _, err := os.Stat(nova); errors.Is(err, fs.ErrNotExist) {
		if i, err := os.Stat(antiga); err == nil && i.IsDir() {
			return &Pasta{antiga}, nil
		}
	}
	return &Pasta{nova}, nil
}

func (p *Pasta) arq(n string) string { return filepath.Join(p.Dir, n) }

// Gravar acrescenta um evento em uma única escrita, segura entre conversas paralelas.
func (p *Pasta) Gravar(e Evento) error { return p.acrescentar("eventos.jsonl", e) }

func (p *Pasta) acrescentar(nome string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(p.arq(nome), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

// Eventos lê tudo, em ordem de data. Linhas quebradas são contadas, não escondidas.
func (p *Pasta) Eventos() (es []Evento, quebradas int, err error) {
	f, err := os.Open(p.arq("eventos.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		var e Evento
		if json.Unmarshal(s.Bytes(), &e) != nil || e.Tipo == "" {
			quebradas++
			continue
		}
		es = append(es, e)
	}
	sort.SliceStable(es, func(a, b int) bool { return es[a].Quando.Before(es[b].Quando) })
	return es, quebradas, s.Err()
}

// Estado devolve o último cálculo; zero se não existir.
func (p *Pasta) Estado() (e Estado) {
	if b, err := os.ReadFile(p.arq("estado.json")); err == nil {
		_ = json.Unmarshal(b, &e)
	}
	return e
}

// SalvarEstado troca o arquivo de uma vez.
func (p *Pasta) SalvarEstado(e Estado) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(p.Dir, "estado-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), p.arq("estado.json"))
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// RegistrarFalha guarda o erro para o relatório mostrar.
func (p *Pasta) RegistrarFalha(err error) {
	_ = p.acrescentar("falhas.jsonl", map[string]any{"quando": time.Now().UTC(), "erro": err.Error()})
}

// Falhas conta as falhas registradas nos últimos 30 dias e devolve a última.
func (p *Pasta) Falhas(agora time.Time) (n int, ultima string) {
	f, err := os.Open(p.arq("falhas.jsonl"))
	if err != nil {
		return 0, ""
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		var x struct {
			Quando time.Time `json:"quando"`
			Erro   string    `json:"erro"`
		}
		if json.Unmarshal(s.Bytes(), &x) == nil && agora.Sub(x.Quando) < 30*24*time.Hour {
			n, ultima = n+1, x.Erro
		}
	}
	return n, ultima
}

// Creditar liga os eventos guardados à medição.
func Creditar(m *nucleo.Medicao, es []Evento) {
	var as []nucleo.AvisoEmitido
	var ls []nucleo.Limpeza
	for i, e := range es {
		switch e.Tipo {
		case Aviso:
			as = append(as, nucleo.AvisoEmitido{Conversa: e.Conversa, Quando: e.Quando})
		case FimClear:
			for _, f := range es[i+1:] {
				if f.Quando.Sub(e.Quando) > 30*time.Second {
					break
				}
				if f.Tipo == Inicio && f.Pasta == e.Pasta && f.Conversa != e.Conversa {
					ls = append(ls, nucleo.Limpeza{De: e.Conversa, Para: f.Conversa, Quando: e.Quando})
					break
				}
			}
		}
	}
	m.CreditarEconomia(as, ls)
}

// SeloLigado diz se o usuário ligou o selo de data. Vem desligado.
func SeloLigado(es []Evento) (l bool) {
	for _, e := range es {
		switch e.Tipo {
		case SeloLigar:
			l = true
		case SeloDesligar:
			l = false
		}
	}
	return l
}

// Situacao diz se o aviso está ligado e por quê.
type Situacao struct {
	Ligado bool
	Desde  time.Time // início da avaliação atual
	Motivo string
}

// SituacaoDe percorre os eventos de ligar, desligar e avaliar.
func SituacaoDe(es []Evento) Situacao {
	s := Situacao{Ligado: true}
	for _, e := range es {
		switch e.Tipo {
		case Ligado:
			s = Situacao{Ligado: true, Desde: e.Quando}
		case Desligado:
			s = Situacao{Motivo: e.Motivo, Desde: e.Quando}
		case Avaliado:
			s.Desde = e.Quando
		case Aviso:
			if s.Ligado && s.Desde.IsZero() {
				s.Desde = e.Quando
			}
		}
	}
	return s
}

// Avaliar aplica a regra dos 200 pedidos: sem saldo positivo, o aviso se desliga.
func (p *Pasta) Avaliar(m *nucleo.Medicao, es []Evento, r *nucleo.Regras, agora time.Time) error {
	s := SituacaoDe(es)
	pf := m.PerfilDesde(s.Desde, "Claude Code")
	if err := p.SalvarEstado(Estado{agora, pf.Pedidos, pf.Longo}); err != nil {
		return err
	}
	if !s.Ligado || s.Desde.IsZero() || pf.Desde < r.Aviso.Referencia {
		return nil
	}
	// Sem nenhum aviso no trecho, não há o que avaliar.
	houve := false
	for _, e := range es {
		houve = houve || e.Tipo == Aviso && !e.Quando.Before(s.Desde)
	}
	if !houve {
		return p.Gravar(Evento{Tipo: Avaliado, Quando: agora})
	}
	if pf.Economia <= 0 {
		return p.Gravar(Evento{Tipo: Desligado, Quando: agora,
			Motivo: fmt.Sprintf("sem economia em %d pedidos", pf.Desde)})
	}
	return p.Gravar(Evento{Tipo: Avaliado, Quando: agora})
}
