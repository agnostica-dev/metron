"""Testes de ponta a ponta do binário: paridade, privacidade, falhas, repetição e carga.
Uso: python3 -I ponta_a_ponta.py BINARIO REFERENCIA.py"""
import hashlib, importlib.util, json, os, pathlib, random, resource, shutil, subprocess, sys, tempfile, time
from datetime import datetime, timezone
BIN, REF = map(os.path.abspath, sys.argv[1:3])
s = importlib.util.spec_from_file_location("ref", REF); ref = importlib.util.module_from_spec(s); s.loader.exec_module(ref)
MOD = ["claude-opus-5-5", "claude-opus-5-5", "claude-sonnet-4-6", "claude-haiku-5-5", "modelo-x"]
def ts(t): return datetime.fromtimestamp(t, timezone.utc).isoformat().replace("+00:00", "Z")
def conversa(rg, pre, t):
    L, ctx, n, mod, velhas = [], 0, 0, rg.choice(MOD), []
    for _ in range(rg.randint(5, 60)):
        t += rg.choice([2, 5, 30, 400, 4000]); n += 1
        x = rg.random()
        if x < .12: L.append({"type": "user", "timestamp": ts(t), "isMeta": rg.random() < .2, "message": {"content": rg.choice(["faça", [{"type": "text", "text": "é"}]])}})
        elif x < .16: L.append({"type": "system", "subtype": "compact_boundary", "timestamp": ts(t)}); ctx = 3000
        elif x < .2: mod = rg.choice(MOD)
        novo, perde = rg.randint(0, 15000), rg.random() < .15
        lei = 0 if perde else ctx; w = novo + (ctx if perde else 0); h1 = rg.choice([0, w])
        calls = [{"type": "tool_use", "id": f"{pre}t{n}_{i}", "name": rg.choice(["Bash", "Read"]), "input": {"command": rg.choice(["ls", "npm test", "cat x"]), "z": 1}} for i in range(rg.randint(0, 2))]
        u = {"input_tokens": rg.randint(0, 50), "output_tokens": rg.randint(1, 3000), "cache_creation_input_tokens": w, "cache_read_input_tokens": lei, "cache_creation": {"ephemeral_5m_input_tokens": w - h1, "ephemeral_1h_input_tokens": h1}}
        if rg.random() < .05: u["speed"] = "fast"
        a = {"type": "assistant", "timestamp": ts(t), "message": {"id": f"{pre}m{n}", "model": mod, "usage": u, "content": [{"type": "text", "text": "ok"}]}}
        L.append(a)
        for c in calls: L.append({**a, "message": {**a["message"], "usage": {**u, "output_tokens": u["output_tokens"] + 7}, "content": [c]}})
        for c in calls:
            txt = rg.choice(["erro", "x" * 3000, "linha ç igual\n" * 900, "y" * 70000, str(rg.random())])
            L.append({"type": "user", "timestamp": ts(t), "message": {"content": [{"type": "tool_result", "tool_use_id": c["id"], "content": rg.choice([txt, [{"type": "text", "text": txt}]])}]}})
        ctx += novo
    return L
def grava(casa, rel, L):
    p = pathlib.Path(casa, ".claude/projects", rel); p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text("\n".join(json.dumps(x, ensure_ascii=False) for x in L) + "\n", encoding="utf-8"); return p
def roda(casa, *a):
    e = {"HOME": str(casa), "TZ": "America/Sao_Paulo"}
    return subprocess.run([BIN, *a], env=e, capture_output=True, text=True)
def digest(d): return hashlib.sha256(b"".join(p.read_bytes() for p in sorted(pathlib.Path(d).rglob("*.jsonl")))).hexdigest()
def perto(a, b, n): assert abs(a - b) <= 1e-9 * max(1, abs(b)), (n, a, b)

def paridade():
    for semente in range(300):
        rg = random.Random(semente); casa = tempfile.mkdtemp()
        agora = 1765800000
        for i in range(rg.randint(1, 4)):
            L = conversa(rg, f"s{i}", agora + i * 9999); p = grava(casa, f"p{i%2}/s{i}.jsonl", L); os.utime(p, (i * 10, i * 10))
            if rg.random() < .3: p = grava(casa, f"p{i%2}/f{i}.jsonl", L[: len(L) // 2] + conversa(rg, f"f{i}", agora)); os.utime(p, (i * 10 + 5,) * 2)
            if rg.random() < .3: p = grava(casa, f"p{i%2}/s{i}/subagents/agent-a.jsonl", [{**x, "isSidechain": True, "agentId": "a"} for x in conversa(rg, f"a{i}", agora)]); os.utime(p, (i * 10 + 6,) * 2)
        antes = digest(casa)
        r = roda(casa, "--json"); assert r.returncode == 0, r.stderr
        g = json.loads(r.stdout)["geral"]; assert roda(casa, "--json").stdout == r.stdout, "não repetível"
        assert digest(casa) == antes, "alterou os logs"
        raiz = pathlib.Path(casa, ".claude/projects"); t, vistos = ref.zerado(), set()
        for f in sorted(raiz.rglob("*.jsonl"), key=lambda f: (f.stat().st_mtime, str(f))):
            for ev in ref.ler(f, ref.Counter()).values(): ref.analisar(ev, vistos, None, t)
        perto(g["usd"], t["usd"], "usd"); assert g["pedidos"] == t["pedidos"]
        for i, k in enumerate(("ent", "sai", "w5", "w1", "lei")): assert list(g.values())[1][i] == t["tok_" + k], (semente, k)
        for i, k in enumerate(("loop", "repetido", "troca_modelo", "pausa", "gigante")): perto(g["usd_evitavel_loop_repetido_troca_pausa_gigante"][i], t["evit"][k], (semente, k))
        perto(g["usd_contexto_grande"], t["usd_ctx_grande"], "ctx"); perto(g["usd_cache_refeito_outra_causa"], t["usd_cache_outro"], "outro")
        shutil.rmtree(casa)
    print("ok paridade com o script de referência em 300 conjuntos; repetível; logs intactos")

def privacidade():
    casa = tempfile.mkdtemp(); M = "MARCADORSECRETO"
    L = [{"type": "user", "timestamp": ts(1), "message": {"content": M}},
         {"type": "assistant", "timestamp": ts(2), "message": {"id": "a", "model": "claude-opus-5-5", "usage": {"output_tokens": 9}, "content": [{"type": "tool_use", "id": "c", "name": "Bash", "input": {"command": f"CHAVE={M} curl -H {M} http://{M}"}}]}},
         {"type": "user", "timestamp": ts(3), "message": {"content": [{"type": "tool_result", "tool_use_id": "c", "content": (M + "\n") * 99}]}}]
    grava(casa, f"projeto-CLIENTE/conv-CLIENTE.jsonl", L)
    (pathlib.Path(casa, "relatorio-tokens.html")).write_text("antigo")
    tela, js = roda(casa), roda(casa, "--json"); arq = pathlib.Path(casa, "medicao-tokens.txt")
    html = pathlib.Path(casa, "relatorio-tokens.html"); H = html.read_text()
    assert M not in tela.stdout + js.stdout + arq.read_text() + H and "antigo" not in H and "http" not in H.lower().replace("http-equiv", ""); assert "CLIENTE" not in arq.read_text() and "curl" not in arq.read_text()
    assert oct(arq.stat().st_mode)[-3:] == "600"; assert oct(html.stat().st_mode)[-3:] in ("600", "644"); print("ok privacidade")

def falhas():
    casa = tempfile.mkdtemp(); r = roda(casa); assert r.returncode == 1 and "nenhum log" in r.stderr
    bom = {"type": "assistant", "timestamp": ts(2), "message": {"id": "a", "model": "claude-opus-5-5", "usage": {"output_tokens": 1000}, "content": "texto"}}
    p = grava(casa, "p/a.jsonl", [bom, {"type": "user", "message": "solta"}, {"type": "user", "message": None}, [1], 5, {"type": "assistant", "message": {"id": "b", "usage": {"output_tokens": "x"}}}])
    with open(p, "ab") as f: f.write(b'{"type":"assis\n\x00\xff\xfe\n\n{"type":"assistant","mess')
    r = roda(casa, "--json"); d = json.loads(r.stdout); assert r.returncode == 0 and any("3 linhas" in a for a in d["avisos"]), d["avisos"]; perto(d["geral"]["usd"], .02, "log corrompido")
    os.chmod(casa, 0o500)
    if os.geteuid(): assert roda(casa).returncode == 1
    os.chmod(casa, 0o700); os.mkdir(os.path.join(casa, "medicao-tokens.txt")); r = roda(casa); assert r.returncode == 1 and "não foi gravada" in r.stderr and "MEDIÇÃO" in r.stdout
    os.rmdir(os.path.join(casa, "medicao-tokens.txt")); os.remove(os.path.join(casa, "relatorio-tokens.html")) if os.path.isfile(os.path.join(casa, "relatorio-tokens.html")) else None
    os.mkdir(os.path.join(casa, "relatorio-tokens.html")); r = roda(casa); assert r.returncode == 1 and "relatório não foi gravado" in r.stderr
    assert roda(casa, "--dias", "-1").returncode == 1 and roda(casa, "xyz").returncode == 1
    print("ok falhas avisadas, sem perder a medição")

def internos():
    """Total = custo cobrado pelo agente, por conversa e no geral; repetível em todos os períodos."""
    for semente in range(40):
        rg = random.Random(semente); casa = tempfile.mkdtemp(); soma = 0
        for i in range(4):
            L = [x for x in conversa(rg, f"s{i}", time.time() - rg.randint(0, 50) * 86400 - 90000) if x.get("message", {}).get("model") != "modelo-x"]
            f = pathlib.Path(casa, "x.jsonl"); f.write_text("\n".join(map(json.dumps, L))); t = ref.zerado(); v = set()
            for ev in ref.ler(f, ref.Counter()).values(): ref.analisar(ev, v, None, t)
            extra = rg.choice([0, .37, 2]); soma += t["usd"] + extra
            mods = {m: {"costUSD": c} for m, c in t["modelos"].items()}; mods["claude-haiku-4-5"] = {"costUSD": extra}
            grava(casa, f"p/{i}.jsonl", L + [{"type": "cost-state", "modelUsage": mods}])
        d = json.loads(roda(casa, "--json").stdout); perto(d["geral"]["usd"] + d["usd_internos"], soma, "total do agente")
        perto(sum(c["usd"] + c.get("usd_internos", 0) for c in d["por_conversa"]), soma, "conversas"); perto(sum(c["usd"] + c.get("usd_internos", 0) for c in d["por_projeto"]), soma, "projetos")
        assert d["conferencia"]["conversas_medidas_acima_do_agente"] == 0; shutil.rmtree(casa)
    print("ok total idêntico ao cobrado pelo agente em 40 conjuntos")

def carga():
    casa = tempfile.mkdtemp(); p = pathlib.Path(casa, ".claude/projects/p/a.jsonl"); p.parent.mkdir(parents=True); rg = random.Random(1)
    with open(p, "w") as f:
        i = 0
        while f.tell() < 500e6:
            for x in conversa(rg, f"c{i}", 1765800000 + i * 100): f.write(json.dumps(x) + "\n")
            i += 1
    t = time.time(); q = subprocess.Popen([BIN], env={"HOME": casa}, stdout=subprocess.DEVNULL); _, st, ru = os.wait4(q.pid, 0); dt = time.time() - t
    print(f"carga: {p.stat().st_size/1e6:.0f} MB em {dt:.1f} s, {ru.ru_maxrss//1024} MB de memória"); shutil.rmtree(casa)
    assert st == 0 and dt <= 5 and ru.ru_maxrss <= 100 * 1024, "acima do limite da especificação"
for f in (paridade, internos, privacidade, falhas, carga): f()
