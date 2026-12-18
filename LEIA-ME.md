# metron.agnostica.dev 0.17.0

Mede o custo de tokens a partir dos logs locais do agente. Somente leitura, sem rede.

## Uso

```
chmod +x ~/metron-0.17.0 && ~/metron-0.17.0 instalar && ~/metron-0.17.0
```

Quem tem a versão anterior (gestaotokens) usa o mesmo comando: o histórico é mantido.

Opções: `--dias N`, `--projeto TEXTO`, `--json` (todos os números, com nomes), `--versao`.

Cada execução grava dois arquivos na pasta pessoal:

- `relatorio-tokens.html`: relatório completo, com nomes dos projetos. Abre no navegador, sem rede.
- `medicao-tokens.txt`: resumo sem nomes de projeto, conversa ou comando, para compartilhar.

## Aviso e economia

`instalar` põe o aviso no Claude Code, como plugin. `desinstalar` remove. `aviso ligar`,
`aviso desligar` e `aviso situacao` controlam o aviso.

- Avisa quando reler o contexto por mais 10 pedidos custa mais que resumir e recomeçar.
- Aparece só para o usuário, uma vez por tarefa. Nada é limpo sozinho.
- Só credita economia quando o usuário usa /compact ou /clear até a tarefa seguinte ao aviso.
- Desliga sozinho se, em 200 pedidos, não houver saldo positivo.
- `METRON_SO_MEDIR=1` desliga o aviso durante as análises do QAgente.
- Guarda em `~/.metron` só números, datas e identificadores de conversa.

## Simulação da divisão de tarefas

Só lê os logs. Mostra em quais tarefas grandes dividir compensaria, se havia um momento seguro
(teste aprovado ou commit feito) e quanto seria economizado, já com o custo de recomeçar.
Em teste seguido de `| tail`, `;` ou `|| true`, o Claude Code registra sucesso mesmo com falha. Nesses
casos, vale o resumo escrito pela ferramenta de teste: só conta com aprovação explícita e nenhum
sinal de falha. Formatos lidos: pytest, unittest, jest, vitest, mocha, node --test, Playwright, Go,
Cargo, CTest, Maven e tox, além da linha que o git escreve no commit. Os demais não contam.

### Diagnóstico da divisão

Compara a regra atual com a melhor escolha possível, calculada já sabendo o que veio depois, em
quatro hipóteses de momento. Separa as causas: falta de momento seguro, regra ruim ou pouco a economizar.

## Agentes

O programa encontra sozinho os logs de cada agente e soma tudo em um relatório.

| Agente | Medição | Aviso de conversa cara |
|---|---|---|
| Claude Code | Sim | Sim |
| Codex | Sim | Ainda não |

No Codex, as faixas de preço além da padrão e da rápida aparecem sem preço, e logs compactados (`.zst`)
ficam fora. Os dois casos geram aviso.

## Quando o plugin pergunta

Só mostra uma mensagem. Nunca para o agente, não gasta tokens e não faz nada sozinho.

- **Quando o agente termina**, se recomeçar custar menos que continuar no mesmo ritmo da etapa. Uma vez
  por tarefa. Mostra também se o último teste ou commit deu certo.
- **Ao retomar uma conversa (`--resume` ou `--continue`) depois de uma pausa**, se o cache expirou. Uma vez por pausa.
- Com o último teste reprovado, só avisa se a conversa já estiver muito cara, e pede para terminar a correção antes.

Desligar: `~/.metron/bin/metron aviso desligar`.

## Automações

Ponha `rodar --nome NOME --` na frente do comando que já existe. A entrada, a saída e o código de saída
continuam os mesmos.

```
~/.metron/bin/metron rodar --nome relatorio -- claude -p "gere o relatório"
~/.metron/bin/metron automacao limite relatorio --dia 5 --mes 50 --acao impedir
```

| Ação | O que acontece quando o limite do dia ou do mês já foi atingido |
|---|---|
| `avisar` (padrão) | A execução segue, com aviso |
| `impedir` | A próxima execução não começa; código de saída 75 |
| `trocar --modelo M` | A próxima execução usa o modelo mais barato, que pode mudar a qualidade |

- Uma execução em andamento nunca é interrompida e pode passar do limite. Para isso, o Claude Code tem
  o limite próprio `--max-budget-usd`.
- `--execucao` só avisa, durante a execução. Também avisa repetição sem progresso e custo a partir de 5
  vezes o típico (mediana, com pelo menos 5 execuções).
- Sem conseguir conferir o gasto anterior, o programa avisa e deixa rodar.
- Duas execuções do Codex ao mesmo tempo na mesma pasta: o custo aparece como incerto.
- O nome que você dá à automação fica no extrato, no seu computador.

## Limites do plano e tempo de resposta

O relatório mostra, sem ligar nada:

- cada bloqueio por limite atingido e o que foi gasto nas 5 horas anteriores;
- no Codex, quanto do limite já foi usado e a previsão de quando acaba;
- o tempo de resposta por tamanho de contexto, com pelo menos 20 respostas curtas em cada faixa.

No Claude Code, o percentual só chega pela barra de status, e só nos planos Pro, Max e Ultra. Para
mostrar e ser avisado antes de acabar:

```
~/.metron/bin/metron limites ligar           # avisa a partir de 80%
~/.metron/bin/metron limites ligar --em 60   # ou da porcentagem que você escolher
~/.metron/bin/metron limites desligar
```

Ligar muda só a barra de status em `~/.claude/settings.json`. Se você já usa uma, ela continua aparecendo, e
desligar devolve a anterior. O aviso também vem quando a previsão é acabar em até 60 minutos, uma vez por janela.
A previsão supõe que o ritmo da última hora continue.

## Melhoria contínua (opcional)

O envio vem desligado. Só é ligado se a pessoa ler o aviso e escrever `sim`, e pode ser desfeito a qualquer momento.

```
~/.metron/bin/metron dados autorizar    # mostra o aviso, um exemplo exato e pergunta
~/.metron/bin/metron dados ver          # mostra tudo o que seria enviado
~/.metron/bin/metron dados revogar      # para o envio e apaga os dados enviados
```

- Sai da máquina: totais por dia e por modelo, padrão de consumo, função declarada, versões e um código sorteado.
- Nunca sai: código, conversas, comandos, projetos, caminhos, nome e e-mail. Modelo fora da tabela de preços sai como `outro`.
- Sem internet, a revogação para o envio na hora e a exclusão é repetida até o servidor confirmar.

O servidor fica em `coleta/supabase`: um banco e uma função, em São Paulo. A função recusa qualquer campo
fora do combinado, guarda só a impressão digital do código e não grava o endereço de quem envia.

## Política de IA do repositório

Para engenheiros de IA: a regra fica no próprio repositório, no arquivo `metron.toml`, e é revisada como código.

```
metron politica criar      # cria um metron.toml comentado nesta pasta
metron politica            # mostra que política vale nesta pasta
metron verificar [pasta]   # confere o repositório; use na integração contínua
metron extensoes           # servidores MCP e plugins configurados nesta máquina
```

Exemplo:

```toml
modelos = ["claude-sonnet-5-5", "gpt-5"]
dados = "pessoais"          # publicos, internos, pessoais ou sensiveis
# acao = "avisar"           # ausente: barrar com dados pessoais ou sensiveis; avisar nos demais
[extensoes]
aprovadas = ["github"]
```

- O plugin do Claude Code aplica a regra na mensagem, na troca de modelo e na continuação, também nas subpastas.
- `verificar` confere o modelo padrão em `.claude/settings.json` e `.codex/config.toml` e as extensões em `.mcp.json`,
  `.claude/settings.json` e `.codex/config.toml`. Não usa rede nem chave. Saída 0: de acordo; 1: fora da política; 2: arquivo ausente ou inválido.
- No GitHub Actions, depois de baixar o programa: `- run: ./metron verificar`.
- Arquivo inválido não bloqueia ninguém: o plugin avisa no início da conversa e não aplica nada.
- O Codex não aceita esse tipo de barreira: nele, a regra vale pelo `verificar` e pelo modelo padrão do `.codex/config.toml`.

## OpenTelemetry

```
metron otel ligar --endereco https://otlp.exemplo.com --cabecalho "Authorization=Bearer CHAVE"
metron otel            # situação e o que sai
metron otel enviar     # envia agora
metron otel desligar
```

Envia por OTLP/HTTP em JSON, uma vez por hora e só o que é novo, `gen_ai.client.token.usage` (tokens por pedido) e
`metron.cost` (custo em dólar), por ferramenta e modelo. Nunca conversa, projeto, pasta ou nome. A chave fica só
neste computador, em arquivo legível apenas pela pessoa.

## Painel do gestor

O gestor cria a conta no painel com e-mail, código e verificação em duas etapas, cria áreas e passa o convite de cada uma.
Quem recebe o convite:

```
~/.metron/bin/metron time entrar CONVITE   # mostra quem vê, o que é enviado e pergunta
~/.metron/bin/metron time ver              # mostra tudo o que é enviado
~/.metron/bin/metron time politica         # lê a política de IA do time e registra que leu
~/.metron/bin/metron caso CODIGO           # liga o gasto desta pasta a um caso de uso do time
~/.metron/bin/metron time sair             # para o envio e apaga os dados
```

- O gestor só vê totais, e só de grupos com o mínimo de pessoas ativas. Grupo menor também sai do total, para não ser descoberto por subtração.
- O time usa outro código e outra autorização: nada o liga à melhoria contínua.
- O gestor pode definir os modelos contratados. Se ele pedir, o plugin barra no Claude Code as mensagens novas e as
  trocas para outro modelo; nunca interrompe um trabalho em andamento. A lista é atualizada a cada envio, em até um
  dia de uso. Sem tela (`claude -p`) ou logo após `/clear`, a primeira mensagem pode passar. Não vale para o Codex, nem
  para quem remove o plugin: para isso, o painel gera a regra oficial do Claude Code, aplicada pela TI.
- Exceção: libera um modelo fora da lista para uma área, com motivo e prazo de até 90 dias.
- Metas são do time, nunca de uma pessoa. Cada revisão guarda as metas e os números do dia.
- O histórico registra cada decisão do gestor, por até 12 meses. Quem grava é o banco; o painel não altera.
- O pacote de evidências é um arquivo só, com totais, decisões, metas e revisões. Apoia uma auditoria; não é certificado.
  Para provar a data: `~/.metron/bin/metron selo arquivo NOME`. Horas depois, o mesmo comando completa e confere.
- "Sem uso pelo plugin" compara as licenças informadas pelo gestor com as instalações ativas. É indício, não prova.
- A simulação de plano fixo contra API usa o preço informado pelo gestor e os últimos 30 dias.
- Política de IA: o painel monta o texto a partir de perguntas e o gestor revisa antes de publicar. Cada pessoa recebe
  o texto no plugin, com aviso uma vez por dia até ler, e registra que leu com `time politica`. O registro fica no extrato
  dela, com a impressão digital do texto; o gestor vê só quantas pessoas leram. Não é parecer jurídico.
- Orçamento por área: gasto do mês até ontem e previsão no ritmo atual. E-mail ao gestor em 50%, 80% e 100%.
  Área com menos pessoas que o mínimo não mostra números nem gera alerta.
- Incidentes: o painel abre um possível incidente, uma vez por dia, quando vê mensagens barradas por modelo fora da
  política de projeto, uso fora da lista contratada, extrato alterado numa instalação ou orçamento ultrapassado.
  Mostra a área, nunca a pessoa. Áreas pequenas só aparecem juntas, como "time inteiro", se juntas tiverem o mínimo.
  O gestor confirma (responsável e prazo) ou descarta (motivo), e pode registrar à mão. Tudo vai para o histórico.
  Ainda não abre incidente para extensão não aprovada nem para divergência com a fornecedora.
- Casos de uso e impacto: o gestor cadastra cada caso com as perguntas da avaliação de impacto da ISO/IEC 42001
  (finalidade, quem é afetado, dados, como a decisão é tomada, o que pode dar errado, medidas, responsável e próxima
  revisão) e avalia o impacto. O gasto se liga ao caso por `caso_de_uso = "CODIGO"` no metron.toml do repositório ou por
  `metron caso CODIGO` na pasta; vale o do arquivo. Sai só o código e o nível de dados do metron.toml. O painel mostra
  o gasto por caso só com o mínimo de pessoas; casos pequenos aparecem juntos, e se juntos não chegarem ao mínimo, some
  também o menor dos visíveis, para nada sobrar por subtração. Sugestões: gasto sem caso, dados acima do declarado,
  impacto alto com decisão automática e revisão vencida. Apoia a ISO/IEC 42001; não é certificação.
- Índice público de eficiência: a cada trimestre, medianas e quartis de custo, tokens, cache e economia por pedido,
  por agente, modelo e função. Só células com 10 instalações ou mais e sem nenhuma com mais da metade do uso. Página em
  metron.agnostica.dev/indice; os arquivos assinados vão por e-mail a quem pedir, depois da confirmação do e-mail e da
  sua aprovação. Método em docs/indice.md. O aviso da melhoria contínua passou para a versão 2, que inclui o índice.
- Sistema operacional: a melhoria contínua e o time recebem só o par sistema/arquitetura, como windows/amd64, nunca a
  versão do sistema nem o nome da máquina. O painel mostra quantas pessoas ativas usam cada sistema, com o mínimo de
  pessoas; sistemas com poucas pessoas aparecem juntos ou somem.

## Auditoria

Todo número traz o rótulo: medido, estimado ou simulado.

Para conferir o extrato sem confiar no metron: `python3 verificador/verificar_extrato.py ~/.metron`. O formato está em `docs/formato-extrato.md`.

- **Extrato** (`~/.metron/extrato.jsonl`): economias com a conta aberta, consumo de cada dia e
  auditoria da fornecedora. Os registros são encadeados e assinados. Guarda só números, datas e o
  identificador da conversa; nunca texto, nome de projeto ou caminho. Continua valendo depois que o
  Claude Code apaga os logs.
- **Conferir**: `~/.metron/bin/metron conferir` refaz todas as contas e mede de novo o que ainda está no log.
- **Auditoria da fornecedora**: compara os registros dela entre si e com a tabela de preços. Aponta
  divergência; não prova que o número é verdadeiro.
- **Selo na blockchain** (opcional, vem desligado): `~/.metron/bin/metron selo ligar`. Uma vez por dia, envia só
  uma impressão digital embaralhada a servidores públicos do OpenTimestamps. O selo prova que o extrato
  existia naquela data e não mudou depois. A prova abre na ferramenta oficial `ots`.
  Para conferir o bloco, o programa consulta blockstream.info e mempool.space; os dois precisam concordar.

Quem tem a máquina pode refazer o extrato com a própria chave. Só o selo denuncia isso.

## Estrutura

| Pasta | Conteúdo |
|---|---|
| `nucleo/` | Regras, preços e cálculo. Não conhece nenhum agente |
| `adaptadores/claudecode/` | Leitura dos logs do Claude Code |
| `adaptadores/codex/` | Leitura dos logs do Codex, da OpenAI |
| `adaptadores/comum/` | JSON, nomes sem dados pessoais e reconhecimento de testes |
| `adaptadores/varios/` | Junta os agentes encontrados na máquina |
| `automacao/` | Custo por execução e limites |
| `painel/` | Página do gestor |
| `envio/` | Autorização, envio e exclusão |
| `coleta/` | Servidor da melhoria contínua |
| `extrato/` | Registros encadeados e assinados, e selo na blockchain |
| `relatorio/` | Página HTML. Só exibe números do núcleo |
| `local/` | Avisos emitidos e estado, na máquina do usuário |
| `cmd/metron/` | Comando de terminal |
| `testes/` | Testes de ponta a ponta e script de referência |

Preços e limites ficam só em `nucleo/regras.json`. Novo agente: implementar `nucleo.Adaptador`.

## Compilar e testar

```
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/metron ./cmd/metron
go vet ./... && go test ./... && python3 testes/ponta_a_ponta.py bin/metron testes/referencia.py
python3 testes/navegador.py bin/metron /tmp/imagens
python3 testes/claude_real.py bin/metron CAMINHO_DO_CLAUDE
python3 testes/migracao_real.py bin/metron BINARIO_0_10_0 CAMINHO_DO_CLAUDE
python3 testes/politica_real.py bin/metron CAMINHO_DO_CLAUDE
python3 testes/verificador_real.py bin/metron
python3 testes/painel_real.py bin/metron CAMINHO_DO_DENO /tmp/imagens
python3 testes/governanca_pme_real.py bin/metron CAMINHO_DO_DENO /tmp/imagens
python3 testes/casos_real.py bin/metron CAMINHO_DO_DENO /tmp/imagens
python3 testes/indice_real.py bin/metron CAMINHO_DO_DENO /tmp/imagens
```
