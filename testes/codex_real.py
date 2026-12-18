"""Roda o Codex verdadeiro com um servidor simulado e confere a medição com o que foi servido.
Uso: python3 codex_real.py BINARIO CAMINHO_DO_CODEX"""
import glob, http.server, json, os, pathlib, re, shutil, subprocess, sys, tempfile, threading
BIN, CX = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2])
servidos, plano = [], {"cmds": [], "ctx": 20000}
class H(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(s, *a): pass
    def do_GET(s): s.send_response(404); s.send_header("content-length", "0"); s.end_headers()
    def do_POST(s):
        b = s.rfile.read(int(s.headers.get("content-length", 0)))
        if not s.path.endswith("/responses"): return s.do_GET()
        q = json.loads(b); k = len(servidos) + 1; resumo = "CONTEXT CHECKPOINT COMPACTION" in b.decode()
        ctx = plano["ctx"]; plano["ctx"] += 3000; lido = ctx - 5000; esc = 2000
        if plano["cmds"] and not resumo:
            c = plano["cmds"].pop(0); item = {"type": "custom_tool_call", "id": f"c{k}", "call_id": f"call{k}", "name": "exec", "status": "completed", "input": f"const r = await tools.exec_command({{cmd:{json.dumps(c)}}}); text(r.output);"}
        else: item = {"type": "message", "id": f"m{k}", "role": "assistant", "status": "completed", "content": [{"type": "output_text", "text": "resumo" if resumo else "pronto", "annotations": []}]}
        u = {"input_tokens": ctx, "input_tokens_details": {"cached_tokens": lido, "cache_write_tokens": esc}, "output_tokens": 100 + k, "output_tokens_details": {"reasoning_tokens": 40}, "total_tokens": ctx + 100 + k}
        servidos.append({"ent": ctx - lido - esc, "sai": 100 + k, "w": esc, "lei": lido, "ctx": ctx, "modelo": q["model"], "rapido": q.get("service_tier") == "priority", "resumo": resumo})
        s.send_response(200); s.send_header("content-type", "text/event-stream"); s.send_header("connection", "close"); s.end_headers()
        for e in ({"type": "response.created", "response": {"id": f"r{k}"}}, {"type": "response.output_item.done", "output_index": 0, "item": item}, {"type": "response.completed", "response": {"id": f"r{k}", "status": "completed", "output": [item], "usage": u}}):
            s.wfile.write(f"event: {e['type']}\ndata: {json.dumps(e)}\n\n".encode())
        s.close_connection = True
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H); threading.Thread(target=srv.serve_forever, daemon=True).start()
casa = tempfile.mkdtemp(prefix="casa "); proj = os.path.join(casa, "meu projeto"); os.mkdir(proj); os.mkdir(os.path.join(casa, ".codex"))
pathlib.Path(proj, "test_bom.py").write_text("def test_a(): pass\n"); pathlib.Path(proj, "ruim.py").write_text("def test_a(): assert 0\n")
pathlib.Path(casa, ".codex/config.toml").write_text(f'model="gpt-6.2-sol"\nmodel_provider="falso"\napproval_policy="never"\nsandbox_mode="danger-full-access"\n[model_providers.falso]\nname="falso"\nbase_url="http://127.0.0.1:{srv.server_port}/v1"\nwire_api="responses"\nenv_key="CHAVE"\n')
env = {"PATH": os.environ["PATH"], "HOME": casa, "LANG": "C.UTF-8", "TZ": "America/Sao_Paulo", "CHAVE": "x", "NO_PROXY": "127.0.0.1", "no_proxy": "127.0.0.1"}
def codex(*a, cmds=()):
    plano["cmds"] = list(cmds); n = len(servidos)
    r = subprocess.run([CX, "exec", *a[:-1], "--skip-git-repo-check", a[-1]], cwd=proj, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120)
    assert r.returncode == 0 and len(servidos) > n, r.stderr[-2000:]
def mede(*a): return subprocess.run([BIN, *a], env=env, capture_output=True, text=True, timeout=120)
P = {"gpt-6.2-sol": (2, 10, 2.5, .1), "gpt-6-luna": (.1, .5, .125, .01)}
def esperado():
    t = 0
    for s in servidos:
        e, o, w, l = P[s["modelo"]]; f = 2 if s["rapido"] else 1; lg, ls = (2, 1.5) if s["ctx"] > 272000 else (1, 1)
        t += f * ((s["ent"] * e + s["w"] * w + s["lei"] * l) * lg + s["sai"] * o * ls) / 1e6
    return t
def confere(conversas, tarefas):
    d = json.loads(mede("--json").stdout); g = d["geral"]
    assert g["pedidos"] == len(servidos), (g["pedidos"], len(servidos))
    assert g["tokens_entrada_saida_escrita5m_escrita1h_leitura"] == [sum(s[k] for s in servidos) if k else 0 for k in ("ent", "sai", "w", None, "lei")]
    assert abs(g["usd"] - esperado()) < 1e-9, (g["usd"], esperado()); assert d["usd_internos"] < 1e-9
    assert len(d["por_conversa"]) == conversas and len([t for t in d["por_tarefa"] if t["nome"] != "antes da primeira tarefa"]) == tarefas, (len(d["por_conversa"]), len(d["por_tarefa"]))
    c = d["conferencia"]; assert c["conversas_divergentes"] == 0 and c["conversas_iguais"] == conversas, c
    assert d["agente"] == "Codex" and [p["nome"] for p in d["por_projeto"]] == ["meu-projeto"], d["por_projeto"]
    return d
try:
    T = "python3 -m pytest -q -p no:cacheprovider"
    codex("um", cmds=[f"{T} 2>&1 | tail -3", f"{T} ruim.py 2>&1 | tail -3", f"{T} ruim.py", T, "ls"])
    d = confere(1, 1); x = d["diagnostico_divisao"]; assert x["momentos_seguros_no_log"] == 2 and x["resultados_escondidos_lidos"][1:3] == [1, 1], x
    assert {s["comando"] for s in d["saidas_de_comando"]} == {"python3", "ls"}, d["saidas_de_comando"]
    codex("resume", "--last", "dois"); confere(1, 2)
    codex("-c", 'service_tier="fast"', "outra"); assert servidos[-1]["rapido"]; confere(2, 3)
    codex("-m", "gpt-6-luna", "outro modelo"); confere(3, 4)
    plano["ctx"] = 300000; codex("contexto longo"); confere(4, 5); plano["ctx"] = 20000
    codex("-c", "model_auto_compact_token_limit=30000", "resume", "--last", "com resumo", cmds=["ls", "ls", "ls"]); assert any(s["resumo"] for s in servidos), "não houve resumo"
    d = confere(4, 6); assert sum(c["compactacoes"] for c in d["conferencia"]["detalhe"]) >= 1
    arq = sorted(glob.glob(casa + "/.codex/sessions/*/*/*/*.jsonl")); ident = re.search(r"([0-9a-f]{8}-[0-9a-f-]{27})\.jsonl", arq[0])[1]
    codex("fork", ident, "cópia"); confere(5, 7)
    # conversa arquivada continua contando; log compactado vira aviso
    os.makedirs(casa + "/.codex/archived_sessions"); shutil.move(arq[0], casa + "/.codex/archived_sessions/"); confere(5, 7)
    pathlib.Path(casa, ".codex/sessions/rollout-x.jsonl.zst").write_bytes(b"x"); r = mede(); assert r.returncode == 0 and "compactados" in r.stdout and "POR AGENTE" not in r.stdout, r.stdout + r.stderr
    txt = pathlib.Path(casa, "medicao-tokens.txt").read_text() + pathlib.Path(casa, ".metron/extrato.jsonl").read_text(); assert "projeto" not in txt.replace("por projeto", "").lower().replace("por projeto", "").replace("projeto-1", "") and casa not in txt
    assert mede("conferir").returncode == 0
    print(f"ok Codex real: {len(servidos)} pedidos conferidos um a um; continuar, modo rápido, contexto longo, resumo, cópia, arquivada e compactada")
finally: shutil.rmtree(casa, ignore_errors=True)
