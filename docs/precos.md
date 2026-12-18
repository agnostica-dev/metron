# Tabela de preços aberta

A tabela fica em `nucleo/regras.json`, na chave `modelos`. Os preços são em dólares por milhão de tokens, conforme a tabela pública de cada fornecedora.

| Campo | Conteúdo |
|---|---|
| `fonte` | Nome de uma entrada em `fontes`, que traz o endereço e a data da consulta |
| `entrada`, `saida` | Preço do conteúdo novo e da resposta |
| `escrita_5m`, `escrita_1h` | Preço para gravar no cache por 5 minutos ou por 1 hora |
| `leitura` | Preço para reler o cache |
| `fator_rapido` | Multiplicador do modo rápido, quando existe |
| `contexto_longo_acima`, `fator_contexto_longo`, `fator_contexto_longo_saida` | Acréscimo acima de um tamanho de contexto |
| `minutos_cache` | Validade do cache comum. Se ausente, vale 5 minutos |

## Como corrigir ou incluir um preço

1. Abra um pull request que altere só a tabela.
2. Na descrição, coloque o link da página oficial da fornecedora e a data em que você a consultou. Não valem blogs, agregadores nem capturas de tela.
3. Atualize `consultado_em` da fonte, ou crie uma fonte nova.
4. Rode `go test ./nucleo/`. O teste recusa preço sem fonte, sem data, zerado ou incoerente.

Mudar um preço muda os relatórios a partir da nova versão. O extrato guarda a data dos preços usados em cada número, então o que já foi registrado não muda.
