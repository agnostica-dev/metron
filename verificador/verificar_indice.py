#!/usr/bin/env python3
# SPDX-License-Identifier: FSL-1.1-ALv2
"""Verificador independente de uma edição do índice público de eficiência do metron.agnostica.dev.

Só com a biblioteca padrão do Python. Confere a assinatura Ed25519 do manifesto, o SHA-256 do JSON e do CSV, as
regras de publicação de cada célula e se o CSV diz o mesmo que o JSON. Segue docs/indice.md.

Uso: python3 verificar_indice.py PASTA [--chave CHAVE_PUBLICA_EM_BASE64]
A pasta tem: indice.json, indice.csv, manifesto.txt, assinatura.txt e chave-publica.txt.
Com --chave, confere também se a chave do pacote é a chave publicada pelo metron.
Saída 0: edição íntegra. 1: problema encontrado. 2: arquivo ausente.
"""
import base64, csv, hashlib, io, json, math, os, sys

# Ed25519 (RFC 8032, seção 6), só a verificação.
P = 2**255 - 19
L = 2**252 + 27742317777372353535851937790883648493
D = -121665 * pow(121666, P - 2, P) % P
I = pow(2, (P - 1) // 4, P)

def _x(y, sinal):
    xx = (y * y - 1) * pow(D * y * y + 1, P - 2, P) % P
    x = pow(xx, (P + 3) // 8, P)
    if (x * x - xx) % P:
        x = x * I % P
    if (x * x - xx) % P:
        return None
    if x == 0 and sinal:
        return None
    return P - x if x & 1 != sinal else x

def _ponto(b):
    y = int.from_bytes(b, "little")
    sinal, y = y >> 255, y & ((1 << 255) - 1)
    if y >= P:
        return None
    x = _x(y, sinal)
    return None if x is None else (x, y, 1, x * y % P)

def _soma(a, b):
    A = (a[1] - a[0]) * (b[1] - b[0]) % P
    B = (a[1] + a[0]) * (b[1] + b[0]) % P
    C = 2 * a[3] * b[3] * D % P
    Dd = 2 * a[2] * b[2] % P
    E, F, G, H = B - A, Dd - C, Dd + C, B + A
    return (E * F % P, G * H % P, F * G % P, E * H % P)

def _mult(s, p):
    q = (0, 1, 1, 0)
    while s:
        if s & 1:
            q = _soma(q, p)
        p, s = _soma(p, p), s >> 1
    return q

def _igual(a, b):
    return (a[0] * b[2] - b[0] * a[2]) % P == 0 and (a[1] * b[2] - b[1] * a[2]) % P == 0

_Gy = 4 * pow(5, P - 2, P) % P
G = (_x(_Gy, 0), _Gy, 1, _x(_Gy, 0) * _Gy % P)

def ed25519_confere(chave, msg, assinatura):
    if len(chave) != 32 or len(assinatura) != 64:
        return False
    A, R = _ponto(chave), _ponto(assinatura[:32])
    s = int.from_bytes(assinatura[32:], "little")
    if A is None or R is None or s >= L:
        return False
    h = int.from_bytes(hashlib.sha512(assinatura[:32] + chave + msg).digest(), "little") % L
    return _igual(_mult(s, G), _soma(R, _mult(h, A)))


METRICAS = ["custo_por_pedido_usd", "tokens_por_pedido", "cache", "saida_por_contexto", "economia"]
CABECALHO = ["trimestre", "agente", "modelo", "funcao", "instalacoes"] + [f"{m}_{q}" for m in METRICAS for q in ("p25", "p50", "p75")]

def conferir(pasta, chave_esperada=None):
    ler = lambda n: open(os.path.join(pasta, n), "rb").read()
    js, cs, man = ler("indice.json"), ler("indice.csv"), ler("manifesto.txt")
    assinatura = base64.b64decode(ler("assinatura.txt").strip(), validate=True)
    chave = base64.b64decode(ler("chave-publica.txt").strip(), validate=True)
    problemas = []
    if chave_esperada is not None and chave != base64.b64decode(chave_esperada, validate=True):
        problemas.append("a chave do pacote não é a chave informada")
    if not ed25519_confere(chave, man, assinatura):
        problemas.append("assinatura do manifesto inválida")
    linhas = man.decode("utf-8").split("\n")
    hashes = dict(l.split(" ", 1) for l in linhas if l.startswith("indice."))
    if hashes.get("indice.json") != hashlib.sha256(js).hexdigest():
        problemas.append("o SHA-256 do indice.json não confere com o manifesto")
    if hashes.get("indice.csv") != hashlib.sha256(cs).hexdigest():
        problemas.append("o SHA-256 do indice.csv não confere com o manifesto")
    x = json.loads(js)
    if f"trimestre {x['trimestre']}" not in linhas:
        problemas.append("o trimestre do manifesto não é o do JSON")
    regras = x["regras"]
    for c in x["celulas"]:
        nome = f"{c['agente']} {c['modelo']} {c['funcao']}"
        if c["instalacoes"] < regras["min_instalacoes"]:
            problemas.append(f"{nome}: {c['instalacoes']} instalações, abaixo do mínimo de {regras['min_instalacoes']}")
        for m in METRICAS:
            q = c[m]
            if len(q) != 3 or any(v is not None and not math.isfinite(v) for v in q):
                problemas.append(f"{nome}: {m} malformado")
            elif None not in q and not q[0] <= q[1] <= q[2]:
                problemas.append(f"{nome}: {m} fora de ordem")
    rows = list(csv.reader(io.StringIO(cs.decode("utf-8"), newline="")))
    if not rows or rows[0] != CABECALHO:
        problemas.append("cabeçalho do CSV diferente do esperado")
    elif len(rows) - 1 != len(x["celulas"]):
        problemas.append("o CSV não tem as mesmas células do JSON")
    else:
        for r, c in zip(rows[1:], x["celulas"]):
            esperado = [x["trimestre"], c["agente"], c["modelo"], c["funcao"], c["instalacoes"]] + [v for m in METRICAS for v in c[m]]
            iguais = all((e is None and v == "") or (e is not None and v != "" and (str(e) == v if isinstance(e, str) else float(e) == float(v))) for e, v in zip(esperado, r))
            if len(r) != len(esperado) or not iguais:
                problemas.append(f"o CSV diz outra coisa em {c['agente']} {c['modelo']} {c['funcao']}")
    return x, problemas

def main():
    a = sys.argv[1:]
    chave = None
    if "--chave" in a:
        i = a.index("--chave"); chave = a[i + 1]; del a[i:i + 2]
    if len(a) != 1:
        print(__doc__); return 2
    try:
        x, problemas = conferir(a[0], chave)
    except FileNotFoundError as e:
        print("Arquivo ausente:", e.filename); return 2
    except (ValueError, KeyError, TypeError) as e:
        print("Pacote malformado:", e); return 1
    if problemas:
        print("Problemas encontrados:"); [print(" -", p) for p in problemas]; return 1
    print(f"Edição {x['trimestre']} íntegra: assinatura válida, {len(x['celulas'])} células, todas com {x['regras']['min_instalacoes']} instalações ou mais.")
    return 0

if __name__ == "__main__":
    sys.exit(main())
