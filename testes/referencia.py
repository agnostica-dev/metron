#!/usr/bin/env python3
"""Mede para onde vai o custo de tokens do Claude Code nesta maquina.

Somente leitura dos logs locais. Nao usa a rede. Grava apenas numeros em
~/medicao-tokens.txt (sem codigo, conversas, caminhos ou nomes de projeto).
Uso: python3 medir_tokens.py [--dias N] [--projeto TEXTO]
"""
import argparse, hashlib, json, os, sys
from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
from pathlib import Path

# USD por milhao: entrada, saida, escrita 5m, escrita 1h, leitura de cache.
# Fonte: platform.claude.com/docs/en/about-claude/pricing (16/12/2026)
PRECOS = {
    "claude-fable-5-2": (8, 40, 10, 16, .20), "claude-mythos-5-2": (8, 40, 10, 16, .20),
    "claude-fable-5-1": (10, 50, 12.5, 20, .25), "claude-mythos-5-1": (10, 50, 12.5, 20, .25),
    "claude-fable-5": (10, 50, 12.5, 20, 1), "claude-mythos-5": (10, 50, 12.5, 20, 1),
    "claude-opus-5-5": (4, 20, 5, 8, .20), "claude-opus-5": (5, 25, 6.25, 10, .5),
    "claude-opus-4-8": (5, 25, 6.25, 10, .5), "claude-opus-4-7": (5, 25, 6.25, 10, .5),
    "claude-opus-4-6": (5, 25, 6.25, 10, .5), "claude-opus-4-5": (5, 25, 6.25, 10, .5),
    "claude-opus-4-1": (15, 75, 18.75, 30, 1.5), "claude-opus-4": (15, 75, 18.75, 30, 1.5),
    "claude-sonnet-5-5": (2, 10, 2.5, 4, .10), "claude-sonnet-5": (2, 10, 2.5, 4, .20),
    "claude-sonnet-4-6": (3, 15, 3.75, 6, .3), "claude-sonnet-4-5": (3, 15, 3.75, 6, .3),
    "claude-sonnet-4": (3, 15, 3.75, 6, .3),
    "claude-haiku-5-5": (.10, .50, .125, .20, .01), "claude-haiku-4-5": (1, 5, 1.25, 2, .1),
}
RAPIDO = ("claude-fable-5-2", "claude-mythos-5-2", "claude-opus-5-5", "claude-opus-5")
GIGANTE = 10_000      # tokens estimados de um resultado de ferramenta
MANTER = 2_500        # o que um filtro deixaria passar
DUP_MIN = 500
REFERENCIA = 15.0     # % de custo evitavel
FIRMES = ("loop", "repetido", "troca_modelo")
ESTIMADOS = ("pausa", "gigante")
NOMES = {
    "loop": "Loops (mesma chamada e mesmo resultado, 3a vez em diante)",
    "repetido": "Conteudo identico repetido no contexto",
    "troca_modelo": "Cache refeito por troca de modelo",
    "pausa": "Cache refeito apos pausa",
    "gigante": "Resultados gigantes de ferramentas (acima de 10 mil tokens)",
}


def preco(modelo, ctx, rapido):
    chave = next((k for k in sorted(PRECOS, key=len, reverse=True)
                  if modelo == k or modelo.startswith((k + "-", k + "[", k + "@"))
                  # claude-opus-4-9 nao pode herdar o preco de claude-opus-4
                  and not _outra_versao(modelo[len(k):])), None)
    if chave is None:
        return None
    p = PRECOS[chave]
    if chave == "claude-haiku-5-5" and ctx > 100_000:
        p = tuple(x * 5 for x in p)
    if rapido and chave in RAPIDO:
        p = tuple(x * 2 for x in p)
    return p


def _outra_versao(resto):
    s = resto.lstrip("-").split("-")[0].split("[")[0].split("@")[0]
    return resto.startswith("-") and s.isdigit() and len(s) < 8


def instante(t):
    try:
        return datetime.fromisoformat(t.replace("Z", "+00:00"))
    except (AttributeError, ValueError):
        return None


def resumo(obj):
    return hashlib.blake2b(json.dumps(obj, sort_keys=True, ensure_ascii=False).encode("utf-8", "replace"),
                           digest_size=12).digest()


def tokens_texto(c):
    """Estimativa: 4 caracteres por token. Imagens ficam de fora."""
    if isinstance(c, str):
        return len(c) // 4
    if isinstance(c, list):
        return sum(len(b.get("text") or "") for b in c if isinstance(b, dict)) // 4
    return 0


def ler(arquivo, avisos):
    """Devolve as conversas do arquivo como listas de eventos, sem guardar conteudo."""
    conversas, pedidos = defaultdict(list), {}
    with open(arquivo, encoding="utf-8", errors="replace") as f:
        for linha in f:
            if not linha.strip():
                continue
            try:
                d = json.loads(linha)
            except ValueError:
                avisos["linhas ilegiveis"] += 1
                continue
            if not isinstance(d, dict):
                continue
            fio = conversas[d.get("agentId") or ("lateral" if d.get("isSidechain") else "principal")]
            tipo, m = d.get("type"), d.get("message")
            if tipo == "system" and d.get("subtype") == "compact_boundary":
                fio.append({"e": "compactou"})
            elif tipo == "assistant" and isinstance(m, dict) and isinstance(m.get("usage"), dict):
                if m.get("model") == "<synthetic>":
                    continue
                u, mid = m["usage"], m.get("id") or d.get("uuid")
                r = pedidos.get(mid)
                if r is None:
                    r = pedidos[mid] = {"e": "pedido", "id": mid, "modelo": m.get("model") or "?",
                                        "quando": instante(d.get("timestamp")), "chamadas": [],
                                        "ent": 0, "sai": 0, "w5": 0, "w1": 0, "lei": 0, "rapido": False}
                    fio.append(r)
                # O log repete o mesmo pedido em varias linhas: vale o maior valor, nunca a soma.
                cc = u.get("cache_creation") if isinstance(u.get("cache_creation"), dict) else {}
                w1 = cc.get("ephemeral_1h_input_tokens") or 0
                w5 = max((u.get("cache_creation_input_tokens") or 0) - w1, 0)
                for k, v in (("ent", u.get("input_tokens")), ("sai", u.get("output_tokens")),
                             ("w5", w5), ("w1", w1), ("lei", u.get("cache_read_input_tokens"))):
                    r[k] = max(r[k], v or 0)
                r["rapido"] = r["rapido"] or u.get("speed") == "fast"
                for b in m.get("content") or []:
                    if isinstance(b, dict) and b.get("type") == "tool_use":
                        if all(b.get("id") != c[0] for c in r["chamadas"]):
                            r["chamadas"].append((b.get("id"), resumo([b.get("name"), b.get("input")])))
            elif tipo == "user" and isinstance(m, dict):
                c = m.get("content")
                res = [b for b in c if isinstance(b, dict) and b.get("type") == "tool_result"] \
                    if isinstance(c, list) else []
                for b in res:
                    fio.append({"e": "resultado", "id": b.get("tool_use_id"),
                                "h": resumo(b.get("content")), "tok": tokens_texto(b.get("content"))})
                if not res and not d.get("isMeta"):
                    fio.append({"e": "usuario"})
    return conversas


def analisar(eventos, vistos, desde, tot):
    chamada_de = {cid: h for ev in eventos if ev["e"] == "pedido" for cid, h in ev["chamadas"]}
    resultado_de = {ev["id"]: ev["h"] for ev in eventos if ev["e"] == "resultado"}
    ant, vezes, no_contexto = None, Counter(), set()
    novo, carga = Counter(), Counter()      # excesso recem-chegado / ja em cache
    for ev in eventos:
        if ev["e"] == "usuario":
            vezes.clear()
        elif ev["e"] == "compactou":
            no_contexto.clear(); novo.clear(); carga.clear()
        elif ev["e"] == "resultado":
            par = (chamada_de.get(ev["id"]), ev["h"])
            if par[0] and par in no_contexto and ev["tok"] >= DUP_MIN:
                novo["repetido"] += ev["tok"]
            elif ev["tok"] > GIGANTE:
                novo["gigante"] += ev["tok"] - MANTER
            no_contexto.add(par)
        else:
            r, ctx = ev, ev["ent"] + ev["w5"] + ev["w1"] + ev["lei"]
            if ant and ctx < 0.6 * ant["ctx"]:      # contexto encolheu: limpeza ou compactacao
                no_contexto.clear(); novo.clear(); carga.clear()
            # Loop: todas as chamadas do pedido ja deram o mesmo resultado 2+ vezes.
            pares = [(h, resultado_de.get(cid)) for cid, h in r["chamadas"]]
            em_loop = bool(pares) and all(p[1] is not None and vezes[p] >= 2 for p in pares)
            vezes.update(pares)

            p = preco(r["modelo"], ctx, r["rapido"])
            conta = r["id"] not in vistos and (r["quando"] is None or desde is None or r["quando"] >= desde)
            vistos.add(r["id"])
            if conta:
                tot["pedidos"] += 1
                for k in ("ent", "sai", "w5", "w1", "lei"):
                    tot["tok_" + k] += r[k]
            if conta and p is None:
                tot["sem_preco"][r["modelo"]] += 1
            if conta and p is not None:
                partes = {"ent": r["ent"] * p[0], "sai": r["sai"] * p[1], "w5": r["w5"] * p[2],
                          "w1": r["w1"] * p[3], "lei": r["lei"] * p[4]}
                partes = {k: v / 1e6 for k, v in partes.items()}
                custo = sum(partes.values())
                for k, v in partes.items():
                    tot["usd_" + k] += v
                tot["usd"] += custo
                tot["modelos"][r["modelo"]] += custo
                if ctx > 200_000:
                    tot["usd_ctx_grande"] += custo
                fresco = r["ent"] + r["w5"] + r["w1"]
                p_fresco = (r["ent"] * p[0] + r["w5"] * p[2] + r["w1"] * p[3]) / fresco if fresco else 0
                ev_ = Counter()
                if em_loop:
                    ev_["loop"] = custo
                else:
                    for k, t in novo.items():
                        ev_[k] += min(t, fresco) * p_fresco / 1e6
                    for k, t in carga.items():
                        ev_[k] += min(t, r["lei"]) * p[4] / 1e6
                    if ant and ctx >= 0.6 * ant["ctx"]:
                        perdido = min(max(ant["ctx"] - r["lei"], 0), fresco)
                        if perdido > max(2000, 0.05 * ant["ctx"]):
                            extra = perdido * max(p_fresco - p[4], 0) / 1e6
                            pausa = (r["quando"] - ant["quando"]).total_seconds() \
                                if r["quando"] and ant["quando"] else 0
                            if ant["modelo"] != r["modelo"]:
                                ev_["troca_modelo"] += extra
                            elif pausa > ant["ttl"]:
                                ev_["pausa"] += extra
                            else:
                                tot["usd_cache_outro"] += extra
                    soma = sum(ev_.values())
                    if soma > custo > 0:
                        for k in ev_:
                            ev_[k] *= custo / soma
                tot["evit"].update(ev_)
            carga.update(novo); novo.clear()
            ttl = 3600 if r["w1"] else 300 if r["w5"] else (ant or {}).get("ttl", 300)
            ant = {"ctx": ctx, "modelo": r["modelo"], "quando": r["quando"], "ttl": ttl}


def zerado():
    t = defaultdict(float)
    t["sem_preco"], t["modelos"], t["evit"] = Counter(), Counter(), Counter()
    return t


def juntar(a, b):
    for k, v in b.items():
        if isinstance(v, Counter):
            a[k].update(v)
        else:
            a[k] += v


def num(x, casas=0):
    return f"{x:,.{casas}f}".replace(",", "_").replace(".", ",").replace("_", ".")


def relatorio(g, projetos, dias, avisos, com_nomes):
    usd, o = g["usd"], []
    pct = lambda v: num(100 * v / usd if usd else 0, 1).rjust(5) + "%"
    o += ["MEDICAO DE TOKENS DO CLAUDE CODE",
          f"Periodo: {'ultimos ' + str(dias) + ' dias' if dias else 'todos os logs disponiveis'}",
          f"Pedidos ao modelo: {num(g['pedidos'])}",
          f"Custo equivalente na API: US$ {num(usd, 2)} (na assinatura, nao e a sua fatura)", "",
          "PARA ONDE VAI O CUSTO"]
    for nome, ks in (("Leitura de cache (contexto relido)", ("lei",)), ("Escrita de cache", ("w5", "w1")),
                     ("Entrada sem cache", ("ent",)), ("Saida (resposta e raciocinio)", ("sai",))):
        v, t = sum(g["usd_" + k] for k in ks), sum(g["tok_" + k] for k in ks)
        o.append(f"  {pct(v)}  {nome}: {num(t)} tokens, US$ {num(v, 2)}")
    e = g["evit"]
    firme, est = sum(e[k] for k in FIRMES), sum(e[k] for k in ESTIMADOS)
    o += ["", "CUSTO EVITAVEL: FIRME (desperdicio comprovado no log)"]
    o += [f"  {pct(e[k])}  {NOMES[k]}" for k in FIRMES]
    o += ["CUSTO EVITAVEL: ESTIMADO (depende do uso; teto, nao promessa)"]
    o += [f"  {pct(e[k])}  {NOMES[k]}" for k in ESTIMADOS]
    pf, pt = (100 * firme / usd, 100 * (firme + est) / usd) if usd else (0, 0)
    v = "ACIMA da referencia" if pf >= REFERENCIA else "ABAIXO da referencia" if pt < REFERENCIA \
        else "INCONCLUSIVO: so o teste A/B decide"
    o += ["", f"RESULTADO: entre {num(pf, 1)}% e {num(pt, 1)}% evitavel. "
              f"Referencia: {num(REFERENCIA)}%. {v}.", "", "CONTEXTO (nao somado acima)",
          f"  {pct(g['usd_ctx_grande'])}  do custo em pedidos com mais de 200 mil tokens de contexto",
          f"  {pct(g['usd_cache_outro'])}  cache refeito por outra causa", "", "POR MODELO"]
    o += [f"  {pct(c)}  {m}" for m, c in g["modelos"].most_common()]
    o += ["", "POR PROJETO (custo; evitavel firme a total)"]
    for i, (nome, t) in enumerate(sorted(projetos.items(), key=lambda x: -x[1]["usd"])[:15], 1):
        f_ = sum(t["evit"][k] for k in FIRMES); s_ = f_ + sum(t["evit"][k] for k in ESTIMADOS)
        d = t["usd"] or 1
        o.append(f"  {pct(t['usd'])}  {nome if com_nomes else 'projeto-' + str(i)}: "
                 f"{num(100 * f_ / d, 1)}% a {num(100 * s_ / d, 1)}%")
    if g["sem_preco"]:
        o += ["", "AVISO: modelos sem preco na tabela, fora do custo: " +
              ", ".join(f"{m} ({n} pedidos)" for m, n in g["sem_preco"].items())]
    if avisos:
        o += ["", "AVISO: " + ", ".join(f"{n} {k}" for k, n in avisos.items())]
    return "\n".join(o) + "\n"


def main():
    a = argparse.ArgumentParser(description="Mede o custo de tokens do Claude Code (somente leitura).")
    a.add_argument("--dias", type=int, default=0, help="considera so os ultimos N dias")
    a.add_argument("--projeto", default="", help="considera so projetos cujo caminho contem este texto")
    a = a.parse_args()
    raiz = Path(os.environ.get("CLAUDE_CONFIG_DIR") or Path.home() / ".claude") / "projects"
    arquivos = [f for f in raiz.rglob("*.jsonl") if f.is_file()] if raiz.is_dir() else []
    arquivos = [f for f in arquivos if a.projeto.lower() in f.relative_to(raiz).parts[0].lower()]
    if not arquivos:
        sys.exit(f"Nenhum log do Claude Code encontrado em {raiz}")
    arquivos.sort(key=lambda f: (f.stat().st_mtime, str(f)))
    desde = datetime.now(timezone.utc) - timedelta(days=a.dias) if a.dias else None
    vistos, avisos, projetos = set(), Counter(), defaultdict(zerado)
    for f in arquivos:
        try:
            conversas = ler(f, avisos)
        except OSError:
            avisos["arquivos sem leitura"] += 1
            continue
        for eventos in conversas.values():
            analisar(eventos, vistos, desde, projetos[f.relative_to(raiz).parts[0]])
    geral = zerado()
    for t in projetos.values():
        juntar(geral, t)
    if not geral["pedidos"]:
        sys.exit("Os logs existem, mas nao ha pedidos ao modelo no periodo ou projeto escolhido.")
    print(relatorio(geral, projetos, a.dias, avisos, True))
    destino = Path.home() / "medicao-tokens.txt"
    destino.write_text(relatorio(geral, projetos, a.dias, avisos, False), encoding="utf-8")
    print(f"Copia sem nomes de projeto: {destino}")


if __name__ == "__main__":
    main()
