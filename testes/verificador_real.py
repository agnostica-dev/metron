"""O verificador independente, em Python, confere o extrato gravado pelo programa e acusa qualquer alteração.
Uso: python3 verificador_real.py BINARIO"""
import json, os, pathlib, shutil, subprocess, sys, tempfile, uuid
from datetime import datetime, timedelta, timezone
BIN = os.path.abspath(sys.argv[1]); V = pathlib.Path(__file__).resolve().parent.parent / "verificador/verificar_extrato.py"
casa = tempfile.mkdtemp(prefix="casa "); p = pathlib.Path(casa, ".claude/projects/-x/c.jsonl"); p.parent.mkdir(parents=True); L = []
for d in (1, 2, 3, 9):
    t = (datetime.now(timezone.utc) - timedelta(days=d)).isoformat().replace("+00:00", "Z")
    L += [{"type": "user", "sessionId": "c", "timestamp": t, "message": {"content": "oi"}}, {"type": "assistant", "sessionId": "c", "timestamp": t, "message": {"id": str(uuid.uuid4()), "model": "claude-opus-5-5", "usage": {"input_tokens": 10, "output_tokens": 1000 * d}, "content": [{"type": "text", "text": "x"}]}}]
p.write_text("\n".join(map(json.dumps, L)))
env = {"HOME": casa, "PATH": os.environ["PATH"], "TZ": "UTC"}; M = pathlib.Path(casa, ".metron")
def v(): r = subprocess.run([sys.executable, "-I", str(V), str(M)], capture_output=True, text=True); return r.returncode, r.stdout
try:
    assert v()[0] == 2
    r = subprocess.run([BIN], env=env, capture_output=True, text=True); assert r.returncode == 0, r.stderr
    x = M / "extrato.jsonl"; linhas = x.read_text().splitlines(); assert len(linhas) >= 5, linhas
    c, o = v(); assert c == 0 and f"{len(linhas)} registros" in o, o
    sd = M / "selos"; sd.mkdir(exist_ok=True); h = json.loads(linhas[2])["hash"]; (sd / "00000003.txt").write_text(h + "\n"); assert v()[0] == 0
    (sd / "00000003.txt").write_text("0" * 64 + "\n"); assert v()[0] == 1; shutil.rmtree(sd)
    orig = x.read_text()
    for nome, mexe in [("número alterado", lambda ls: [ls[0], ls[1].replace('"pedidos":1', '"pedidos":2', 1), *ls[2:]]),
                       ("registro apagado", lambda ls: [ls[0], *ls[2:]]), ("ordem trocada", lambda ls: [ls[0], ls[2], ls[1], *ls[3:]]),
                       ("assinatura trocada", lambda ls: [*ls[:-1], ls[-1][:-10] + ('0' if ls[-1][-10] != '0' else '1') + ls[-1][-9:]])]:
        x.write_text("\n".join(mexe(orig.splitlines())) + "\n"); c, o = v(); assert c == 1, (nome, o)
        g = subprocess.run([BIN, "conferir"], env=env, capture_output=True, text=True); assert g.returncode != 0 or "divergência" in (g.stdout + g.stderr).lower() or "quebr" in (g.stdout + g.stderr).lower(), (nome, g.stdout)
    x.write_text(orig); assert v()[0] == 0
    print("ok verificador: extrato do programa conferido em Python; número, ordem, exclusão, assinatura e selo adulterados acusados")
finally:
    shutil.rmtree(casa, ignore_errors=True)
