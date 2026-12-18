# Como contribuir

Obrigado por ajudar. O metron.agnostica.dev mede o uso de IA sem ler conversas. Toda contribuição precisa manter isso.

## Regras que não mudam

- **Nada de conteúdo:** nenhuma conversa, comando, código, nome de projeto, pasta ou e-mail pode ser guardado ou enviado.
- **Não ser intermediário:** o metron nunca fica entre a pessoa e a IA e nunca usa a credencial de ninguém.
- **Não pôr o resultado em risco:** nada de cortar respostas, reescrever comandos ou acrescentar instruções ao modelo.
- **Números honestos:** todo número diz se é medido, estimado ou simulado. Divergência com uma fornecedora é chamada de divergência, nunca de fraude.

## Antes de abrir um pull request

```
go vet ./...
go test ./...
python3 -I testes/ponta_a_ponta.py bin/metron testes/referencia.py
python3 testes/verificador_real.py bin/metron
```

- Mudança de cálculo precisa vir com a mesma mudança em `testes/referencia.py`, a segunda implementação que confere a primeira.
- Mudança de preço segue `docs/precos.md`.
- Mudança no formato do extrato precisa manter a leitura dos extratos antigos e atualizar `docs/formato-extrato.md` e o verificador.

## Licença

Ao contribuir, você aceita que a sua contribuição seja distribuída sob a licença FSL-1.1-ALv2, como o restante deste repositório. Cada versão passa a valer como Apache 2.0 dois anos depois de publicada.
