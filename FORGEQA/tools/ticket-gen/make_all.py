#!/usr/bin/env python3
"""make_all.py — regenerate every derived file in the FORGEQA/ spec pack and validate it.

  python3 FORGEQA/tools/ticket-gen/make_all.py            # tickets → plan → swimlane → map → Jira → checks
  python3 FORGEQA/tools/ticket-gen/make_all.py --screens  # also re-render ui/screens/*.png (needs Playwright)

Order: build.py (tickets/*.json, plan/graph.json) → gen_plan.py (plan/*.md, schedule.json) →
gen_swimlane.py (plan/CURSOR_SWIMLANE.pdf) → gen_map.py (plan/BUILD_MAP.html) → gen_jira.py
(JIRA_IMPORT.json, tickets/JIRA_IMPORT.csv) → gen_rules.py (repo-root/ templates) → validation against a
simulated repo (bootstrap.sh run in a temp dir) → plan/PACK-VALIDATION.md.
Edit tickets in t_*.py, dependencies/lock folders in deps.py, never the generated files.
"""
import os, sys, json, re, glob, subprocess, datetime

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
sys.path.insert(0, HERE)
from layout import PACK, SEED, TEMPLATE_SEED, source_of
MOD = PACK
import tempfile, shutil, filecmp
SIM = tempfile.mkdtemp(prefix="forgeqa-repo-")   # simulated ADDI/HOS-FORGEQA checkout: FORGEQA/ + bootstrap output
os.symlink(ROOT, os.path.join(SIM, PACK))


def run(script, *args):
    r = subprocess.run([sys.executable, os.path.join(HERE, script), *args], capture_output=True, text=True)
    print(f"· {script}: {(r.stdout.strip().splitlines() or [''])[-1]}")
    if r.returncode: print(r.stdout, r.stderr); sys.exit(f"{script} failed")
    return r.stdout


if "--screens" in sys.argv:
    run("gen_screens.py"); run("render_screens.py", os.path.join(ROOT, "ui", "screens"))
run("build.py"); run("gen_plan.py"); run("gen_swimlane.py"); run("gen_map.py"); run("gen_jira.py"); run("gen_rules.py")

r = subprocess.run(["bash", os.path.join(PACK, "bootstrap.sh")], cwd=SIM, capture_output=True, text=True)
print("· bootstrap.sh (simulated repo):", (r.stdout.strip().splitlines() or [""])[-1])
REPO = SIM

checks = []
def check(name, ok, detail=""):
    checks.append((name, ok, detail)); print(f"  {'PASS' if ok else 'FAIL'}  {name}{' — ' + detail if detail else ''}")

# 1 every JSON parses
bad = []
for p in glob.glob(os.path.join(ROOT, "**", "*.json"), recursive=True):
    try: json.load(open(p))
    except Exception as e: bad.append(f"{os.path.relpath(p, REPO)}: {e}")
check("every .json file parses", not bad, "; ".join(bad[:5]))

# 2 YAML (OpenAPI, skills, examples) parses
try:
    import yaml
    bad = []
    for p in glob.glob(os.path.join(ROOT, "**", "*.y*ml"), recursive=True):
        try: list(yaml.safe_load_all(open(p)))
        except Exception as e: bad.append(f"{os.path.relpath(p, REPO)}: {str(e).splitlines()[0]}")
    check("every .yaml file parses", not bad, "; ".join(bad[:5]))
except ImportError:
    check("every .yaml file parses", True, "skipped (pyyaml not installed)")

d = json.load(open(os.path.join(ROOT, "tickets", "forge-qa-tickets.json")))
T = {t["tempId"]: t for t in d["tickets"]}

# 3 ticket links + design links resolve in the bootstrapped repo
miss = []
for t in T.values():
    for l in t.get("links", []):
        u = l["url"]
        if not u.startswith("http") and not os.path.exists(os.path.join(REPO, u)): miss.append(f"{t['tempId']}→{u}")
    ui = t.get("userInterface") or {}
    if ui.get("designLink") and not os.path.exists(os.path.join(REPO, ui["designLink"])): miss.append(f"{t['tempId']}→{ui['designLink']}")
check("every ticket link resolves in the repo after bootstrap (pack file or seeded live contract)", not miss, "; ".join(miss[:8]))

# 4 documents named in ticket text exist after bootstrap, or are created by the ticket itself or one of its blockers
DOC_RE = re.compile(r"(?<![\w./@:-])((?:FORGEQA/[\w./-]+|api/openapi/[\w./-]+|db/migrations/[\w./-]+|fixtures/data/[\w./-]+|docs/technical/[\w./-]+|docs/user/[\w./-]+|schemas/[\w./-]+|examples/[\w./-]+|install/[\w./-]+)\.(?:md|json|yaml|yml|html|png|pdf|sql|csv|txt|sh|tf))")
import functools
@functools.lru_cache(None)
def anc(i):
    s_ = set()
    for b in T[i]["blockedByTempIds"]: s_ |= {b} | anc(b)
    return frozenset(s_)
owner_of = lambda path: [i for i, t in T.items() for p in t["technicalDetails"]["services"] if path == p or path.startswith(p.rstrip("/") + "/")]
miss, later = set(), set()
for t in T.values():
    blob = json.dumps(t, ensure_ascii=False)
    for m in DOC_RE.findall(blob):
        if "*" in m or "<" in m or os.path.exists(os.path.join(REPO, m)): continue
        if re.match(r"db/migrations/\d{3}_[\w-]+\.sql$", m): continue   # a new numbered migration (append-only folder)
        own = owner_of(m)
        if not own: miss.add(f"{t['tempId']}:{m}")
        elif not any(o == t["tempId"] or o in anc(t["tempId"]) for o in own): later.add(f"{t['tempId']}:{m} (made by {','.join(own)})")
check("documents referenced in ticket text exist after bootstrap, or are created by the ticket itself or one of its blockers",
      not miss and not later, "; ".join(sorted(miss)[:6] + sorted(later)[:6]))

# 5 implementation never writes into the read-only spec pack
off = [f"{i}:{p}" for i, t in T.items() for p in t["technicalDetails"]["services"] if p == MOD or p.startswith(MOD + "/")]
check("no lock folder inside FORGEQA/ (the spec pack stays read-only; code lives at the repo root)", not off, "; ".join(off))

# 6 UI tickets ↔ screens
scr = json.load(open(os.path.join(ROOT, "ui", "screens", "screens.json")))
u_no = [i for i in T if T[i].get("userInterface") and not T[i]["userInterface"].get("designLink")]
s_no = [s["id"] for s in scr if not s["tickets"]]
files = [f"{s['id']}-{s['slug']}.{x}" for s in scr for x in ("html", "png") if not os.path.exists(os.path.join(ROOT, "ui", "screens", f"{s['id']}-{s['slug']}.{x}"))]
check("every console ticket names its screen files; every screen has a ticket; files exist", not (u_no or s_no or files), f"{u_no} {s_no} {files[:4]}")

# 7 schedule: no lock clash between concurrently running tickets; deps respected
S = json.load(open(os.path.join(ROOT, "plan", "schedule.json")))
ST = {t["id"]: t for t in S["tickets"]}
ov = lambda a, b: a == b or a.startswith(b.rstrip("/") + "/") or b.startswith(a.rstrip("/") + "/")
clash = [(a, b) for a in ST for b in ST if a < b and ST[a]["start"] < ST[b]["end"] - 1e-9 and ST[b]["start"] < ST[a]["end"] - 1e-9
         and any(ov(x, y) for x in ST[a]["locks"] for y in ST[b]["locks"])]
early = [i for i, t in ST.items() for b in t["deps"] if ST[b]["end"] > t["start"] + 1e-9]
over = max(len(e["running"]) for e in S["events"]) > len(S["people"]) * S["agentsPerPerson"]
check("schedule: no two concurrent agents share a lock folder", not clash, str(clash[:5]))
check("schedule: nothing starts before its blockers merge; agent cap respected", not early and not over, str(early[:5]))

# 8 Jira JSON
J = json.load(open(os.path.join(ROOT, "JIRA_IMPORT.json")))
iss = J["projects"][0]["issues"]; ids = {x["externalId"] for x in iss}
okl = all(l["sourceId"] in ids and l["destinationId"] in ids and l["name"] == "Blocks" for l in J["links"])
nlinks = sum(len(t["blockedByTempIds"]) for t in T.values())
longd = [x["externalId"] for x in iss if len(x["description"]) >= 32767]
badp = [x["externalId"] for x in iss if x["priority"] not in ("Highest", "High", "Medium", "Low", "Lowest")]
badl = [x["externalId"] for x in iss for l in x["labels"] if " " in l]
check("JIRA_IMPORT.json: one issue per ticket, Blocks links resolve, descriptions < 32767, valid priorities, labels without spaces",
      ids == set(T) and okl and len(J["links"]) == nlinks and not longd and not badp and not badl,
      f"issues {len(iss)} links {len(J['links'])}/{nlinks} long {longd} prio {badp} labels {badl[:3]}")
import csv
rows = list(csv.reader(open(os.path.join(ROOT, "tickets", "JIRA_IMPORT.csv"), newline="")))
check("JIRA_IMPORT.csv: header + 9 epics + one row per ticket", len(rows) == 1 + 9 + len(T), f"{len(rows)} rows")

# 9 plan files present
need = ["bootstrap.sh", "repo-root/AGENTS.md", "repo-root/CLAUDE.md", "spec/DOCS.md", "plan/BUILD_PLAN.md", "plan/CURSOR_PLAN.md", "plan/CURSOR_SWIMLANE.pdf", "plan/CURSOR_SWIMLANE-page1.png", "plan/BUILD_MAP.html",
        "plan/schedule.json", "plan/graph.json", "plan/ESTIMATE.md", "plan/AGENT_AUDIT.md", "JIRA_IMPORT.json", "tickets/JIRA_IMPORT_README.md",
        "spec/CURSOR_PREAMBLE.md", "spec/PORTS.md", "spec/FRONTEND.md", "README.md"]
missing = [n for n in need if not os.path.exists(os.path.join(ROOT, n))]
check("plan, Jira and entry files present", not missing, str(missing))
audit = open(os.path.join(ROOT, "plan", "AGENT_AUDIT.md")).read()
check("agent audit: every ticket READY", "| FIX |" not in audit, re.search(r"\*\*(\d+ / \d+) READY", audit).group(1))

# 10 Cursor rules installed by bootstrap: frontmatter, size, @references, globs
rd = os.path.join(REPO, ".cursor", "rules", "forge-qa"); bad = []
rules = sorted(glob.glob(os.path.join(rd, "*.mdc")))
for f in rules:
    txt = open(f).read(); name = os.path.basename(f)
    if not txt.startswith("---\n") or txt.count("---\n") < 2: bad.append(f"{name}: frontmatter"); continue
    fm = txt.split("---\n")[1]
    if "description:" not in fm or "alwaysApply:" not in fm: bad.append(f"{name}: fields")
    if txt.count("\n") >= 500: bad.append(f"{name}: over 500 lines")
    always = "alwaysApply: true" in fm
    globs_line = [l for l in fm.splitlines() if l.startswith("globs:")][0][6:].strip()
    if not always and not globs_line: bad.append(f"{name}: no globs")
    for ref in re.findall(r"@((?:FORGEQA|docs|api|db|tasks)/[\w./-]+)", txt):
        if not os.path.exists(os.path.join(REPO, ref)): bad.append(f"{name}: missing @{ref}")
always_on = [os.path.basename(f) for f in rules if "alwaysApply: true" in open(f).read()]
cl = os.path.join(REPO, "CLAUDE.md")
if not os.path.exists(cl): bad.append("CLAUDE.md missing")
else:
    for ref in re.findall(r"^@(\S+)", open(cl).read(), re.M):
        if not os.path.exists(os.path.join(REPO, ref)): bad.append(f"CLAUDE.md: missing @{ref}")
    for ref in re.findall(r"`(\.cursor/rules/forge-qa/[\w.-]+\.mdc)`", open(cl).read()):
        if not os.path.exists(os.path.join(REPO, ref)): bad.append(f"CLAUDE.md: missing {ref}")
wf = open(os.path.join(rd, "15-forge-qa-workflow.mdc")).read() if os.path.exists(os.path.join(rd, "15-forge-qa-workflow.mdc")) else ""
for must in ("Never ask", "ExitPlanMode", "tasks/<TEMP_ID>/PLAN.md", "Sweep lessons", "Fix main", "Rework <TEMP_ID>"):
    if must.lower() not in wf.lower(): bad.append(f"workflow rule lacks '{must}'")
for f in rules:   # no rule may tell an agent to stop and ask
    for ln in open(f).read().splitlines():
        if re.search(r"say so and stop|ask the user|wait for (approval|confirmation)|check in before", ln, re.I) and not re.search(r"\bnever\b", ln, re.I):
            bad.append(f"{os.path.basename(f)}: tells the agent to pause: {ln[:80]}")
check("Cursor rules + AGENTS.md + CLAUDE.md after bootstrap: valid frontmatter, < 500 lines, globs set, every @reference/import exists, "
      "exactly core + autonomous workflow always on, no rule tells an agent to pause",
      not bad and len(rules) >= 10 and always_on == ["10-forge-qa-core.mdc", "15-forge-qa-workflow.mdc"] and os.path.exists(os.path.join(REPO, "AGENTS.md")),
      "; ".join(bad) or str(always_on))

# 10b docs + task ownership: every ticket owns a task folder and a technical page; no page, image or task folder has two owners;
#     every console screen has exactly one screenshot owner; templates are seeded
own = {}
dup = []
for i, t in T.items():
    d_ = t.get("docs") or {}
    if not d_.get("technical") or d_.get("tasks") != f"tasks/{i}/": dup.append(f"{i}: no technical page or task folder")
    for p in [d_.get("tasks", "")] + d_.get("technical", []) + d_.get("user", []) + d_.get("screenshots", []):
        if p in own: dup.append(f"{p}: {own[p]} and {i}")
        own[p] = i
        if p.rstrip("/") not in t["technicalDetails"]["services"]: dup.append(f"{i}: {p} not in its lock units")
shots = {p for t in T.values() for p in (t.get("docs") or {}).get("screenshots", [])}
want = {f"docs/user/img/{s['id']}-{s['slug']}.png" for s in scr}
tpl = [b for a, b in TEMPLATE_SEED if not os.path.exists(os.path.join(REPO, b))] + \
      [p for p in ("tasks/_TEMPLATE/PLAN.md", "tasks/_TEMPLATE/RESULT.json", "tasks/lessons/_TEMPLATE.md", "docs/_templates/technical-page.md", "docs/_templates/user-page.md")
       if not os.path.exists(os.path.join(REPO, p))]
check("docs + task ownership: every ticket owns tasks/<ID>/ and a technical page, every page/screenshot has one owner and is in its lock units, "
      "every console screen has a screenshot owner, templates seeded",
      not dup and shots == want and not tpl, "; ".join(dup[:6]) + f" shots {sorted(want ^ shots)[:4]} tpl {tpl}")

# 11 bootstrap is idempotent and never overwrites code-owned files
probe = os.path.join(REPO, "api", "openapi", "forge-qa.yaml")
open(probe, "a").write("\n# code-owned change\n")
r2 = subprocess.run(["bash", os.path.join(PACK, "bootstrap.sh")], cwd=REPO, capture_output=True, text=True)
kept = open(probe).read().endswith("# code-owned change\n")
seeded_ok = all(os.path.exists(os.path.join(REPO, b)) for a, b in SEED)
check("bootstrap.sh seeds every live contract, is re-runnable, and never overwrites a code-owned file",
      r2.returncode == 0 and kept and seeded_ok, r2.stderr.strip()[:200])

ok = all(c[1] for c in checks)
md = [f"# PACK-VALIDATION.md — {MOD}", "", f"Generated by `{MOD}/tools/ticket-gen/make_all.py` on {datetime.date.today().isoformat()}.", "",
      f"**{'ALL CHECKS PASS' if ok else 'FAILURES — see below'}** · {len(T)} tickets · makespan {S['makespanDays']:g} working days on "
      f"{len(S['people'])}×{S['agentsPerPerson']} agents · critical path {' → '.join(S['criticalPath'])}", "",
      "| Check | Result | Detail |", "|---|---|---|"]
md += [f"| {n} | {'PASS' if o else 'FAIL'} | {x.replace('|', '/') if x else ''} |" for n, o, x in checks]
open(os.path.join(ROOT, "plan", "PACK-VALIDATION.md"), "w").write("\n".join(md) + "\n")
shutil.rmtree(SIM, ignore_errors=True)
print("ALL CHECKS PASS" if ok else "VALIDATION FAILED"); sys.exit(0 if ok else 1)
