"""Instala o plugin no Claude Code verdadeiro, com API simulada, e confere o aviso,
o crédito da economia, o desligamento e a remoção.
Uso: python3 claude_real.py BINARIO CAMINHO_DO_CLAUDE"""
import calendar, fcntl, http.server, json, os, pathlib, pty, re, select, shutil, struct, subprocess, sys, tempfile, termios, threading, time
BIN, CLA = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2])
corpos, ctx = [], {"v": 20000}
class H(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(s, *a): pass
    def do_GET(s): s.send_response(404); s.send_header("content-length", "0"); s.end_headers()
    def do_POST(s):
        bruto = s.rfile.read(int(s.headers.get("content-length", 0))).decode(); b = json.loads(bruto or "{}"); corpos.append(bruto)
        prin = bool(b.get("tools")); k = len(corpos); u = {"input_tokens": 10, "output_tokens": 1, "cache_creation_input_tokens": 0, "cache_read_input_tokens": ctx["v"] if prin else 100}
        if "Do NOT call any tools. Respond with plain text only" in bruto and prin: ctx["v"] = 30000; txt = "<summary>resumo</summary>"
        else: txt = "ok"
        if "messages" not in s.path or "count_tokens" in s.path or not b.get("stream"):
            o = json.dumps({"input_tokens": 10, "id": f"m{k}", "type": "message", "role": "assistant", "model": b.get("model"), "content": [{"type": "text", "text": txt}], "stop_reason": "end_turn", "usage": u}).encode()
            s.send_response(200); s.send_header("content-type", "application/json"); s.send_header("content-length", str(len(o))); s.end_headers(); s.wfile.write(o); return
        ev = [("message_start", {"message": {"id": f"msg_{k}", "type": "message", "role": "assistant", "model": b["model"], "content": [], "stop_reason": None, "stop_sequence": None, "usage": u}}), ("content_block_start", {"index": 0, "content_block": {"type": "text", "text": ""}}), ("content_block_delta", {"index": 0, "delta": {"type": "text_delta", "text": txt}}), ("content_block_stop", {"index": 0}), ("message_delta", {"delta": {"stop_reason": "end_turn", "stop_sequence": None}, "usage": {"output_tokens": 100}}), ("message_stop", {})]
        s.send_response(200); s.send_header("content-type", "text/event-stream"); s.send_header("connection", "close"); s.end_headers()
        for t, d in ev: s.wfile.write(f"event: {t}\ndata: {json.dumps({'type': t, **d})}\n\n".encode())
        s.close_connection = True
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H); threading.Thread(target=srv.serve_forever, daemon=True).start()
casa = tempfile.mkdtemp(prefix="casa com espaço "); proj = os.path.join(casa, "projeto"); os.mkdir(proj); binp = os.path.join(casa, "b"); os.mkdir(binp); os.symlink(CLA, os.path.join(binp, "claude"))
os.mkdir(os.path.join(casa, ".claude")); chave = "dummy-key-000000000000"
env = {"PATH": binp + ":" + os.environ["PATH"], "HOME": casa, "LANG": "C.UTF-8", "TERM": "xterm-256color", "TZ": "America/Sao_Paulo", "ANTHROPIC_API_KEY": chave, "ANTHROPIC_BASE_URL": f"http://127.0.0.1:{srv.server_port}", "NO_PROXY": "127.0.0.1", "DISABLE_AUTOUPDATER": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}
json.dump({"hasCompletedOnboarding": True, "theme": "dark", "customApiKeyResponses": {"approved": [chave[-20:]], "rejected": []}, "projects": {proj: {"hasTrustDialogAccepted": True, "hasCompletedProjectOnboarding": True}}}, open(os.path.join(casa, ".claude.json"), "w"))
def roda(*a, **e): return subprocess.run([BIN, *a], env={**env, **e}, capture_output=True, text=True, timeout=120)
def semente(n, quando, longo=300000, nome="antiga"):
    p = pathlib.Path(casa, ".claude/projects/-x", nome + ".jsonl"); p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text("".join(json.dumps({"type": "assistant", "timestamp": time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(quando + i)), "message": {"id": f"{nome}{i}", "model": "claude-opus-5-5", "usage": {"output_tokens": 10, "cache_read_input_tokens": longo}, "content": []}}) + "\n" for i in range(n)))
def sessao(passos, args=(), **extra):
    pid, fd = pty.fork()
    if pid == 0: os.chdir(proj); os.execvpe("claude", ["claude", *args, "--model", "claude-opus-5-5"], {**env, **extra})
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 45, 200, 0, 0)); out = b""
    def le(t):
        nonlocal out; f = time.time() + t
        while time.time() < f:
            if select.select([fd], [], [], .2)[0]:
                try: out += os.read(fd, 65536)
                except OSError: return
    le(7)
    for p, c in passos:
        if c: ctx["v"] = c
        os.write(fd, p.encode()); le(1); os.write(fd, b"\r"); le(6)
    os.write(fd, b"/exit"); le(1); os.write(fd, b"\r"); le(4)
    try: os.close(fd); os.waitpid(pid, 0)
    except OSError: pass
    return re.sub(r"\s+", " ", re.sub(r"\x1b\[[0-9;?]*[a-zA-Z]", " ", out.decode("utf8", "replace")))
def eventos(): p = pathlib.Path(casa, ".metron/eventos.jsonl"); return [json.loads(l) for l in p.read_text().splitlines()] if p.exists() else []
def avisos(): return [e for e in eventos() if e["tipo"] == "aviso"]
def dados(): r = roda("--json"); assert r.returncode == 0, r.stderr; return json.loads(r.stdout)
try:
    semente(250, time.time() - 9000)
    for _ in range(2): r = roda("instalar"); assert r.returncode == 0, r.stdout + r.stderr   # repetir a instalação não quebra
    t = sessao([("um", 20000), ("dois", 25000)]); assert not avisos() and "Conversa longa" not in t, "avisou em conversa curta"
    t = sessao([("um", 20000), ("dois", 400000), ("/compact", None), ("tres", None), ("quatro", None)])
    assert "Conversa longa: 400.010 tokens" in t, t[-1500:]; assert len(avisos()) == 1, eventos()
    d = dados(); assert (d["avisos_emitidos"], d["avisos_seguidos"]) == (1, 1), d["avisos_emitidos"]
    red = 400010 - 30010; esp = (2 * red * .2 - 400010 * .2 - 8000 * 20 - 10 * (4 - .2)) / 1e6; assert abs(d["geral"]["usd_economia"] - esp) < 1e-9, (d["geral"]["usd_economia"], esp)
    sessao([("um", 20000), ("dois", 400000), ("/clear", 20000), ("tres", 20000)]); d2 = dados()
    assert (d2["avisos_emitidos"], d2["avisos_seguidos"]) == (2, 2), (d2["avisos_emitidos"], d2["avisos_seguidos"], eventos()); assert d2["geral"]["usd_economia"] > d["geral"]["usd_economia"]
    # extrato: mesmas economias do relatório, contas refeitas, alteração percebida
    r = roda(); assert "Economias: 2, saldo" in r.stdout and "Selo na blockchain: desligado" in r.stdout, r.stdout + r.stderr
    ext = pathlib.Path(casa, ".metron/extrato.jsonl"); linhas = [json.loads(l)["corpo"] for l in ext.read_text().splitlines()]
    ult = {(c["dados"]["conversa"], c["dados"]["aviso"]): c["dados"]["usd_saldo"] for c in linhas if c["tipo"] == "economia"}; assert abs(sum(ult.values()) - d2["geral"]["usd_economia"]) < 1e-9, ult
    r = roda("conferir"); assert r.returncode == 0 and "Economias: 2 contas refeitas" in r.stdout and "Nenhuma divergência" in r.stdout, r.stdout + r.stderr
    assert casa not in ext.read_text() and "projeto" not in ext.read_text() and oct(ext.stat().st_mode)[-3:] == "600" and oct(pathlib.Path(casa, ".metron/extrato.chave").stat().st_mode)[-3:] == "600"
    bom = ext.read_text(); ext.write_text(bom.replace('"contexto_antes":400010', '"contexto_antes":900010', 1)); r = roda("conferir"); assert r.returncode == 1 and "alterado ou danificado" in r.stderr, r.stderr
    r = roda(); assert r.returncode == 0 and "ATENÇÃO: extrato não atualizado" in r.stdout, r.stdout; ext.write_text(bom)
    # selo sem internet: avisa, não quebra nada e não deixa arquivo pela metade
    r = roda("selo", "ligar", HTTPS_PROXY="http://127.0.0.1:1", NO_PROXY=""); assert r.returncode == 0 and "não foi feito agora" in r.stdout, r.stdout + r.stderr
    assert roda(HTTPS_PROXY="http://127.0.0.1:1").returncode == 0 and not list(ext.parent.glob("selos/*")); assert "desligado" in roda("selo", "desligar").stdout
    assert not any("Conversa longa" in c or "metron" in c for c in corpos), "o aviso chegou ao modelo"
    sessao([("um", 20000), ("dois", 400000)], METRON_SO_MEDIR="1"); assert len(avisos()) == 2, "avisou durante análise"
    assert roda("aviso", "desligar").returncode == 0; sessao([("um", 20000), ("dois", 400000)]); assert len(avisos()) == 2, "avisou desligado"
    assert "ligado." in roda("aviso", "ligar").stdout
    # volta de uma pausa: avisa ao abrir, uma vez por pausa, e nada chega ao modelo
    t = sessao([("um", 20000), ("dois", 400000)]); assert "Esta etapa terminou?" in t and len(avisos()) == 3, (t[-1500:], eventos()[-3:])
    log = max(pathlib.Path(casa, ".claude/projects").glob("*/*.jsonl"), key=lambda x: x.stat().st_mtime); conv = log.stem
    t = sessao([], args=("--resume", conv)); assert len(avisos()) == 3, "avisou sem pausa"
    antigo = lambda m: time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(calendar.timegm(time.strptime(m[1], "%Y-%m-%dT%H:%M:%S")) - 7200))
    log.write_text(re.sub(r'(?<="timestamp":")(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)', antigo, log.read_text())); n = len(corpos)
    t = sessao([], args=("--resume", conv)); assert "o cache expirou na pausa" in t and "começar do zero com /clear" in t, t[-2500:]
    assert len(avisos()) == 4 and avisos()[-1]["momento"] == "volta" and avisos()[-1]["conversa"] == conv, eventos()[-3:]
    sessao([], args=("--resume", conv)); assert len(avisos()) == 4, "repetiu na mesma pausa"
    sessao([("seguir", 400000)], args=("--resume", conv)); assert not any("cache expirou" in c or "etapa terminou" in c for c in corpos), "a mensagem chegou ao modelo"; k = len(avisos())
    # 200 pedidos sem economia: desliga sozinho e explica
    sessao([("um", 20000), ("dois", 400000)]); assert len(avisos()) == k + 1; semente(250, time.time() + 1, nome="nova")
    os.remove(os.path.join(casa, ".metron/estado.json")); sessao([("um", 20000)]); time.sleep(2)
    assert "sem economia em" in roda("aviso").stdout, (roda("aviso").stdout, eventos()[-3:])
    assert not pathlib.Path(casa, ".metron/falhas.jsonl").exists(), pathlib.Path(casa, ".metron/falhas.jsonl").read_text()
    txt = pathlib.Path(casa, ".metron/eventos.jsonl").read_text(); assert "projeto" not in txt and casa not in txt
    # falha provocada: não interrompe e aparece no relatório
    r = subprocess.run([BIN, "gancho"], input="{quebrado", env=env, capture_output=True, text=True); assert r.returncode == 0 and r.stdout == ""
    assert "o plugin falhou 1 vezes" in roda().stdout
    r = roda("desinstalar"); assert r.returncode == 0, r.stderr; n = len(eventos()); sessao([("um", 20000), ("dois", 400000)]); assert len(eventos()) == n, "gancho ativo após remover"
    print("ok Claude Code real: instalar, avisar no fim da etapa e na volta da pausa, creditar /compact e /clear, desligar, falha visível, extrato, conferência, selo sem internet e remover")
finally: shutil.rmtree(casa, ignore_errors=True)
