# Índice público de eficiência

O metron.agnostica.dev publica, a cada trimestre, um índice aberto de eficiência no uso de agentes de IA para
programação. Licença dos dados: CC BY 4.0.

## De onde vêm os números

Só de instalações que autorizaram o envio para a melhoria contínua com o aviso na versão 2 ou maior, que inclui a
publicação do índice. Saem da máquina só totais por dia e por modelo: pedidos, tokens, custo pelo preço público da API e
economia estimada. Nunca código, conversa, comando, projeto, caminho, nome ou e-mail.

## Como cada número é calculado

Para cada instalação, agente e modelo, somam-se os totais do trimestre. Por instalação:

- custo por pedido: custo / pedidos;
- tokens por pedido: (entrada + gravação no cache + leitura do cache + saída) / pedidos;
- contexto do cache: leitura do cache / (entrada + gravação no cache + leitura do cache);
- saída por contexto: saída / (entrada + gravação no cache + leitura do cache);
- economia das regras: economia estimada / custo.

Cada célula (agente, modelo e função declarada, ou todas as funções) mostra o primeiro quartil, a mediana e o terceiro
quartil entre instalações, com interpolação linear (`percentile_cont` do PostgreSQL). Não há somas entre instalações.

## Quando uma célula aparece

- 10 instalações ou mais;
- nenhuma instalação com mais da metade dos pedidos ou do custo da célula.

Fora disso, a célula não aparece. A edição diz quantas ficaram de fora.

## Arquivos e assinatura

Cada edição tem `indice.json`, `indice.csv` (as mesmas células em tabela), `manifesto.txt` (SHA-256 dos dois),
`assinatura.txt` (Ed25519 do manifesto, em base64) e `chave-publica.txt`. Uma edição publicada não muda mais.

Os arquivos são enviados por e-mail a quem pedir na página do índice. O pedido é confirmado pelo e-mail de quem pede e
aprovado pelo responsável. Para conferir:

    python3 verificador/verificar_indice.py PASTA --chave CHAVE_PUBLICADA

O verificador usa só a biblioteca padrão do Python. Ele confere a assinatura, o SHA-256 de cada arquivo, o mínimo de
instalações e a ordem dos quartis de cada célula, e se o CSV diz o mesmo que o JSON.
