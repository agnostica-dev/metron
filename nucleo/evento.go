// SPDX-License-Identifier: FSL-1.1-ALv2

package nucleo

import (
	"math"
	"time"
)

// Tipos de evento que um adaptador entrega ao núcleo, na ordem do log.
type Tipo int

const (
	Usuario   Tipo = iota // mensagem do usuário; Tarefa diz se abre uma tarefa
	Chamada               // pedido ao modelo
	Resultado             // resultado de ferramenta
	Compactou             // o histórico foi resumido
	Etapa                 // um comando provou, ou não, o fim de uma etapa
)

// Hash identifica um conteúdo sem guardá-lo.
type Hash [12]byte

// Conclusao diz se um comando, ao terminar bem, marca o fim seguro de uma etapa.
type Conclusao int

const (
	NaoConclui Conclusao = iota
	Conclui              // teste aprovado ou commit feito
	Incerto              // o resultado real fica escondido, como em "teste | tail"
)

// Prova é o que a saída do comando mostra quando o código de saída fica escondido (decisão 19A).
type Prova int

const (
	NaoLido      Prova = iota
	Aprovado           // aprovação explícita e nenhum sinal de falha
	Reprovado          // há sinal de falha
	SemResumo          // o resumo não aparece ou o formato não é conhecido
	Filtrado           // um filtro pode ter escondido a falha
	VariosTestes       // laço ou vários testes: uma falha pode não aparecer
	NProvas
)

// Ferramenta é uma chamada de ferramenta feita em um pedido.
type Ferramenta struct {
	ID      string
	Hash    Hash
	Comando string    // programa executado, sem argumentos; vazio se não for comando
	Conclui Conclusao // o que o comando prova, se terminar bem
}

// Pedido traz só números e identificadores; nunca texto da conversa.
type Pedido struct {
	ID, Modelo                                    string
	Quando                                        time.Time
	Entrada, Saida, Escrita5m, Escrita1h, Leitura int64
	Rapido                                        bool
	// Espera vai do que o modelo recebeu até o fim da resposta; zero se não der para saber.
	Espera      time.Duration
	Ferramentas []Ferramenta
}

// Contexto é tudo o que o modelo leu no pedido.
func (p *Pedido) Contexto() int64 { return p.Entrada + p.Escrita5m + p.Escrita1h + p.Leitura }

// Evento é a unidade neutra de log.
type Evento struct {
	Prova        Prova
	Conclui      Conclusao // em Etapa, o que o comando prova
	Tipo         Tipo
	Quando       time.Time
	Tarefa       bool
	Erro         bool // a ferramenta terminou com erro
	Automatica   bool // compactação feita pelo agente, sem pedido do usuário
	Pedido       *Pedido
	FerramentaID string
	Conteudo     Hash
	Tokens       int64 // estimativa do resultado
	Poupaveis    int64 // tokens que a compactação sem perda pouparia (simulação)
}

// CustoDoAgente é o custo que o próprio agente registrou para a conversa.
type CustoDoAgente struct{ PorModelo map[string]UsoDoAgente }

func (c *CustoDoAgente) custo() (v float64) {
	for _, u := range c.PorModelo {
		v += math.Abs(u.USD)
	}
	return v
}

// UsoDoAgente traz os tokens na ordem das classes de Totais.
type UsoDoAgente struct {
	USD    float64
	Tokens [nClasses]int64
	Buscas int64 // buscas na web, cobradas à parte
}

// Leitura é o conteúdo de um arquivo de log.
type Leitura struct {
	Principal int        // posição da conversa principal em Fios, ou -1
	Fios      [][]Evento // conversa principal e, se houver, subagentes
	Custo     *CustoDoAgente
	// Cobrado é o total de tokens informado pelo agente que não registra valor em dólar.
	Cobrado *[nClasses]int64
	// Pasta é onde o agente rodou; só liga a conversa à execução e nunca é guardada.
	Pasta string
	// SemTela: rodou por script ou agendamento, sem ninguém na conversa.
	SemTela bool
	// Bloqueios são as horas em que a fornecedora recusou por limite do plano.
	Bloqueios []time.Time
	// Limites são as leituras do limite do plano presentes no log.
	Limites   []Amostra
	Ilegiveis int
}

// Fonte é um arquivo de log localizado por um adaptador.
type Fonte struct {
	Caminho, Projeto, Conversa string
	Subagente                  bool
	Agente                     string // quem gravou o log, quando há mais de um
}

// Adaptador traduz os logs de um agente para eventos neutros.
type Adaptador interface {
	Nome() string
	Fontes() ([]Fonte, error)
	Ler(Fonte) (*Leitura, error)
}
