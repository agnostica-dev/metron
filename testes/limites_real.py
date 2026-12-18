"""Limites, bloqueios e tempo de resposta com o Claude Code e o Codex verdadeiros e servidor simulado.
Uso: python3 limites_real.py BINARIO CAMINHO_DO_CLAUDE CAMINHO_DO_CODEX"""
import fcntl, http.server, json, os, pathlib, pty, re, select, shutil, struct, subprocess, sys, tempfile, termios, threading, time
from datetime import datetime, timedelta, timezone
BIN, CLA, CX = map(os.path.abspath, sys.argv[1:4]); modo = {"v": "ok", "pct": 50.0}; corpos = []
class H(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(s, *a): pass
    def do_GET(s): s.send_response(404); s.send_header("content-length", "0"); s.end_headers()
    def do_POST(s):
        t = s.rfile.read(int(s.headers.get("content-length", 0))).decode(); b = json.loads(t or "{}"); cod = s.path.endswith("/responses"); ag = int(time.time())
        if not cod and ("/messages" not in s.path or "count_tokens" in s.path): return s.do_GET()
        corpos.append(t); k = len(corpos)
        hd = {"x-codex-primary-used-percent": str(modo["pct"]), "x-codex-primary-window-minutes": "300", "x-codex-primary-reset-at": str(RENOVA), "x-codex-secondary-used-percent": "41", "x-codex-secondary-window-minutes": "10080", "x-codex-secondary-reset-at": str(RENOVA + 86400)} if cod else {}
        if modo["v"] == "limite":
            e = json.dumps({"error": {"type": "usage_limit_reached", "message": "x", "plan_type": "plus", "resets_at": ag + 3600}} if cod else {"type": "error", "error": {"type": "rate_limit_error", "message": "limite"}}).encode()
            s.send_response(429); [s.send_header(a, v) for a, v in {**hd, "x-should-retry": "false", "content-type": "application/json", "content-length": str(len(e))}.items()]; s.end_headers(); s.wfile.write(e); return
        s.send_response(200); [s.send_header(a, v) for a, v in hd.items()]; s.send_header("content-type", "text/event-stream"); s.send_header("connection", "close"); s.end_headers()
        if cod:
            it = {"type": "message", "id": f"m{k}", "role": "assistant", "status": "completed", "content": [{"type": "output_text", "text": "pronto", "annotations": []}]}; u = {"input_tokens": 20010, "input_tokens_details": {"cached_tokens": 20000}, "output_tokens": 100, "output_tokens_details": {"reasoning_tokens": 0}, "total_tokens": 20110}
            ev = [{"type": "response.created", "response": {"id": f"r{k}"}}, {"type": "response.output_item.done", "output_index": 0, "item": it}, {"type": "response.completed", "response": {"id": f"r{k}", "status": "completed", "output": [it], "usage": u}}]
        else:
            u = {"input_tokens": 10, "output_tokens": 1, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 20000}
            ev = [{"type": "message_start", "message": {"id": f"msg_{k}", "type": "message", "role": "assistant", "model": b["model"], "content": [], "stop_reason": None, "stop_sequence": None, "usage": u}}, {"type": "content_block_start", "index": 0, "content_block": {"type": "text", "text": ""}}, {"type": "content_block_delta", "index": 0, "delta": {"type": "text_delta", "text": "pronto"}}, {"type": "content_block_stop", "index": 0}, {"type": "message_delta", "delta": {"stop_reason": "end_turn", "stop_sequence": None}, "usage": {"output_tokens": 100}}, {"type": "message_stop"}]
        time.sleep(1.5)
        for e in ev: s.wfile.write(f"event: {e['type']}\ndata: {json.dumps(e)}\n\n".encode())
        s.close_connection = True
RENOVA = int(time.time()) + 4 * 3600
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H); threading.Thread(target=srv.serve_forever, daemon=True).start(); u = f"http://127.0.0.1:{srv.server_port}"
casa = tempfile.mkdtemp(prefix="casa com espaço "); proj = casa + "/SEGREDO"; binp = casa + "/b"; [os.makedirs(x) for x in (proj, binp, casa + "/.codex", casa + "/.claude")]; os.symlink(CLA, binp + "/claude"); os.symlink(CX, binp + "/codex"); ch = "dummy-key-000000000000"
pathlib.Path(casa, ".codex/config.toml").write_text(f'model="gpt-6.2-sol"\nmodel_provider="falso"\napproval_policy="never"\nsandbox_mode="danger-full-access"\n[model_providers.falso]\nname="falso"\nbase_url="{u}/v1"\nwire_api="responses"\nenv_key="CHAVE"\nrequest_max_retries=0\nstream_max_retries=0\n')
json.dump({"hasCompletedOnboarding": True, "theme": "dark", "customApiKeyResponses": {"approved": [ch[-20:]], "rejected": []}, "projects": {proj: {"hasTrustDialogAccepted": True, "hasCompletedProjectOnboarding": True}}}, open(casa + "/.claude.json", "w"))
env = {"PATH": binp + ":" + os.environ["PATH"], "HOME": casa, "LANG": "C.UTF-8", "TERM": "xterm-256color", "TZ": "America/Sao_Paulo", "ANTHROPIC_API_KEY": ch, "ANTHROPIC_BASE_URL": u, "CHAVE": "x", "NO_PROXY": "127.0.0.1", "no_proxy": "127.0.0.1", "DISABLE_AUTOUPDATER": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}
def gt(*a, entrada=None): return subprocess.run([BIN, *a], env=env, input=entrada, capture_output=True, text=True, timeout=120)
def ag(*c): return subprocess.run(c, cwd=proj, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120)
def sessao(*passos):
    pid, fd = pty.fork()
    if pid == 0: os.chdir(proj); os.execvpe("claude", ["claude", "--model", "claude-opus-5-5"], env)
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 45, 200, 0, 0)); out = b""
    def le(t):
        nonlocal out; f = time.time() + t
        while time.time() < f:
            if select.select([fd], [], [], .2)[0]:
                try: out += os.read(fd, 65536)
                except OSError: return
    le(7)
    for p in passos: os.write(fd, p.encode()); le(1); os.write(fd, b"\r"); le(6)
    os.write(fd, b"/exit"); le(1); os.write(fd, b"\r"); le(4)
    try: os.close(fd); os.waitpid(pid, 0)
    except OSError: pass
    return re.sub(r"\s+", " ", re.sub(r"\x1b\[[0-9;?]*[a-zA-Z]", " ", out.decode("utf8", "replace")))
ajustes, pasta = pathlib.Path(casa, ".claude/settings.json"), pathlib.Path(casa, ".metron")
def linha(p5, p7=10, r5=3600, **x): return gt("linha", entrada=json.dumps({"model": {"id": "x"}, "rate_limits": {"five_hour": {"used_percentage": p5, "resets_at": int(time.time()) + r5}, "seven_day": {"used_percentage": p7, "resets_at": RENOVA + 400000}}, **x}))
def leitura(p, minutos_atras, r): return json.dumps({"agente": "Claude Code", "janela_min": 300, "usado_pct": p, "renova_em": datetime.fromtimestamp(r, timezone.utc).isoformat(), "quando": (datetime.now(timezone.utc) - timedelta(minutes=minutos_atras)).isoformat()}) + "\n"
def para(): return gt("gancho", entrada=json.dumps({"hook_event_name": "Stop", "session_id": "z", "transcript_path": str(max(pathlib.Path(casa, ".claude/projects").rglob("*.jsonl"), key=os.path.getmtime))})).stdout
try:
    # Codex: percentual, renovação e bloqueio saem do log que o próprio Codex grava
    C = ("codex", "exec", "--skip-git-repo-check", "oi"); L = ("claude", "-p", "oi"); assert ag(*C).returncode == 0 and ag(*L).returncode == 0; modo["pct"] = 87.6; assert ag(*C).returncode == 0
    modo["v"] = "limite"; assert ag(*C).returncode and ag(*C).returncode and ag(*L).returncode and ag(*L).returncode; modo["v"] = "ok"; assert ag(*L).returncode == 0
    r = gt(); assert r.returncode == 0, r.stderr; t = r.stdout; h = datetime.fromtimestamp(RENOVA, timezone(timedelta(hours=-3)))
    assert re.search(r"Codex, limite de 5 horas: 87% usado, renova às .*" + h.strftime("%H:%M"), t) and "Codex, limite semanal: 41% usado" in t, t[t.index("LIMITES DO"):][:900]
    assert "Bloqueios por limite atingido: 2" in t and re.search(r"Codex: nas 5 horas anteriores, 2 pedidos", t) and re.search(r"Claude Code: nas 5 horas anteriores, 1 pedido e", t) and "uma conversa de" in t, t[t.index("LIMITES DO"):][:900]
    txt = pathlib.Path(casa, "medicao-tokens.txt").read_text(); assert "uma só conversa" in txt and "SEGREDO" not in txt; assert "limites do plano" in gt("limites").stdout.lower() or "desligado" in gt("limites").stdout
    # desligado por padrão: não toca nos ajustes
    assert gt("limites", "ligar").returncode == 1 and not ajustes.exists(); assert gt("instalar").returncode == 0; antes0 = ajustes.read_text() if ajustes.exists() else None
    # com barra própria da pessoa: continua igual, recebe a mesma entrada, e o resto do arquivo não muda
    espia = casa + "/minha barra.sh"; pathlib.Path(espia).write_text(f'#!/bin/sh\ncat > "{casa}/visto.json"; echo "MINHABARRA"; exit 0\n'); os.chmod(espia, 0o755)
    d = json.loads(antes0 or "{}"); d = {"zeta": 1, "statusLine": {"type": "command", "command": f'"{espia}"', "padding": 2}, **d, "alfa": {"b": [1, 2.50], "a": "ç<&>"}}; ajustes.write_text(json.dumps(d, indent=2, ensure_ascii=False) + "\n"); ajustes.chmod(0o640); orig = ajustes.read_text()
    r = gt("limites", "ligar", "--em", "80"); assert r.returncode == 0 and "ligado, a partir de 80%" in r.stdout, r.stderr; assert gt("limites", "ligar", "--em", "85%").returncode == 0
    n = json.loads(ajustes.read_text()); assert n["statusLine"] == {"type": "command", "command": "~/.metron/bin/metron linha", "padding": 2} and {**n, "statusLine": 0} == {**d, "statusLine": 0} and list(n) == list(d) and oct(ajustes.stat().st_mode)[-3:] == "640"
    k = len(corpos); t = sessao("um"); assert "MINHABARRA" in t, t[-1500:]; v = json.loads(pathlib.Path(casa, "visto.json").read_text()); assert v["model"]["id"].startswith("claude-opus-5-5") and "context_window" in v
    # o Claude Code de verdade mostra o aviso quando o agente termina, uma vez por janela, e nada chega ao modelo
    r5 = int(time.time()) + 3600; (pasta / "leituras.jsonl").write_text(leitura(40, 50, r5) + leitura(86, 0, r5)); t = sessao("dois", "tres")
    assert len(re.findall(r"Limite de 5 horas: 86% usado", t)) >= 1 and "no ritmo atual, acaba às" in t, t[-2500:]; ev = [json.loads(l) for l in (pasta / "eventos.jsonl").read_text().splitlines()]; assert sum(e["tipo"] == "aviso_limite" for e in ev) == 1; assert not any("86%" in c or "metron" in c for c in corpos)
    # regras do aviso: abaixo do escolhido e longe do fim não avisa; previsão perto avisa; janela nova avisa de novo; janela vencida não vale
    def caso(*ls): (pasta / "leituras.jsonl").write_text("".join(ls)); (pasta / "eventos.jsonl").unlink(missing_ok=True); return para()
    r5 += 30; assert not caso(leitura(50, 50, r5), leitura(52, 0, r5)); assert "60% usado" in caso(leitura(10, 50, r5), leitura(60, 0, r5)); assert not caso(leitura(99, 0, int(time.time()) - 5)); assert "esgotado" in caso(leitura(100, 0, r5)); assert para() == ""
    (pasta / "leituras.jsonl").write_text(leitura(95, 0, r5 + 18000)); assert "95% usado" in para()
    # barra da pessoa que falha mantém o código dela; entrada estranha não derruba
    for e in ("", "[]", "{", '{"rate_limits":null}', '{"rate_limits":{"five_hour":{"used_percentage":null}}}'): r = gt("linha", entrada=e); assert r.returncode == 0 and r.stdout == "MINHABARRA\n", (e, r)
    (pasta / "leituras.jsonl").unlink(); [linha(10) for _ in range(5)]; assert len((pasta / "leituras.jsonl").read_text().splitlines()) == 2, "repetiu leituras iguais"
    (pasta / "leituras.jsonl").write_text(leitura(5, 60 * 24 * 9, 1) * 8000); linha(11); assert (pasta / "leituras.jsonl").stat().st_size < 2000
    # desligar devolve o arquivo como era; desinstalar também
    r = gt("limites", "desligar"); assert r.returncode == 0 and ajustes.read_text() == orig, ajustes.read_text(); assert gt("limites", "desligar").returncode == 0 and ajustes.read_text() == orig; assert para() == ""
    for x in ("0", "100", "abc", "NaN"): assert gt("limites", "ligar", "--em", x).returncode == 1
    # sem barra: mostra a própria, e desligar tira; arquivo ilegível não é tocado; barra trocada pela pessoa é respeitada
    d2 = {a: b for a, b in d.items() if a != "statusLine"}; ajustes.write_text(json.dumps(d2, indent=2, ensure_ascii=False) + "\n"); limpo = ajustes.read_text(); gt("limites", "ligar"); r = linha(42.9); assert "Limite de 5 horas: 42% usado, renova às" in r.stdout and "limite semanal: 10% usado" in r.stdout, r.stdout
    x = json.loads(ajustes.read_text()); x["statusLine"]["command"] = "outra"; ajustes.write_text(json.dumps(x)); assert "foi trocada" in gt("limites").stdout; gt("limites", "desligar"); assert json.loads(ajustes.read_text())["statusLine"]["command"] == "outra"
    ajustes.write_text(limpo); gt("limites", "ligar"); assert gt("desinstalar").returncode == 0; assert "statusLine" not in ajustes.read_text() and json.loads(ajustes.read_text())["alfa"] == d["alfa"]
    gt("instalar"); ajustes.write_text("{ // meu\n"); r = gt("limites", "ligar"); assert r.returncode == 1 and "nada foi alterado" in r.stderr and ajustes.read_text() == "{ // meu\n"; ajustes.write_text(limpo)
    # tempo de resposta: o medido nos programas reais bate com a demora do servidor
    dd = json.loads(re.search(r"D\s*=\s*(\{.*?\});?\n", pathlib.Path(casa, "relatorio-tokens.html").read_text()).group(1)) if gt().returncode == 0 else None; assert dd["nbloqueios"] == 2 and dd["limites"] and dd["velocidades"] == []
    p = pathlib.Path(casa, ".claude/projects/-v/v.jsonl"); p.parent.mkdir(); Z = lambda t: t.isoformat().replace("+00:00", "Z"); t0 = datetime.now(timezone.utc) - timedelta(days=1); LL = []
    for i in range(100):
        c, seg = ((20000, 2), (150000, 4), (300000, 9))[i % 3]; t = t0 + timedelta(minutes=i); frio = i >= 60 and i % 3 == 2
        LL += [{"type": "user", "timestamp": Z(t), "message": {"content": "x"}}, *({"type": "assistant", "timestamp": Z(t + timedelta(seconds=s)), "message": {"id": f"v{i}", "model": "claude-opus-5-5", "usage": {"input_tokens": 1, "output_tokens": 5000 if i % 10 == 0 else 100, "cache_read_input_tokens": 0 if frio else c, "cache_creation_input_tokens": c if frio else 0}, "content": [{"type": "text", "text": "y"}]}} for s in (1, seg * (3 if frio else 1)))]
    p.write_text("\n".join(map(json.dumps, LL))); t = gt().stdout; t = t[t.index("TEMPO DE"):][:900]
    assert "até 50 mil tokens: 2,0 s em 3" in t and "de 100 a 200 mil tokens: 4,0 s em 3" in t and "mais de 200 mil tokens" not in t and "50 a 100" not in t, t
    esp = json.loads(gt("--json").stdout); print(f"ok limites: {len(corpos)} pedidos nos dois agentes; percentual e bloqueios do log real, barra da pessoa preservada, aviso uma vez por janela, previsão, tempo de resposta e remoção")
finally: shutil.rmtree(casa, ignore_errors=True)
