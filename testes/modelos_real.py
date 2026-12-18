"""Modelos contratados no Claude Code verdadeiro: o plugin barra (37C) e a regra oficial do painel vale (37A).
Uso, em máquina descartável e como administrador: python3 modelos_real.py BINARIO CAMINHO_DO_CLAUDE"""
import fcntl, http.server, json, os, pathlib, pty, re, select, shutil, struct, subprocess, sys, tempfile, termios, threading, time
BIN, CLA = map(os.path.abspath, sys.argv[1:3]); ped = []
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
def politica(modelos, barrar=True, **x): T.write_text(json.dumps({"codigo": "a" * 64, "aviso": 2, "convite": "A" * 12, "time": "Produto", "area": "QA", "autorizado_em": "2026-12-17T00:00:00Z", "ultimo_envio": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "politica": {"modelos": modelos, "barrar": barrar}, **x}))
def sessao(modelo, *passos):
    ped.clear(); pid, fd = pty.fork()
    if pid == 0: os.chdir(proj); os.execvpe("claude", ["claude", "--model", modelo], env)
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
def p(*a): ped.clear(); r = subprocess.run(["claude", "-p", "oi", *a], cwd=proj, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120); return r, [m for m, _ in ped]
def gancho(**e): return subprocess.run([BIN, "gancho", "modelo"], env=env, input=json.dumps(e), capture_output=True, text=True)
M = pathlib.Path("/etc/claude-code/managed-settings.json"); nossa = False
try:
    r = subprocess.run([BIN, "instalar"], env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True); assert r.returncode == 0, r.stderr; g = json.loads(next(pathlib.Path(casa, ".metron/plugin").rglob("hooks.json")).read_text())["hooks"]; assert "PreModelSwitch" in g
    # sem time, sem lista ou sem pedir para barrar: nada muda
    assert sessao(FORA, "um")[1] == [FORA]; politica([DENTRO], False); assert sessao(FORA, "um")[1] == [FORA]; politica(None); assert p("--model", FORA)[1] == [FORA]
    # barrar: a primeira mensagem já não sai; troca para modelo fora é recusada; troca para a lista libera
    politica([DENTRO]); t, m = sessao(FORA, "um", f"/model {DENTRO}", "dois", f"/model {FORA}", "tres"); assert m == [DENTRO, DENTRO], (m, t[-2500:]); assert f"O modelo {FORA} não está na lista do time Produto" in t and "fora da lista do time Produto" in t and "troque com /model" in t, t[-2500:]
    assert not any("não está na lista" in c for _, c in ped), "o aviso da mensagem barrada chegou ao modelo"
    t, m = sessao(FORA, "/model haiku", "um", "/model opus", "dois", "/model sonnet", "tres"); assert m == [DENTRO] * 3, ("apelidos", m, t[-2500:])
    # sem tela, o modelo só é conhecido depois da primeira resposta: a primeira passa, a continuação não
    r, m = p("--model", FORA); assert m == [FORA]; r, m = p("--model", FORA, "--continue"); assert m == [], (m, r.stdout)
    r, m = p("--model", DENTRO); assert m == [DENTRO]; r, m = p("--model", DENTRO, "--continue"); assert m == [DENTRO]
    # nomes equivalentes e parecidos; estragos e dúvidas deixam passar
    sw = lambda x: gancho(hook_event_name="PreModelSwitch", session_id="z", to_model=x).stdout; politica(["claude-opus-5"])
    for x in ("claude-opus-5", "claude-opus-5-20260501", "claude-opus-5[1m]", "us.anthropic.claude-opus-5-20260501-v1:0", "claude-opus-5@20260501"): assert sw(x) == "", x
    for x in ("claude-opus-5-5", "claude-opus-5-5-20260901", "xclaude-opus-5", "claude-opus-50", "opus"): assert '"block"' in sw(x), x
    for e in ({}, {"hook_event_name": "UserPromptSubmit"}, {"hook_event_name": "UserPromptSubmit", "session_id": "../../x", "transcript_path": "/nao/existe"}, {"hook_event_name": "PostModelSwitch", "session_id": "../../x", "to_model": "a"}): r = gancho(**e); assert r.returncode == 0 and r.stdout == "", e
    assert not pathlib.Path(casa, "x").exists(); T.write_text("{"); r = gancho(hook_event_name="PreModelSwitch", to_model=FORA); assert r.returncode == 0 and r.stdout == ""; politica([DENTRO], aviso=0); assert sw(FORA) == "", "barrou sem autorização válida"
    # regra oficial, no formato que o painel gera, sem o plugin barrar nada
    T.unlink()
    if os.getuid() == 0 and not M.parent.exists():
        nossa = True; M.parent.mkdir(); M.write_text(json.dumps({"availableModels": [DENTRO], "availableModelsMatch": "exact", "enforceAvailableModels": True}))
        for a in ((), ("--model", FORA), ("--model", "opus")): assert p(*a)[1] == [DENTRO], a
        env["ANTHROPIC_MODEL"] = FORA; assert p()[1] == [DENTRO]; del env["ANTHROPIC_MODEL"]; pathlib.Path(casa, ".claude/settings.json").write_text(json.dumps({**json.loads(pathlib.Path(casa, ".claude/settings.json").read_text()), "model": FORA, "availableModels": [FORA]})); assert p()[1] == [DENTRO], "a pessoa conseguiu ampliar a lista"
    print("ok modelos: barrados na mensagem, na troca e na continuação; nomes parecidos, falhas e", "regra oficial aplicada pelo próprio Claude Code" if nossa else "regra oficial NÃO testada (precisa de administrador)")
finally:
    if nossa: shutil.rmtree(M.parent)
    shutil.rmtree(casa, ignore_errors=True)
