# Histórico

## 0.17.0 - 18/12/2026

Sistema operacional (decisão 49B) e responsável pelos dados.

- O plugin passa a mandar o sistema operacional e a arquitetura, como windows/amd64, na melhoria contínua (formato 2)
  e no time (formato 4). Nunca a versão do sistema nem o nome da máquina. Os avisos dizem isso. As versões dos avisos
  não mudam: a 0.16.0 não foi publicada.
- Painel: nova seção "Sistemas operacionais", com pessoas ativas por sistema, mínimo de pessoas e supressão
  complementar.
- Responsável pelos dados e titular dos direitos: AUTORIDADE.TECH DESENVOLVIMENTO DE SOFTWARE E TREINAMENTOS LTDA,
  CNPJ 56.911.490/0001-32, no aviso de privacidade e no NOTICE.
- Licença do núcleo (decisão 53B): FSL-1.1-ALv2 no lugar de Apache 2.0. O código continua público e auditável, mas
  não pode ser usado para oferecer um produto concorrente; cada versão vira Apache 2.0 dois anos depois de publicada.
- Decididas para depois do lançamento: relatórios oficiais das fornecedoras (50B, que responde a 42A) e extensão do
  Chrome só com sites de IA e verificação de instalação (51A).

## 0.16.0 - 18/12/2026

Índice público de eficiência (decisão 43L, com 46.1A, 46.2A, 46.3 B+A, 47A e 48 B+C).

- O aviso da melhoria contínua passa para a versão 2: diz que os dados servem à melhoria contínua e à performance do
  produto e entram num índice trimestral público, só com medianas de grupos de 10 instalações ou mais. O envio continua
  opcional (47A). Quem autorizou na versão 1 para de enviar até autorizar de novo.
- Cálculo no banco: por instalação, totais do trimestre; por célula, quartis e mediana. Mínimo de 10 instalações e
  regra de dominância (nenhuma com mais da metade dos pedidos ou do custo). Só entram instalações com o aviso 2.
- Cada edição é gerada pelo agendador, assinada com Ed25519 (manifesto com o SHA-256 do JSON e do CSV) e só aparece
  depois de publicada. Publicada, não muda mais.
- Página metron.agnostica.dev/indice: edições, filtro por função, faixa entre quartis e método.
- Dados auditáveis por pedido (48 B+C): a pessoa pede na página, confirma pelo e-mail e o pedido vai para aprovação em
  contato@agnostica.dev. Aprovado, os arquivos, a assinatura e o verificador vão por e-mail. Os links só agem com um
  toque no botão, para que leitores automáticos de e-mail não confirmem nem aprovem nada; o código fica depois do "#",
  que não chega a nenhum servidor. Pedidos ficam guardados por até 12 meses.
- Novo verificador independente, `verificador/verificar_indice.py`, só com a biblioteca padrão do Python. Método em
  docs/indice.md.
- Novo teste de ponta a ponta: `testes/indice_real.py`.

## 0.15.0 - 18/12/2026

Casos de uso e avaliação de impacto (decisão 43C, com 45.1B e 45.2C). A função B ficou para a versão europeia (44C).

- Cadastro de casos de uso no painel, com as perguntas da avaliação de impacto da ISO/IEC 42001: finalidade, quem pode
  ser afetado, dados, como a decisão é tomada, o que pode dar errado, impacto (avaliado pelo gestor), medidas,
  responsável e próxima revisão, em até 12 meses. O código não muda depois de criado. Encerrar tira o caso da lista do
  plugin; o gasto que chegar com o código passa a contar como sem caso. Tudo vai para o histórico e para o pacote.
- O PL 2338 e o regulamento europeu ficam fora do questionário até virarem regra estável (45.1B).
- Ligação do gasto ao caso (45.2C): `caso_de_uso = "CODIGO"` no metron.toml do repositório ou `metron caso CODIGO`
  na pasta, que vale também para as de dentro. Vale o do arquivo. Na máquina fica só um resumo irreversível da pasta.
  No início da conversa, o plugin lembra uma vez por dia, por pasta, quando ela não tem caso do time.
- O envio passa a levar o gasto por dia e por código de caso, com o nível de dados do metron.toml (formato 3).
  Nunca a pasta ou o projeto. O aviso de "time entrar" diz isso; a versão do aviso continua 2, porque a 0.14.0 não
  foi publicada.
- Painel: gasto dos últimos 30 dias por caso só com o mínimo de pessoas e supressão complementar. Sugestões a partir
  do que o metron vê: gasto sem caso, projetos com dados acima do declarado, impacto alto com decisão automática e
  revisão vencida.
- Novo teste de ponta a ponta: `testes/casos_real.py`.

## 0.14.0 - 18/12/2026

Governança no painel para pequenas e médias empresas (decisões 43A, 43D e 43E). O painel ainda não está no ar.

- Política de IA (43A): o gestor responde perguntas (ferramentas, contas, dados proibidos, revisão humana, quem aprova,
  como avisar incidente), revisa o texto e publica. Versões numeradas, até 10 por dia. O plugin recebe o texto com a
  impressão digital SHA-256, avisa no início da conversa uma vez por dia e registra a leitura com `metron time politica`,
  no extrato da pessoa (novo registro "ciencia"). O painel mostra só a contagem. Modelo de texto, não parecer jurídico.
- Orçamento por área (43D): valor mensal em dólares, gasto até ontem, previsão do mês e alerta por e-mail em 50%, 80% e 100%,
  uma vez por nível e mês. Alerta que falha volta na próxima rodada. Área abaixo do mínimo de pessoas não mostra números.
- Registro de incidentes (43E): possíveis incidentes automáticos, uma vez por dia, para modelo barrado por política de
  projeto (com quantos eram de projeto com dados pessoais ou sensíveis), uso fora da lista contratada, extrato alterado e
  orçamento ultrapassado. Só para grupos com o mínimo de pessoas; áreas pequenas só juntas. Registro manual, confirmação
  com responsável e prazo, descarte com motivo, encerramento com ação corretiva e prazo vencido em destaque.
  Encerrados saem após 12 meses. Ainda não cobre extensão não aprovada nem divergência com a fornecedora.
- O plugin passa a enviar ao time, por dia, quantas mensagens foram barradas ou avisadas e se o extrato está íntegro.
  Nunca o nome do projeto. O aviso de "time entrar" mudou (versão 2): quem já participa fica parado até rodar de novo
  `time entrar CONVITE`, ler e aceitar; o registro anterior é apagado e o envio repõe até 30 dias.
- Pacote de evidências com política, orçamentos e incidentes. Histórico registra publicação, alteração de orçamento e
  cada mudança de incidente.
- Novo teste de ponta a ponta: `testes/governanca_pme_real.py`.

## 0.13.0 - 18/12/2026

Núcleo aberto e tabela de preços aberta (decisões 43J e 43K). Nada foi publicado ainda: falta o titular dos direitos e o seu ok.

- Licença Apache 2.0 para o medidor, o extrato, o verificador e a tabela de preços. O painel e o servidor ficam de fora.
  `ferramentas/aberto.sh` monta a parte aberta, acrescenta a identificação da licença em cada arquivo Go, procura chaves
  esquecidas e roda os testes. Recusa montar enquanto o NOTICE não tiver o titular.
- Formato do extrato documentado (`docs/formato-extrato.md`), para qualquer pessoa escrever o próprio verificador.
- Verificador independente em Python, só com a biblioteca padrão (`verificador/verificar_extrato.py`): confere a sequência,
  as assinaturas Ed25519 e a ligação de cada selo com o extrato.
- Tabela de preços aberta: cada modelo diz de onde veio o preço e quando foi consultado. Um teste recusa preço sem fonte,
  sem data, zerado ou incoerente. Guia de contribuição em `docs/precos.md`. As regras de cálculo não mudaram (versão 6).
- README em inglês, guia de contribuição e política de segurança.

## 0.12.0 - 18/12/2026

Para engenheiros de IA (decisão 43, ordem aprovada em 17/12/2026). Tudo funciona no computador, sem o painel no ar.

- Política como código (43F): arquivo `metron.toml` no repositório, com modelos permitidos, nível de dados e extensões aprovadas.
  `metron politica criar` gera um modelo comentado; `metron verificar` confere o repositório na integração contínua
  (saída 0: de acordo; 1: fora da política; 2: arquivo ausente ou inválido).
- Projeto com dados sensíveis (43G): com `dados = "pessoais"` ou `"sensiveis"`, a lista de modelos é obrigatória e o plugin barra
  os demais na mensagem, na troca de modelo e na continuação. Nos outros níveis, só avisa, uma vez por conversa. Vale também em subpastas.
  A lista do time (37C) e a do projeto valem juntas. Arquivo inválido: avisa e não aplica nada.
- Inventário de servidores MCP e plugins (43H): `metron extensoes` lista o que está configurado no Claude Code e no Codex, marcando
  o que não está aprovado no projeto. Nunca mostra argumentos, variáveis nem senhas.
- Exportação OpenTelemetry (12D e 43I): `metron otel ligar --endereco URL` envia, uma vez por hora e só o que é novo,
  `gen_ai.client.token.usage` e `metron.cost` por ferramenta e modelo. Só https, ou http para um coletor na própria máquina.
  O padrão GenAI do OpenTelemetry ainda está em desenvolvimento: os nomes podem mudar.
- Cada bloqueio ou aviso de modelo fora da regra fica registrado no computador, com o nível de dados e sem o nome do projeto,
  para o registro de incidentes (43E).
- Teste do painel corrigido: banco, programa e teste usam o mesmo fuso, como em produção. Efeito conhecido: para quem
  está a leste de UTC, o dia encerrado aparece no painel algumas horas depois da virada local.

## 0.11.0 - 17/12/2026

O painel e o relatório por e-mail estão prontos, mas ainda não publicados.

- Nome: metron.agnostica.dev (decisões 40 e 41), sempre escrito como domínio. O comando é `metron`. Antes, gestaotokens.
- `instalar` migra a versão anterior: mantém o histórico, o extrato assinado, os limites e a barra de status. O caminho
  antigo continua funcionando por um atalho, para não parar automações e conversas abertas.
- As variáveis de ambiente passaram de `GESTAOTOKENS_` para `METRON_`.
- O encadeamento do extrato mantém o texto interno antigo: mudar invalidaria os registros já assinados.
- Painel do gestor, só com totais do time (decisões 12C e 13A).
- Licenças sem uso por área e simulação de plano fixo contra API (decisões 34A e 34C).
- Relatório semanal ou mensal por e-mail, com opção de cancelar (decisão 12).
- Entrar e sair de um time pelo programa.
- Totais a partir de 3 pessoas ativas (decisão 35A). O convite avisa que, em grupo pequeno, um colega pode deduzir o consumo de outro.
- Agnóstica (agnostica.dev) como marca da empresa (decisão 36B).
- Modelos contratados (decisão 37): regra oficial para a TI (A), uso fora da lista em totais (B) e barreira do plugin no Claude Code (C). O gestor liga cada uma.
- Governança (decisões 38C e 39 A a D): inventário de ferramentas e modelos, exceções com prazo por área, metas do time com revisão,
  histórico de decisões e pacote de evidências. `selo arquivo` sela qualquer arquivo com data na blockchain.
- Corrigido antes de publicar: "uso fora da lista" permitia descobrir, por subtração, o gasto de uma pessoa.

Falta da decisão 12: a exportação por OpenTelemetry (12D).
Não aprovadas, não reintroduzir: 39G (registro de conversas por pessoa) e 39H (leitura da mensagem).
Não aprovada, não reintroduzir: 37D, servidor intermediário entre a pessoa e o modelo.

## 0.10.0 - 17/12/2026

- Bloqueios por limite atingido, com o que foi gasto antes (decisão 31B). Sempre ativo.
- Limite do plano: quanto resta, previsão e aviso antes de acabar (decisão 31A). Ligado pelo usuário.
- Tempo de resposta por tamanho de contexto (decisão 32A).
- Windows: programa instalado com .exe, ganchos sem interpretador e troca do programa em uso. Falta testar em um Windows real.

Não aprovadas, não reintroduzir: 32B, 32C e toda a decisão 33 (Cursor e Copilot: nenhuma opção tem risco aceitável).

## 0.9.0 - 17/12/2026

- Melhoria contínua: autorização, envio uma vez por dia, função declarada, revogação com exclusão (decisões 5C, 8A, 9C).
- Servidor de coleta no Supabase, em São Paulo (decisão 27A). Publicação: grupo convidado, depois público, depois diretório (28).
- Dados guardados por até 12 meses (decisão 29B). Recebimento por função no Supabase (decisão 30A).
- Este plugin e o QAgente são produtos independentes.
- Corrigido: falha do selo aparecia só no relatório HTML; agora aparece também no terminal.

## 0.8.0 - 16/12/2026

- Automações: custo por execução e por sucesso, no relatório e no extrato (decisão 25A).
- Limites com ação escolhida pelo usuário: avisar, impedir ou trocar de modelo (decisão 26).
- Alertas durante a execução: limite, repetição sem progresso e custo fora do normal.
- Em automações, o aviso de conversa cara não aparece: ninguém o leria.

Falta da decisão 25: o receptor de OpenTelemetry (25B), para outros agentes.
Não aprovada, não reintroduzir: 26C, parar uma execução em andamento.

## 0.7.0 - 16/12/2026

- Pergunta se a etapa terminou quando o agente para (decisão 24B), pela regra 17B.
- Avisa ao retomar uma conversa depois de uma pausa que fez o cache expirar (decisão 21D).
- O aviso de conversa cara continua: todo caso da regra 7C ainda avisa.

Limite: com a conversa aberta, o Claude Code não dá como avisar na volta antes do próximo pedido.
Corrigido um engano da proposta 21D: depois da pausa, o /compact também paga a releitura cheia. Só o
/clear escapa dela. A mensagem mostra os três custos.

Não aprovadas, não reintroduzir: 24A (durante a tarefa), 24C (parar o agente) e 24D (botão).
Selo na blockchain confirmado com os servidores reais em 16/12/2026; falta ver o bloco.

## 0.6.0 - 16/12/2026

- Lê também os logs do Codex (decisão 20C). Preços da OpenAI consultados em 16/12/2026.
- Auditoria: o preço por faixa passou a ser conferido, e o relatório diz por que uma conversa não foi.
- O aviso do Claude Code não considera o uso de outros agentes.

Uso real da 0.5.0: com a 19A, dividir em momento seguro renderia de US$ 4,06 a 8,26 (5 divisões em
4 tarefas). De 132 resultados escondidos, 11 eram falhas registradas como sucesso.
O Codex foi testado com o programa verdadeiro e um servidor simulado. Falta confirmar com uso real.

## 0.5.0 - 16/12/2026

- Extrato auditável, encadeado e assinado (decisões 3C e 23A). O histórico sobrevive ao log apagado.
- Comando `conferir`: refaz todas as contas.
- Auditoria da fornecedora (decisão 22A).
- Selo opcional na blockchain do Bitcoin (decisão 23B), desligado até o usuário ligar.
- Todo número traz o rótulo medido, estimado ou simulado.

Não aprovadas: 22B, 22C e 22D; 23C e 23D.
Ainda não testado: os servidores reais do OpenTimestamps, sem acesso no ambiente de desenvolvimento.
Testado com servidores simulados, com uma prova real do bloco 912095 e com a ferramenta oficial.

## 0.4.2 - 16/12/2026

- Lê o resumo do teste quando o código de saída fica escondido (decisão 19A). Só na simulação.
- Reconhece `node --test`, que antes não contava como teste.
- Corrigido: `git commit ... | tail` contava como commit feito mesmo quando o commit falhava.

Testado com 60 saídas reais e todos os cortes possíveis do fim: nenhuma falha virou aprovação.
Sem formato testado, não contam: PHPUnit, RSpec, Gradle, .NET e Flutter.

Uso real da 0.4.1: 2 momentos seguros e 131 escondidos; a regra 17B renderia de US$ 9,43 a 21,17 neles.

## 0.4.1 - 16/12/2026

- Diagnóstico da divisão, no texto da medição. Só leitura; nenhuma regra mudou.
- Corrigido na simulação: conteúdo retirado que o cache já tinha perdido vale o preço de escrita,
  não o de leitura. Antes a economia saía menor que a real.

Uso real da 0.4.0: 58 tarefas grandes, 2 com momento seguro, economia entre US$ -0,92 e US$ 0,11.

## 0.4.0 - 16/12/2026

- Simulação da divisão de tarefas grandes (decisões 16A e 17B). Nada é alterado.
- O aviso e o cálculo do custo não mudaram.
- A decisão 14B não foi aprovada: nada é feito sem confirmação do usuário.

Descoberto nos testes: com `teste | tail`, o Claude Code registra sucesso mesmo quando o teste
falha. Esses casos não contam como momento seguro.

Rejeitado, não reintroduzir: nota de passagem em cadeia entre conversas (18A).

## 0.3.0 - 16/12/2026

Etapa 3 e contador da etapa 4. Falta o A/B, que depende de chave de API.

- Aviso de contexto longo pelo ponto de equilíbrio de custo (decisão 7C).
- Contador de economia líquida (decisão 3C), com o rótulo "estimada, não calibrada".
- Instalação e remoção do plugin por um comando.
- /compact e /clear não contam mais como tarefa.

Confirmado em uso real: total igual ao cobrado pelo agente, 0 conversas medidas acima.

Corrigido antes da entrega: o aviso podia se perder quando o Claude Code ainda não tinha gravado
a última resposta no log. Agora espera até 1,5 segundo.

## 0.2.0-etapa.2 - 16/12/2026

- Pedidos internos do agente em linha própria (decisão 10A): o total passa a ser o cobrado pelo
  agente. O custo medido no log não mudou. Sem registro do agente, a conversa aparece com aviso.
- Causa dos 3,18% confirmada: resumos de compactação e sugestões automáticas não vão ao log.
- Relatório HTML local (etapa 2): hoje, 7 dias, 30 dias e tudo; tarefas, conversas, projetos,
  modelos e saídas de comando.
- `--dias N` conta dias de calendário, igual ao relatório.
- Nomes de projeto sem o caminho da pasta pessoal.

Corrigido antes da entrega: conversa cobrada pelo agente, mas sem nenhum pedido no log, ficava
fora do total.

Rejeitado, não reintroduzir: estimar cada pedido interno ou ratear entre tarefas (10C e 10D).

## 0.1.1-etapa.1 - 16/12/2026

Só diagnóstico; o cálculo do custo não mudou.

- Conferência detalhada por tipo de token e por conversa, sem nomes no arquivo.
- Motivo: em uso real, a medição ficou 3,18% abaixo do registro do Claude Code (limite: 1%).
- Reproduzido: pedidos internos (título da conversa e `/compact`) são cobrados, mas não vão ao log.

## 0.1.0-etapa.1 - 16/12/2026

Etapa 1 da especificação: núcleo em Go, adaptador do Claude Code e medição.

- Custo por tipo de token, modelo, projeto, dia, conversa e tarefa.
- Conferência com o custo registrado pelo próprio agente.
- Custo evitável em duas faixas: firme e estimado.
- Saídas de comando mais caras, só com o nome do programa (decisão 6F).
- Simulação da compactação sem perda; nenhuma saída é alterada (decisão 6F).

Corrigido antes da entrega: leitura de 500 MB levava 9,3 s, acima do limite de 5 s, porque a
biblioteca padrão relê o JSON a cada nível. Trocada por leitura de passagem única: 1,9 s.

Rejeitado, não reintroduzir: cortar a saída, reescrever o comando ou orientar o agente
(decisões 6A, 6B e 6C, por risco ao resultado).
