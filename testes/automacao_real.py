"""Automações com o Claude Code e o Codex verdadeiros e servidor simulado: custo, limites, alertas e falhas.
Uso: python3 automacao_real.py BINARIO CAMINHO_DO_CLAUDE CAMINHO_DO_CODEX"""
import http.server, json, os, pathlib, shutil, signal, subprocess, sys, tempfile, threading, time
BIN, CLA, CX = map(os.path.abspath, sys.argv[1:4])
ped, trava = [], threading.Lock()
P = {"claude-opus-5-5": (4, 20, .2), "claude-haiku-4-5": (1, 5, .1), "gpt-6.2-sol": (2, 10, .1), "gpt-6-luna": (.1, .5, .01)}
class H(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(s, *a): pass
    def do_GET(s): s.send_response(404); s.send_header("content-length", "0"); s.end_headers()
    def do_POST(s):
        t = s.rfile.read(int(s.headers.get("content-length", 0))).decode(); b = json.loads(t or "{}"); cod = s.path.endswith("/responses")
        if not cod and ("/messages" not in s.path or "count_tokens" in s.path): return s.do_GET()
        with trava: ped.append({"modelo": b["model"], "codex": cod, "t": time.time(), "corpo": t}); k = len(ped)
        if "devagar" in t: time.sleep(1.2)
        n = t.count('"tool_result"') + t.count('custom_tool_call_output'); repete = "REPETIR" in t and n < 6
        s.send_response(200); s.send_header("content-type", "text/event-stream"); s.send_header("connection", "close"); s.end_headers()
        if cod:
            item = {"type": "message", "id": f"m{k}", "role": "assistant", "status": "completed", "content": [{"type": "output_text", "text": "pronto", "annotations": []}]}
            u = {"input_tokens": 20010, "input_tokens_details": {"cached_tokens": 20000}, "output_tokens": 100, "output_tokens_details": {"reasoning_tokens": 0}, "total_tokens": 20110}
            ev = [{"type": "response.created", "response": {"id": f"r{k}"}}, {"type": "response.output_item.done", "output_index": 0, "item": item}, {"type": "response.completed", "response": {"id": f"r{k}", "status": "completed", "output": [item], "usage": u}}]
        else:
            u = {"input_tokens": 10, "output_tokens": 1, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 20000}
            bl, de = ({"type": "tool_use", "id": f"toolu_{k}", "name": "Bash", "input": {}}, {"type": "input_json_delta", "partial_json": json.dumps({"command": "echo igual", "description": "x"})}) if repete else ({"type": "text", "text": ""}, {"type": "text_delta", "text": "pronto"})
            ev = [{"type": "message_start", "message": {"id": f"msg_{k}", "type": "message", "role": "assistant", "model": b["model"], "content": [], "stop_reason": None, "stop_sequence": None, "usage": u}}, {"type": "content_block_start", "index": 0, "content_block": bl}, {"type": "content_block_delta", "index": 0, "delta": de}, {"type": "content_block_stop", "index": 0}, {"type": "message_delta", "delta": {"stop_reason": "tool_use" if repete else "end_turn", "stop_sequence": None}, "usage": {"output_tokens": 100}}, {"type": "message_stop"}]
        for e in ev: s.wfile.write(f"event: {e['type']}\ndata: {json.dumps(e)}\n\n".encode())
        s.close_connection = True
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H); threading.Thread(target=srv.serve_forever, daemon=True).start()
casa = tempfile.mkdtemp(prefix="casa "); proj = os.path.join(casa, "segredo"); binp = os.path.join(casa, "b"); [os.makedirs(x) for x in (proj, binp, casa + "/.codex", casa + "/.claude")]
os.symlink(CLA, binp + "/claude"); os.symlink(CX, binp + "/codex"); ch = "dummy-key-000000000000"; u = f"http://127.0.0.1:{srv.server_port}"
pathlib.Path(casa, ".codex/config.toml").write_text(f'model="gpt-6.2-sol"\nmodel_provider="falso"\napproval_policy="never"\nsandbox_mode="danger-full-access"\n[model_providers.falso]\nname="falso"\nbase_url="{u}/v1"\nwire_api="responses"\nenv_key="CHAVE"\n')
json.dump({"hasCompletedOnboarding": True, "customApiKeyResponses": {"approved": [ch[-20:]], "rejected": []}, "projects": {proj: {"hasTrustDialogAccepted": True}}}, open(casa + "/.claude.json", "w"))
env = {"PATH": binp + ":" + os.environ["PATH"], "HOME": casa, "LANG": "C.UTF-8", "TZ": "America/Sao_Paulo", "ANTHROPIC_API_KEY": ch, "ANTHROPIC_BASE_URL": u, "CHAVE": "x", "NO_PROXY": "127.0.0.1", "no_proxy": "127.0.0.1", "DISABLE_AUTOUPDATER": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "ANTHROPIC_MODEL": "claude-opus-5-5"}
def gt(*a, **e): return subprocess.run([BIN, *a], cwd=proj, env={**env, **e}, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120)
def rodar(nome, *c, **e):
    n = len(ped); r = gt("rodar", "--nome", nome, "--", *c, **e); return r, [p for p in ped[n:]]
def rodadas(): return [c["dados"] for c in (json.loads(l)["corpo"] for l in pathlib.Path(casa, ".metron/extrato.jsonl").read_text().splitlines()) if c["tipo"] == "execucao"]
def custo(ps): return sum((10 * P[p["modelo"]][0] + 100 * P[p["modelo"]][1] + 20000 * P[p["modelo"]][2]) / 1e6 for p in ps)
def igual(ps, i=-1): d = rodadas()[i]; assert abs(d["usd"] - custo(ps)) < 1e-9 and d["pedidos"] == len(ps), (d, custo(ps), len(ps)); return d
C = ("claude", "-p", "--dangerously-skip-permissions")
if os.getuid() == 0: env["IS_SANDBOX"] = "1"
try:
    # sem o plugin instalado: liga pela pasta e pelo horário; a saída do comando chega intacta
    puro = subprocess.run([*C, "oi"], cwd=proj, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True); r, ps = rodar("rotina", *C, "oi")
    assert r.returncode == 0 and r.stdout == puro.stdout == "pronto\n" and "rotina: US$" in r.stderr, (r, puro); d = igual(ps); assert not d.get("atribuicao_incerta") and not d.get("alertas"), d
    r, ps = rodar("codex", "codex", "exec", "--skip-git-repo-check", "oi"); assert r.returncode == 0 and r.stdout == "pronto\n", r; igual(ps)
    r, ps = rodar("misto", "sh", "-c", f"cd / && cd '{proj}' && {' '.join(C)} um && codex exec --skip-git-repo-check dois && exit 3"); assert r.returncode == 3; d = igual(ps); assert len(d["conversas"]) == 2 and d["codigo_de_saida"] == 3
    r = gt("instalar"); assert r.returncode == 0, r.stderr
    # continuar uma conversa antiga: conta só o que foi feito agora
    r, ps = rodar("rotina", *C, "--continue", "mais"); igual(ps); assert len(ps) == 1
    # com o plugin, duas ao mesmo tempo na mesma pasta não se misturam; e nada extra na saída
    ini = len(ped); X = [subprocess.Popen([BIN, "rodar", "--nome", n, "--", *C, "--output-format", "stream-json", "--verbose", f"devagar {n}"], cwd=proj, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True) for n in ("par-a", "par-b")]
    for x in X: o, e = x.communicate(timeout=90); assert x.returncode == 0 and "ALERTA" not in o and "Conversa longa" not in o and all(json.loads(l) for l in o.splitlines()), o[-800:]
    for d in rodadas()[-2:]: m = [p for p in ped[ini:] if f"devagar {d['nome']}" in p["corpo"]]; assert abs(d["usd"] - custo(m)) < 1e-9 and m and not d.get("atribuicao_incerta"), d
    # o Codex não tem ligação: ao mesmo tempo, na mesma pasta, o custo é marcado como incerto
    X = [subprocess.Popen([BIN, "rodar", "--nome", n, "--", "codex", "exec", "--skip-git-repo-check", "devagar"], cwd=proj, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE) for n in ("cx-a", "cx-b")]
    [x.communicate(timeout=90) for x in X]; assert any(d.get("atribuicao_incerta") for d in rodadas()[-2:]), rodadas()[-2:]
    # limites
    for ruim in (["--acao", "impedir"], ["--dia", "1", "--acao", "trocar"], ["--dia", "1", "--acao", "trocar", "--modelo", "inexistente"], ["--dia", "-1"], ["--dia", "1", "--acao", "parar"]): assert gt("automacao", "limite", "rotina", *ruim).returncode == 1, ruim
    assert gt("automacao", "limite", "rotina", "--dia", "0.001", "--acao", "impedir").returncode == 0
    r, ps = rodar("rotina", *C, "oi"); assert r.returncode == 75 and not ps and r.stdout == "" and "não começou" in r.stderr and rodadas()[-1]["impedida"], (r, ps)
    r, ps = rodar("outra", *C, "oi"); assert r.returncode == 0 and ps, "o limite de uma automação afetou outra"
    assert gt("automacao", "limite", "rotina", "--dia", "0.001").returncode == 0
    r, ps = rodar("rotina", *C, "oi"); assert r.returncode == 0 and len(ps) == 1 and "A execução segue" in r.stderr; igual(ps)
    assert gt("automacao", "limite", "rotina", "--mes", "0.001", "--acao", "trocar", "--modelo", "claude-haiku-4-5").returncode == 0
    for c in ([*C, "oi"], [*C, "--model", "claude-opus-5-5", "oi"], [*C, "--model=claude-opus-5-5", "oi"], ["sh", "-c", " ".join(C) + " oi"]):
        r, ps = rodar("rotina", *c, ANTHROPIC_MODEL="claude-opus-5-5"); assert r.returncode == 0 and [p["modelo"] for p in ps] == ["claude-haiku-4-5"], (c, [p["modelo"] for p in ps], r.stderr); assert igual(ps)["modelo_trocado_para"] == "claude-haiku-4-5"
    assert gt("automacao", "limite", "codex", "--dia", "0.0001", "--acao", "trocar", "--modelo", "gpt-6-luna").returncode == 0
    r, ps = rodar("codex", "codex", "exec", "--skip-git-repo-check", "oi"); assert [p["modelo"] for p in ps] == ["gpt-6-luna"], r.stderr; igual(ps)
    assert gt("automacao", "limite", "codex", "--dia", "0.0001", "--acao", "trocar", "--modelo", "claude-haiku-4-5").returncode == 0
    r, ps = rodar("codex", "codex", "exec", "--skip-git-repo-check", "oi"); assert [p["modelo"] for p in ps] == ["gpt-6.2-sol"] and "Não foi possível trocar" in r.stderr, r.stderr
    # repetição e limite por execução: avisa enquanto roda, e a execução termina sozinha
    gt("automacao", "limite", "laço", "--execucao", "0.02", "--dia", "0.03"); x = subprocess.Popen([BIN, "rodar", "--nome", "laço", "--", *C, "devagar REPETIR"], cwd=proj, env={**env, "METRON_INTERVALO": "200ms"}, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    vi = {}
    for l in x.stderr:
        for c in ("repetindo", "por execução é", "durante esta execução"):
            if c in l: vi[c] = time.time()
    x.wait(); assert x.returncode == 0 and x.stdout.read() == "pronto\n" and len(vi) == 3 and max(vi.values()) < ped[-1]["t"] + 1, (vi, ped[-1]["t"]); assert len(rodadas()[-1]["alertas"]) == 3 and rodadas()[-1]["usd_repeticao"] > 0
    # custo fora do normal
    for _ in range(5): rodar("comum", *C, "oi")
    r, ps = rodar("comum", *C, "REPETIR"); assert "vezes o valor típico" in r.stderr, r.stderr; igual(ps)
    # falhas
    r, _ = rodar("erro", "programa-que-nao-existe"); assert r.returncode == 127 and rodadas()[-1]["codigo_de_saida"] == 127
    x = subprocess.Popen([BIN, "rodar", "--nome", "sinal", "--", "sleep", "60"], cwd=proj, env=env, stderr=subprocess.DEVNULL); time.sleep(1); x.send_signal(signal.SIGTERM); assert x.wait(20) == 143 and rodadas()[-1]["codigo_de_saida"] == 143
    n = len(ped); x = subprocess.Popen([BIN, "rodar", "--nome", "morta", "--", *C, "devagar"], cwd=proj, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL); time.sleep(1); x.kill(); x.wait(); time.sleep(5); m = ped[n:]
    rodar("depois", *C, "oi"); d = [d for d in rodadas() if d["nome"] == "morta"]; assert len(d) == 1 and d[0]["codigo_de_saida"] == -1 and abs(d[0]["usd"] - custo(m)) < 1e-9 and m, (d, custo(m)); assert not list(pathlib.Path(casa, ".metron/rodando").iterdir())
    r = gt("rodar", "--nome", "fora", "--", BIN, "rodar", "--nome", "dentro", "--", *C, "oi"); assert r.returncode == 0 and rodadas()[-1]["nome"] == "fora" and not any(d["nome"] == "dentro" for d in rodadas())
    # relatório: soma tudo, esconde os nomes no arquivo de compartilhar, e o extrato confere
    r = gt(); assert r.returncode == 0 and "AUTOMAÇÕES" in r.stdout and "rotina: US$" in r.stdout, r.stderr; txt = pathlib.Path(casa, "medicao-tokens.txt").read_text()
    assert "automacao-1: US$" in txt and not any(n in txt for n in ("rotina", "laço", "comum", "segredo")) and "Sem nome: US$" in txt, txt[-2500:]
    r = gt("conferir"); assert r.returncode == 0 and "Nenhuma divergência" in r.stdout, r.stdout + r.stderr; assert not any("metron" in p["corpo"] for p in ped), "algo do plugin chegou ao modelo"
    # extrato alterado: avisa, não aplica limite e não impede a automação
    gt("automacao", "limite", "rotina", "--dia", "0.001", "--acao", "impedir"); e = pathlib.Path(casa, ".metron/extrato.jsonl"); e.write_text(e.read_text().replace('"rotina"', '"rotinb"', 1)); r, ps = rodar("rotina", *C, "oi"); assert r.returncode == 0 and ps and "limites não aplicados" in r.stderr, r.stderr
    print(f"ok automações: {len(ped)} pedidos nos dois agentes; custo exato, limites avisar, impedir e trocar, alertas durante a execução, simultâneas, interrompidas e aninhadas")
finally: shutil.rmtree(casa, ignore_errors=True)
