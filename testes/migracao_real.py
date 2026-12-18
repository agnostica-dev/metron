"""Instala a 0.10.0 (nome provisório) no Claude Code verdadeiro, migra para a atual e confere
que nada se perde. Uso: python3 migracao_real.py BINARIO BINARIO_0_10_0 CAMINHO_DO_CLAUDE"""
import hashlib, json, os, pathlib, subprocess, sys, tempfile, time
BIN, VELHO, CLA = map(os.path.abspath, sys.argv[1:4])
def nova():
    casa = pathlib.Path(tempfile.mkdtemp(prefix="casa com espaço ")); (casa / "b").mkdir(); os.symlink(CLA, casa / "b/claude"); (casa / ".claude").mkdir()
    (casa / ".claude/settings.json").write_text('{"model":"opus","statusLine":{"type":"command","command":"echo minha","padding":2},"z":1}')
    p = casa / ".claude/projects/-x/antiga.jsonl"; p.parent.mkdir(parents=True); t = time.time() - 90000
    p.write_text("".join(json.dumps({"type": "assistant", "sessionId": "antiga", "timestamp": time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(t + i)), "message": {"id": f"a{i}", "model": "claude-opus-5-5", "usage": {"output_tokens": 10, "cache_read_input_tokens": 300000}, "content": []}}) + "\n" for i in range(40)))
    env = {"HOME": str(casa), "PATH": f"{casa}/b:{os.environ['PATH']}", "TZ": "America/Sao_Paulo", "LANG": "C.UTF-8", "DISABLE_AUTOUPDATER": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}
    return casa, env
def r(env, *a, entrada="", ok=True):
    x = subprocess.run(a, env=env, input=entrada, capture_output=True, text=True, timeout=120); assert (x.returncode == 0) == ok, (a, x.stdout[-800:], x.stderr[-800:]); return x.stdout + x.stderr
def barra(c): return json.loads((c / ".claude/settings.json").read_text())
def arquivos(d): return {str(f.relative_to(d)): hashlib.sha256(f.read_bytes()).hexdigest() for f in sorted(d.rglob("*")) if f.is_file() and f.relative_to(d).parts[0] not in ("bin", "plugin")}
casa, env = nova(); antiga, atual = casa / ".gestaotokens", casa / ".metron"
r(env, VELHO, "instalar"); r(env, VELHO, "limites", "ligar", "--em", "60"); r(env, VELHO, "automacao", "limite", "rotina", "--dia", "5"); r(env, VELHO)
assert barra(casa)["statusLine"]["command"] == "~/.gestaotokens/bin/gestaotokens linha" and "gestaotokens@gestaotokens" in r(env, "claude", "plugin", "list")
antes = arquivos(antiga); linhas = (antiga / "extrato.jsonl").read_text(); assert linhas and "extrato.chave" in antes
# sem instalar, a versão nova continua no histórico antigo e não abre um segundo
r(env, BIN); assert not atual.exists() and (antiga / "extrato.jsonl").read_text().startswith(linhas); antes = arquivos(antiga); linhas = (antiga / "extrato.jsonl").read_text()
# sem o Claude Code, nada muda
r({**env, "PATH": "/usr/bin:/bin"}, BIN, "instalar", ok=False); assert not atual.exists() and arquivos(antiga) == antes
s = r(env, BIN, "instalar"); assert "Histórico e extrato mantidos" in s, s
assert atual.is_dir() and not atual.is_symlink() and antiga.is_symlink() and arquivos(atual) == antes, "arquivo perdido ou alterado"
b = barra(casa); assert b["statusLine"] == {"type": "command", "command": "~/.metron/bin/metron linha", "padding": 2} and list(b)[0] == "model" and b["z"] == 1, b
l = r(env, "claude", "plugin", "list"); assert "metron@metron" in l and "gestaotokens" not in l, l; assert "gestaotokens" not in r(env, "claude", "plugin", "marketplace", "list")
assert not (atual / "plugin/gestaotokens").exists() and "gestaotokens" not in next((atual / "plugin").rglob("hooks.json")).read_text()
s = r(env, f"{atual}/bin/metron"); assert "metron.agnostica.dev 0.17.0" in s and (atual / "extrato.jsonl").read_text().startswith(linhas); s = r(env, f"{atual}/bin/metron", "conferir"); assert "Nenhuma divergência" in s, s
assert "a partir de 60%" in r(env, f"{atual}/bin/metron", "limites") and "rotina" in r(env, f"{atual}/bin/metron", "automacao")
# conversa aberta e automação agendada com o caminho antigo
v = str(antiga / "bin/gestaotokens"); assert "0.17.0" in r(env, v, "--versao"); assert r(env, v, "rodar", "--nome", "rotina", "--", "echo", "certo").startswith("certo"); r(env, v, "gancho", entrada='{"hook_event_name":"SessionEnd","reason":"clear","session_id":"x","transcript_path":"/x/y"}')
assert "fim_clear" in (atual / "eventos.jsonl").read_text()
r(env, BIN, "instalar"); r(env, VELHO, "--versao"); assert "0.17.0" in r(env, v, "--versao") and barra(casa) == b  # repetir não muda nada
r(env, BIN, "desinstalar"); assert barra(casa)["statusLine"]["command"] == "echo minha" and not os.path.lexists(antiga) and (atual / "extrato.jsonl").exists() and "metron" not in r(env, "claude", "plugin", "list")
# instalação nova: nenhum rastro do nome provisório
casa, env = nova(); r(env, BIN, "instalar"); r(env, f"{casa}/.metron/bin/metron"); assert not os.path.lexists(casa / ".gestaotokens") and not any("gestaotokens" in str(f) for f in casa.rglob("*"))
# interrompida logo depois de renomear: rodar de novo termina
casa, env = nova(); r(env, VELHO, "instalar"); r(env, VELHO, "limites", "ligar"); os.rename(casa / ".gestaotokens", casa / ".metron"); os.symlink(".metron", casa / ".gestaotokens"); r(env, BIN, "instalar"); l = r(env, "claude", "plugin", "list"); assert "metron@metron" in l and "gestaotokens" not in l and "metron linha" in barra(casa)["statusLine"]["command"]
# duas pastas: não escolhe pela pessoa
casa, env = nova(); r(env, VELHO, "instalar"); (casa / ".metron").mkdir(); s = r(env, BIN, "instalar", ok=False); assert "duas pastas" in s and (casa / ".gestaotokens").is_dir()
print("ok migração: histórico, extrato, barra, automação, caminho antigo, repetição, interrupção, remoção")
