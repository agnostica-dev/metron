"""Abre o relatório no Chrome e confere conteúdo, abas, somas, erros e larguras.
Uso: python3 navegador.py BINARIO PASTA_DAS_IMAGENS"""
import json, os, pathlib, random, re, sys, tempfile, time
sys.argv_ = sys.argv[:]; BIN, SAI = os.path.abspath(sys.argv[1]), pathlib.Path(sys.argv[2]).resolve()
src = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "ponta_a_ponta.py"), encoding="utf-8").read().split("\ndef paridade")[0]
sys.argv = ["x", BIN, os.path.join(os.path.dirname(os.path.abspath(__file__)), "referencia.py")]; exec(src)
from playwright.sync_api import sync_playwright
rg = random.Random(7); casa = tempfile.mkdtemp(); SAI.mkdir(parents=True, exist_ok=True)
nomes = ["-srv-loja-virtual", "-srv-api-pagamentos", "-srv-painel", "-srv-</script><img src=x onerror=alert(1)>".replace("/", "∕"), "-srv-" + "nome-muito-comprido-" * 5]
for i in range(34):
    L = [x for x in conversa(rg, f"s{i}", time.time() - rg.randint(0, 45) * 86400 - 60000) if x.get("message", {}).get("model") != "modelo-x" or i == 3]
    for x in L:
        u = x.get("message", {}).get("usage") if isinstance(x.get("message"), dict) else None
        if u: u["cache_read_input_tokens"] *= 1 + i % 4
    if i % 3: L.append({"type": "cost-state", "modelUsage": {"claude-opus-5-5": {"costUSD": 40 if i % 2 else 0}}})
    grava(casa, f"{nomes[min(i % 7, 4)]}/c{i}.jsonl", L)
# avisos seguidos: resumo manual logo depois do aviso
ev = []
for i in range(4):
    h = time.time() - (2 + 6 * i) * 86400; m = lambda k, t, lei, w: {"type": "assistant", "timestamp": ts(h + t), "message": {"id": f"e{i}_{k}", "model": "claude-opus-5-5", "usage": {"output_tokens": 500, "cache_creation_input_tokens": w, "cache_read_input_tokens": lei}, "content": []}}
    U = lambda t: {"type": "user", "timestamp": ts(h + t), "message": {"content": "oi"}}
    grava(casa, f"{nomes[0]}/eco{i}.jsonl", [U(0), m(0, 1, 0, 25000), m(1, 2, 420000, 900), {"type": "system", "subtype": "compact_boundary", "timestamp": ts(h + 60), "compactMetadata": {"trigger": "manual"}}, U(70)] + [m(9 + k, 71 + k, 30000 if k else 0, 1000 if k else 31000) for k in range(60)])
    ev.append({"tipo": "aviso", "quando": ts(h + 10), "conversa": f"eco{i}"})
h = time.time() - 4 * 86400; D = [U(0)]   # tarefa grande, com teste aprovado no meio
for k in range(160):
    x = m(500 + k, 1 + k, 20000 + 2500 * k, 2500)
    if k in (70, 120): x["message"]["content"] = [{"type": "tool_use", "id": f"t{k}", "name": "Bash", "input": {"command": "npm test" if k == 70 else "npm test | tail"}}]
    D.append(x)
    if k in (70, 120): D.append({"type": "user", "timestamp": ts(h + 1 + k), "message": {"content": [{"type": "tool_result", "tool_use_id": f"t{k}", "is_error": False, "content": "ok"}]}})
grava(casa, f"{nomes[1]}/grande.jsonl", D)
cx = pathlib.Path(casa, ".codex/sessions/2026/12/10"); cx.mkdir(parents=True); R = lambda t, tipo, c: json.dumps({"timestamp": ts(h + t), "type": tipo, "payload": c}); tot = [0, 0, 0, 0]; LX = [R(0, "session_meta", {"id": "cx1", "cwd": "/srv/loja-virtual"}), R(1, "event_msg", {"type": "user_message", "message": "oi"})]
for k in range(30):
    us = [20000 + 900 * k, 19000 + 900 * k, 800, 300]; tot = [a + b for a, b in zip(tot, us)]; N = ["input_tokens", "cached_input_tokens", "cache_write_input_tokens", "output_tokens"]
    LX.append(R(2 + k, "token_usage_record", {"response_id": f"cx{k}", "model": "gpt-6.2-sol", "usage": dict(zip(N, us)), "thread_token_usage": dict(zip(N, tot))}))
(cx / "rollout-demo.jsonl").write_text("\n".join(LX) + "\n")
p = pathlib.Path(casa, ".metron"); (p / "plugin").mkdir(parents=True); (p / "eventos.jsonl").write_text("".join(json.dumps(e) + "\n" for e in ev))
import datetime as DT
_a = DT.datetime.now(DT.timezone.utc); _l = lambda p, m, r, mi: json.dumps({"agente": "Claude Code", "janela_min": mi, "usado_pct": p, "renova_em": (_a + DT.timedelta(minutes=r)).isoformat(), "quando": (_a - DT.timedelta(minutes=m)).isoformat()})
os.makedirs(os.path.join(casa, ".metron"), exist_ok=True); open(os.path.join(casa, ".metron/leituras.jsonl"), "w").write("\n".join((_l(30, 50, 120, 300), _l(72, 0, 120, 300), _l(18, 0, 5000, 10080))) + "\n")
_p = os.path.join(casa, ".claude/projects/-home-ana-loja"); os.makedirs(_p, exist_ok=True); _z = lambda t: t.isoformat().replace("+00:00", "Z"); _L = []
for _i in range(120):
    _c, _s = ((30000, 2.1), (80000, 2.9), (150000, 4.2), (320000, 8.8))[_i % 4]; _t = _a - DT.timedelta(days=2) + DT.timedelta(minutes=_i)
    _L += [{"type": "user", "timestamp": _z(_t), "message": {"content": "x"}}, {"type": "assistant", "timestamp": _z(_t + DT.timedelta(seconds=_s)), "message": {"id": f"vel{_i}", "model": "claude-opus-5-5", "usage": {"input_tokens": 1, "output_tokens": 100, "cache_read_input_tokens": _c}, "content": [{"type": "text", "text": "y"}]}}]
_L.append({"type": "assistant", "timestamp": _z(_a - DT.timedelta(days=2) + DT.timedelta(minutes=121)), "error": "rate_limit", "message": {"id": "e", "model": "<synthetic>", "usage": {}, "content": []}})
open(os.path.join(_p, "vel.jsonl"), "w").write("\n".join(map(json.dumps, _L)))
for n, c in (("relatorio-diario", "true"), ("revisao de codigo com um nome comprido", "false"), ("relatorio-diario", "true")): roda(casa, "rodar", "--nome", n, "--", "/bin/" + c)
r = roda(casa); assert r.returncode == 0, r.stderr
url = "file://" + os.path.join(casa, "relatorio-tokens.html"); d = json.loads(roda(casa, "--json").stdout)
reais = lambda t: float(re.search(r"US\$ ([\d.]+,\d\d)", t)[1].replace(".", "").replace(",", "."))
with sync_playwright() as p:
    b = p.chromium.launch(executable_path="/usr/bin/google-chrome", args=["--no-sandbox"]); erros = []
    for nome, larg, tema in (("claro", 1200, "light"), ("escuro", 1200, "dark"), ("celular", 375, "light")):
        pg = b.new_page(viewport={"width": larg, "height": 900}, color_scheme=tema)
        pg.on("pageerror", lambda e: erros.append(str(e))); pg.on("console", lambda m: m.type == "error" and erros.append(m.text)); pg.on("dialog", lambda x: erros.append("dialogo")); pg.on("request", lambda q: q.url.startswith("http") and erros.append(q.url))
        pg.goto(url)
        for per in ("Hoje", "7 dias", "30 dias", "Tudo"):
            pg.get_by_role("tab", name=per).click(); assert pg.locator("#corpo section").count() >= 1
            assert pg.evaluate("document.documentElement.scrollWidth<=innerWidth"), (nome, per, "estoura a largura")
            if pg.locator(".num").count():
                tot = reais(pg.locator(".num b").first.inner_text()); partes = sum(reais(x) for x in pg.locator("section:has(h2:text('Para onde')) strong").all_inner_texts())
                assert abs(tot - partes) < .06, (per, tot, partes)
                if per == "30 dias": assert "economia simulada" in pg.inner_text("#corpo")
                if per == "Tudo": assert "avisos seguidos" in pg.inner_text("#corpo") and abs(reais(pg.locator("section:has(h2:text('Economia')) b").first.inner_text()) - d["geral"]["usd_economia"]) < .006; assert abs(tot - d["geral"]["usd"] - d["usd_internos"]) < .006
                det = pg.locator("section:has(h2:text-is('Detalhes'))"); ex = pg.locator("section:has(h2:text('Extrato de economia'))")
                assert ex.locator("tbody tr").count() == 4 and "registros encadeados e assinados" in ex.inner_text() and "divergentes" in pg.inner_text("#corpo") and pg.locator("section:has(h2:text('Automações')) tbody tr").count() == 2 and pg.locator("section:has(h2:text('Limites do plano')) tbody tr").count() == 3 and pg.locator("section:has(h2:text('Tempo de resposta')) tbody tr").count() >= 4
                sd = [(-1 if "-" in x else 1) * reais(x) for x in ex.locator("tbody td:nth-child(7)").all_inner_texts()]; assert abs(sum(sd) - d["geral"]["usd_economia"]) < .03, sd
                for t in ("Conversas", "Projetos", "Modelos", "Saídas de comando", "Tarefas") + (("Agentes",) if per in ("7 dias", "30 dias", "Tudo") else ()):
                    pg.get_by_role("button", name=t, exact=True).click()
                    while det.get_by_role("button", name="Mostrar mais").is_visible(): det.get_by_role("button", name="Mostrar mais").click()
                    v = sum(reais(x) for x in det.locator(f"tbody tr td:nth-child({det.locator('th').all_inner_texts().index('Custo') + 1})").all_inner_texts())
                    if t in ("Conversas", "Projetos", "Agentes"): assert abs(v - tot) < .01 * det.locator("tbody tr").count() + .01, (per, t, v, tot)
        pg.get_by_role("tab", name="30 dias").click(); pg.locator(".col").nth(5).hover(); assert pg.locator("#dica").is_visible(); pg.mouse.move(0, 0)
        pg.screenshot(path=str(SAI / f"{nome}.png"), full_page=True)
    assert not erros, erros; b.close()
print("ok navegador: 3 telas, 4 períodos, somas conferidas, sem erros e sem rede")
