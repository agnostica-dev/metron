"""Política de projeto (43F, 43G), extensões (43H) e OpenTelemetry (12D) no Claude Code verdadeiro.
Uso: python3 politica_real.py BINARIO CAMINHO_DO_CLAUDE"""
import fcntl, http.server, json, os, pathlib, pty, re, select, shutil, struct, subprocess, sys, tempfile, termios, threading, time
BIN, CLA = map(os.path.abspath, sys.argv[1:3]); ped = []; col = []; falhar = [0]
class H(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(s, *a): pass
    def do_GET(s): s.send_response(404); s.send_header("content-length", "0"); s.end_headers()
    def do_POST(s):
        t = s.rfile.read(int(s.headers.get("content-length", 0))).decode(); b = json.loads(t or "{}"); u = {"input_tokens": 10, "output_tokens": 5, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 100}
        if b.get("tools"): ped.append((b["model"], t))
        if "/messages" not in s.path or "count_tokens" in s.path or not b.get("stream"):
            o = json.dumps({"input_tokens": 10, "id": f"n{time.time()}", "type": "message", "role": "assistant", "model": b.get("model"), "content": [{"type": "text", "text": "ok"}], "stop_reason": "end_turn", "usage": u}).encode(); s.send_response(200); s.send_header("content-type", "application/json"); s.send_header("content-length", str(len(o))); s.end_headers(); s.wfile.write(o); return
        ev = [{"type": "message_start", "message": {"id": f"msg_{time.time()}", "type": "message", "role": "assistant", "model": b["model"], "content": [], "stop_reason": None, "stop_sequence": None, "usage": u}}, {"type": "content_block_start", "index": 0, "content_block": {"type": "text", "text": ""}}, {"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": "pronto"}}, {"type": "content_block_stop", "index": 0}, {"type": "message_delta", "delta": {"stop_reason": "end_turn", "stop_sequence": None}, "usage": {"output_tokens": 5}}, {"type": "message_stop"}]
        s.send_response(200); s.send_header("content-type", "text/event-stream"); s.send_header("connection", "close"); s.end_headers()
        for e in ev: s.wfile.write(f"event: {e['type']}\ndata: {json.dumps(e)}\n\n".encode())
        s.close_connection = True
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H); threading.Thread(target=srv.serve_forever, daemon=True).start()
casa = tempfile.mkdtemp(prefix="casa "); proj = casa + "/p"; binp = casa + "/b"; os.mkdir(proj); os.mkdir(binp); os.symlink(CLA, binp + "/claude"); ch = "dummy-key-000000000000"
json.dump({"hasCompletedOnboarding": True, "theme": "dark", "customApiKeyResponses": {"approved": [ch[-20:]], "rejected": []}, "projects": {proj: {"hasTrustDialogAccepted": True, "hasCompletedProjectOnboarding": True}}}, open(casa + "/.claude.json", "w"))
env = {"PATH": binp + ":" + os.environ["PATH"], "HOME": casa, "LANG": "C.UTF-8", "TERM": "xterm-256color", "ANTHROPIC_API_KEY": ch, "ANTHROPIC_BASE_URL": f"http://127.0.0.1:{srv.server_port}", "NO_PROXY": "127.0.0.1", "DISABLE_AUTOUPDATER": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "METRON_TIME": "http://127.0.0.1:9/"}
T = pathlib.Path(casa, ".metron/time.json"); FORA, DENTRO = "claude-opus-5-5", "claude-haiku-5-5"
def politica(modelos, barrar=True, **x): T.write_text(json.dumps({"codigo": "a" * 64, "aviso": 1, "convite": "A" * 12, "time": "Produto", "area": "QA", "autorizado_em": "2026-12-17T00:00:00Z", "ultimo_envio": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "politica": {"modelos": modelos, "barrar": barrar}, **x}))
def sessao(modelo, *passos, cwd=None):
    ped.clear(); pid, fd = pty.fork()
    if pid == 0: os.chdir(cwd or proj); os.execvpe("claude", ["claude", "--model", modelo], env)
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 45, 220, 0, 0)); out = b""
    def le(t):
        nonlocal out; f = time.time() + t
        while time.time() < f:
            if select.select([fd], [], [], .2)[0]:
                try: out += os.read(fd, 65536)
                except OSError: return
    le(7)
    for p in passos: os.write(fd, b"\x15"); le(.5); os.write(fd, p.encode()); le(1.5); os.write(fd, b"\r"); le(5)
    os.write(fd, b"\x15"); le(.5); os.write(fd, b"/exit"); le(1); os.write(fd, b"\r"); le(3)
    try: os.close(fd); os.waitpid(pid, 0)
    except OSError: pass
    return re.sub(r"\s+", " ", re.sub(r"\x1b\[[0-9;?]*[a-zA-Z]", " ", out.decode("utf8", "replace"))), [m for m, _ in ped]
def p(*a, cwd=None): ped.clear(); r = subprocess.run(["claude", "-p", "oi", *a], cwd=cwd or proj, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120); return r, [m for m, _ in ped]
def gancho(**e): return subprocess.run([BIN, "gancho", "modelo"], env=env, input=json.dumps(e), capture_output=True, text=True)

class C(http.server.BaseHTTPRequestHandler):
    def log_message(s, *a): pass
    def do_POST(s):
        b = s.rfile.read(int(s.headers.get("content-length", 0)))
        if falhar[0]: s.send_response(503); s.send_header("content-length", "4"); s.end_headers(); s.wfile.write(b"cheio"); return
        col.append((s.path, s.headers.get("Authorization"), json.loads(b))); s.send_response(200); s.send_header("content-length", "2"); s.end_headers(); s.wfile.write(b"{}")
cs = http.server.ThreadingHTTPServer(("127.0.0.1", 0), C); threading.Thread(target=cs.serve_forever, daemon=True).start()
def m(*a, cwd=None, ok=None, entrada=""):
    r = subprocess.run([BIN, *a], cwd=cwd or proj, env=env, input=entrada, capture_output=True, text=True, timeout=180)
    if ok is not None: assert r.returncode == ok, (a, r.returncode, r.stdout, r.stderr)
    return r.stdout + r.stderr
def toml(t, d=None): pathlib.Path(d or proj, "metron.toml").write_text(t)
def eventos(): return [json.loads(l) for l in pathlib.Path(casa, ".metron/eventos.jsonl").read_text().splitlines() if '"fora_da_regra"' in l] if pathlib.Path(casa, ".metron/eventos.jsonl").exists() else []
try:
    assert subprocess.run([BIN, "instalar"], env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True).returncode == 0
    m("otel", "ligar", "--endereco", f"http://127.0.0.1:{cs.server_port}", "--cabecalho", "Authorization=Bearer segredo", ok=0)
    assert "Ligada" in m("otel", ok=0) and "segredo" not in m("otel", ok=0)
    # sem metron.toml: nada muda
    assert sessao(FORA, "um")[1] == [FORA]
    # dados pessoais: barra por padrão, na mensagem e na troca; a lista libera; vale em subpasta
    toml(f'modelos = ["{DENTRO}"]\ndados = "pessoais"\n'); sub = proj + "/a/b"; os.makedirs(sub)
    t, md = sessao(FORA, "um", f"/model {DENTRO}", "dois", f"/model {FORA}", "tres", cwd=sub); assert md == [DENTRO, DENTRO], (md, t[-2500:])
    assert f"O modelo {FORA} não está na política deste projeto (dados pessoais)" in t and "fora da política do projeto" in t, t[-2500:]
    assert not any("política deste projeto" in c for _, c in ped), "o aviso chegou ao modelo"
    r, md = p("--model", FORA); r, md = p("--model", FORA, "--continue"); assert md == [], md
    ev = eventos(); assert ev and all(e["nivel"] == "pessoais" and e["momento"] in ("barrado", "avisado") for e in ev) and proj not in pathlib.Path(casa, ".metron/eventos.jsonl").read_text(), ev
    # avisar: a mensagem sai e o aviso aparece uma vez por conversa
    toml(f'modelos = ["{DENTRO}"]\ndados = "internos"\n'); t, md = sessao(FORA, "um", "dois"); assert md == [FORA, FORA], md; assert t.count("não está na política deste projeto") >= 1, t[-2500:]
    assert len([e for e in eventos() if e["momento"] == "avisado"]) == 1, eventos()
    # arquivo quebrado: avisa e deixa passar
    toml('modelos = ["x"'); t, md = sessao(FORA, "um"); assert md == [FORA] and "não foi aplicada" in t, t[-2500:]
    # só medir: não barra
    toml(f'modelos = ["{DENTRO}"]\ndados = "sensiveis"\n'); env["METRON_SO_MEDIR"] = "1"; assert sessao(FORA, "um")[1] == [FORA]; del env["METRON_SO_MEDIR"]
    # verificar, na integração contínua
    vz = tempfile.mkdtemp(); assert "Nenhum metron.toml" in m("verificar", vz, ok=2); toml("dados = 1", vz); m("verificar", vz, ok=2)
    toml(f'modelos = ["{DENTRO}"]\ndados = "pessoais"\n[extensoes]\naprovadas = ["github"]\n', vz); assert "Tudo de acordo" in m("verificar", vz, ok=0)
    pathlib.Path(vz, ".mcp.json").write_text(json.dumps({"mcpServers": {"github": {"type": "http", "url": "https://api.githubcopilot.com/mcp/"}, "banco": {"command": "npx", "args": ["-y", "server-postgres", "postgresql://u:SENHA@h/db"]}}}))
    o = m("verificar", vz, ok=1); assert "extensão banco" in o and "SENHA" not in o and "github" not in o.split("Fora da política")[1], o
    os.makedirs(vz + "/.claude"); pathlib.Path(vz, ".claude/settings.json").write_text('{"model": "opus"}'); pathlib.Path(vz, ".mcp.json").unlink(); o = m("verificar", vz, ok=1); assert "usa o modelo opus" in o, o
    pathlib.Path(vz, ".claude/settings.json").write_text(json.dumps({"model": DENTRO})); os.makedirs(vz + "/.codex"); pathlib.Path(vz, ".codex/config.toml").write_text('model = "gpt-5"'); assert ".codex/config.toml usa o modelo gpt-5" in m("verificar", vz, ok=1)
    nv = tempfile.mkdtemp(); assert "Criado" in m("politica", "criar", cwd=nv, ok=0); assert "já existe" in m("politica", "criar", cwd=nv, ok=1); m("verificar", nv, ok=0); assert "Vale" in m("politica", cwd=nv, ok=0)
    # extensões da máquina, sem segredos
    cj = json.loads(pathlib.Path(casa, ".claude.json").read_text()); cj["mcpServers"] = {"docs": {"type": "http", "url": "https://x:SENHA@docs.exemplo.com/mcp"}}; pathlib.Path(casa, ".claude.json").write_text(json.dumps(cj))
    toml(f'modelos = ["{DENTRO}"]\n[extensoes]\naprovadas = []\n'); o = m("extensoes", ok=0); assert "docs.exemplo.com" in o and "SENHA" not in o and "não aprovada" in o and "metron" in o, o
    assert json.loads(m("extensoes", "--json", ok=0))
    # OpenTelemetry: só o que é novo, com o cabeçalho, sem nada do projeto; falha não perde nada
    time.sleep(35); oc = pathlib.Path(casa, ".metron/otel.json"); x = json.loads(oc.read_text()); x["enviado_ate"] = "2026-01-01T00:00:00Z"; oc.write_text(json.dumps(x)); col.clear(); falhar[0] = 1; o = m("otel", "enviar"); assert "503" in o, o
    falhar[0] = 0; o = m("otel", "enviar", ok=0); assert col and col[-1][0] == "/v1/metrics" and col[-1][1] == "Bearer segredo", (o, col)
    corpo = json.dumps(col[-1][2]); assert proj not in corpo and casa not in corpo and "sessao" not in corpo
    ms = col[-1][2]["resourceMetrics"][0]["scopeMetrics"][0]["metrics"]; h = ms[0]["histogram"]["dataPoints"]; assert ms[0]["name"] == "gen_ai.client.token.usage" and ms[1]["name"] == "metron.cost"
    n = sum(int(d["count"]) for d in h if any(a["value"]["stringValue"] == "output" for a in d["attributes"])); assert int(o.split()[0]) == n and n >= 1, (o, n)
    assert "0 pedidos" in m("otel", "enviar", ok=0), "reenviou o mesmo período"
    assert "http só é aceito" in m("otel", "ligar", "--endereco", "http://coletor.empresa.com", ok=1); m("otel", "desligar", ok=0); assert "desligada" in m("otel", ok=0)
    print("ok política de projeto: barra e avisa em sessão, troca e continuação; verificar, extensões sem segredos e OpenTelemetry")
finally:
    os.environ.get("MANTER") or shutil.rmtree(casa, ignore_errors=True); print("casa", casa)
