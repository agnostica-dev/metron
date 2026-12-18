#!/bin/sh
# Monta a parte aberta do metron.agnostica.dev (decisão 43J): medidor, extrato, verificador e
# tabela de preços, sob a licença FSL-1.1-ALv2 (decisão 53B), que vira Apache 2.0 dois anos depois de cada versão.
# O painel, o servidor e a página do índice (coleta/, painel/, indice/) ficam de fora.
# Uso: sh ferramentas/aberto.sh PASTA_DE_SAIDA [--rascunho]
set -eu
saida=${1:?informe a pasta de saída}; rascunho=${2:-}
raiz=$(cd "$(dirname "$0")/.." && pwd)
if grep -q TITULAR-A-DEFINIR "$raiz/NOTICE" && [ "$rascunho" != "--rascunho" ]; then
  echo "NOTICE ainda sem o titular dos direitos. Defina a empresa responsável antes de publicar." >&2; exit 1
fi
[ -e "$saida" ] && { echo "$saida já existe; escolha uma pasta nova" >&2; exit 1; }
mkdir -p "$saida"
cd "$raiz"
for x in LICENSE NOTICE README.md LEIA-ME.md HISTORICO.md CONTRIBUTING.md SECURITY.md go.mod go.sum \
         adaptadores automacao cmd docs envio extensoes extrato ferramentas local nucleo otel projeto relatorio verificador testes; do
  cp -R "$x" "$saida/"
done
rm -f "$saida/testes/coleta_real.py" "$saida/testes/painel_real.py" "$saida/testes/governanca_pme_real.py" "$saida/testes/casos_real.py" "$saida/testes/indice_real.py" "$saida/ferramentas/embutir_verificador.py"
find "$saida" \( -name __pycache__ -o -path '*/testdata/fuzz' \) -prune -exec rm -rf {} +
# Identificação da licença em cada arquivo Go.
find "$saida" -name '*.go' | while read -r f; do
  head -1 "$f" | grep -q SPDX || { printf '// SPDX-License-Identifier: FSL-1.1-ALv2\n\n' | cat - "$f" > "$f.novo" && mv "$f.novo" "$f"; }
done
# Endereços públicos podem ficar; chaves nunca.
if grep -rIl --exclude=aberto.sh -e 'sb_secret_' -e 'BEGIN PRIVATE KEY' -e 're_[A-Za-z0-9]\{20,\}' "$saida" >&2; then
  echo "possível segredo nos arquivos acima; nada foi montado" >&2; rm -rf "$saida"; exit 1
fi
cd "$saida" && go vet ./... && go test ./... >/dev/null && echo "Parte aberta montada em $saida."
