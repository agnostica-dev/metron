#!/usr/bin/env python3
# SPDX-License-Identifier: FSL-1.1-ALv2
"""Verificador independente do extrato do metron.agnostica.dev.

Escrito à parte do programa, só com a biblioteca padrão do Python, para que qualquer pessoa
confira o extrato sem confiar no metron. Segue docs/formato-extrato.md.

Uso: python3 verificar_extrato.py [PASTA]   (padrão: ~/.metron)
Saída 0: sequência íntegra. 1: problema encontrado. 2: extrato ausente.
"""
import hashlib, json, os, sys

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

TIPOS = {"inicio", "economia", "consumo", "fornecedor", "execucao", "ciencia"}

def conferir(pasta):
    arq = os.path.join(pasta, "extrato.jsonl")
    if not os.path.exists(arq):
        return 2, ["extrato ausente: " + arq], {}
    ponta, n, chave, problemas, hashes, tipos = "", 0, None, [], {}, {}
    with open(arq, "rb") as f:
        linhas = f.read().split(b"\n")
    if linhas and linhas[-1] == b"":
        linhas.pop()
    for i, linha in enumerate(linhas, 1):
        try:
            r = json.loads(linha)
            # O corpo é conferido byte a byte, como foi gravado: recorta-o da linha original.
            ini = linha.index(b'"corpo":') + len(b'"corpo":')
            fim = linha.rindex(b',"hash":')
            corpo = linha[ini:fim]
            c = json.loads(corpo)
        except (ValueError, KeyError, TypeError):
            problemas.append(f"registro {i}: ilegível")
            break
        if c.get("n") != n + 1 or c.get("anterior") != ponta:
            problemas.append(f"registro {i}: não é a continuação do anterior")
            break
        h = hashlib.sha256(b"gestaotokens\x00" + ponta.encode() + b"\x00" + corpo).digest()
        if h.hex() != r.get("hash"):
            problemas.append(f"registro {i}: o conteúdo não corresponde à impressão digital")
            break
        if c.get("tipo") not in TIPOS:
            problemas.append(f"registro {i}: tipo desconhecido {c.get('tipo')!r}")
            break
        if c["tipo"] == "inicio":
            try:
                chave = bytes.fromhex(c["dados"]["chave_publica"])
            except (KeyError, TypeError, ValueError):
                chave = None
        try:
            ok = chave is not None and ed25519_confere(chave, h, bytes.fromhex(r.get("assinatura", "")))
        except ValueError:
            ok = False
        if not ok:
            problemas.append(f"registro {i}: assinatura inválida")
            break
        n, ponta = c["n"], r["hash"]
        hashes[n] = ponta
        tipos[c["tipo"]] = tipos.get(c["tipo"], 0) + 1
    # Cada selo guarda a ponta do extrato naquele momento: precisa ser um registro desta sequência.
    sd = os.path.join(pasta, "selos")
    selos = sorted(x for x in os.listdir(sd) if x.endswith(".txt")) if os.path.isdir(sd) else []
    for s in selos:
        try:
            m, txt = int(s[:-4]), open(os.path.join(sd, s)).read().strip()
        except (ValueError, OSError):
            problemas.append(f"selo {s}: ilegível")
            continue
        if hashes.get(m) != txt:
            problemas.append(f"selo {s}: não corresponde ao registro {m} do extrato")
    return (1 if problemas else 0), problemas, {"registros": n, "tipos": tipos, "selos": len(selos)}

def main():
    pasta = sys.argv[1] if len(sys.argv) > 1 else os.path.expanduser("~/.metron")
    cod, problemas, resumo = conferir(pasta)
    for p in problemas:
        print("Problema:", p)
    if cod == 0:
        print(f"Extrato íntegro: {resumo['registros']} registros, {resumo['selos']} selos conferidos com a sequência.",
              "Para conferir os selos na blockchain do Bitcoin, use a ferramenta oficial: ots verify ARQUIVO.ots")
    sys.exit(cod)

if __name__ == "__main__":
    main()
