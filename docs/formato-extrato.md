# Formato do extrato

O extrato é o registro auditável do metron.agnostica.dev. Este documento basta para escrever
um verificador próprio, sem ler o código do metron. O verificador de referência está em
`verificador/verificar_extrato.py`. Ele usa só a biblioteca padrão do Python.

## Arquivos

Ficam na pasta `~/.metron`:

- `extrato.jsonl`: um registro por linha, em UTF-8.
- `extrato.chave`: a chave privada Ed25519. Nunca sai do computador e nunca deve ser compartilhada.
- `selos/NNNNNNNN.txt` e `selos/NNNNNNNN.txt.ots`: os selos de data na blockchain do Bitcoin.

## Registro

Cada linha é um objeto JSON compacto, com os campos nesta ordem:

```
{"corpo":{...},"hash":"<64 hex>","assinatura":"<128 hex>"}
```

O `corpo` tem os campos abaixo:

| Campo | Conteúdo |
|---|---|
| `n` | Posição na sequência, começando em 1 |
| `anterior` | `hash` do registro anterior; vazio no primeiro |
| `quando` | Data e hora da gravação, em UTC, no formato RFC 3339 |
| `tipo` | `inicio`, `economia`, `consumo`, `fornecedor`, `execucao` ou `ciencia` |
| `dados` | Conteúdo do tipo, descrito mais abaixo |

### Impressão digital

```
hash = SHA-256( "gestaotokens" || 0x00 || anterior || 0x00 || corpo )
```

- `corpo` são os bytes exatos do objeto `corpo`, como aparecem na linha.
- `anterior` é o texto hexadecimal do registro anterior.
- O prefixo `gestaotokens` é o nome provisório do produto. Ele foi mantido de propósito, porque trocá-lo invalidaria os registros já assinados.

### Assinatura

`assinatura` é a assinatura Ed25519 (RFC 8032) dos 32 bytes de `hash`.

- A chave pública vem do último registro `inicio` anterior ou igual ao registro conferido.
- O primeiro registro é sempre um `inicio`.
- Um novo `inicio` troca a chave. Isso acontece se a chave privada for perdida, e fica visível na sequência.

### Regras de conferência

Para cada linha, em ordem:

1. `n` precisa ser o `n` anterior mais 1.
2. `anterior` precisa ser igual ao `hash` da linha anterior.
3. O `hash` precisa ser recalculado e conferir.
4. A assinatura precisa conferir.

Na primeira falha, a sequência está quebrada daquele ponto em diante. Mudar, apagar, incluir ou trocar de lugar qualquer registro quebra a sequência.

## Tipos

| Tipo | `dados` |
|---|---|
| `inicio` | `chave_publica` (hex, 32 bytes) e `versao` do programa |
| `economia` | Uma economia com a conta aberta: conversa, momento do aviso, ação (`compact` ou `clear`), contexto antes e depois, preços usados e resultado |
| `consumo` | Fechamento de um dia encerrado: `dia`, `fuso`, pedidos, tokens e dólares por classe (entrada, saída, escrita de cache de 5 minutos e de 1 hora, leitura), total, `versao_regras` e `precos_consultados_em` |
| `fornecedor` | Comparação dos valores de uma conversa: o que está no log, o que foi cobrado, o que dá pela tabela e o resultado. O resultado é divergência ou não, nunca fraude |
| `execucao` | Uma execução de automação: nome dado pela pessoa, início, fim, código de saída, pedidos, tokens, dólares e alertas |
| `ciencia` | A pessoa disse ter lido a política de IA do time: `time` (nome), `versao` e `sha256` do texto lido |

- Um item pode reaparecer com valores maiores. Vale a última versão.
- Log apagado nunca reduz o que já foi registrado.
- Nenhum tipo guarda texto de conversa, comando, código ou nome de projeto.

## Selo de data

Uma vez por dia, com o selo ligado, o programa faz o seguinte:

1. Escreve em `selos/NNNNNNNN.txt` o `hash` do registro `NNNNNNNN`, seguido de uma quebra de linha.
2. Calcula o SHA-256 desse arquivo, junta 16 bytes sorteados e calcula o SHA-256 de novo. Só esse último valor sai do computador.
3. Envia o valor a servidores públicos do OpenTimestamps e exige a resposta de pelo menos dois.
4. Guarda a prova em `NNNNNNNN.txt.ots`, no formato padrão do OpenTimestamps. Algumas horas depois, completa a prova com o caminho até o bloco do Bitcoin. Na conferência, dois exploradores públicos precisam concordar sobre a raiz do bloco.

Para conferir:

- Que o selo é desta sequência: o conteúdo de `NNNNNNNN.txt` precisa ser igual ao `hash` do registro `NNNNNNNN`.
- Que a data está na blockchain: use a ferramenta oficial, com `ots verify selos/NNNNNNNN.txt.ots`. Ela não depende do metron.

**O selo prova** que a sequência até aquele registro existia naquela data e não mudou depois.

**O selo não prova** que os números estão corretos. Isso cabe ao comando `metron conferir` e ao verificador.
