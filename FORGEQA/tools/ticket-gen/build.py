"""FORGE-QA vFINAL-3 ticket build.

Run from the repo root:  python3 FORGEQA/tools/ticket-gen/make_all.py   (build → plan → swimlane → map → Jira → rules → checks)

Layout (tools/ticket-gen/layout.py): repo ADDI/HOS-FORGEQA; FORGEQA/ is the read-only spec pack; code, live contracts
(api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install) and docs live at the repo root.
Every structured path (lock units, links, design references) and every pack/contract path in prose is emitted
repo-root-relative: FORGEQA/... for the pack, plain paths for code.
"""
import json, os, re, sys, datetime, collections

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))          # .../FORGEQA (the pack)
sys.path.insert(0, HERE)
from layout import PACK, REPO_URL, qpath, qtext, source_of
MODULE = PACK
sys.path.insert(0, HERE)
from jsonschema import Draft202012Validator
import t_platform, t_api, t_worker, t_skills, t_voice, t_connectors, t_ui, t_install, t_forge_e2e, t_extra
from deps import DEPS, SERVICES, TEXT
import docs_map

GROUPS = [
    ("platform", "Platform core + ports", [t_platform, t_extra]),
    ("api", "API (cmd/qa-api handlers per area)", [t_api]),
    ("worker", "Worker: runner, stages S00–S11, engines", [t_worker]),
    ("skills", "Skill registry/runtime, built-in skills, images", [t_skills]),
    ("voice", "Voice: scenario, TTS, WAV, twoway, replay, promotion", [t_voice]),
    ("connectors", "Connectors, poller, notifications, repo, reports", [t_connectors]),
    ("console", "Front end (apps/web/console, packages/*, services/mock-api, tooling)", [t_ui]),
    ("install", "CLI, all-in-one, installers, Helm, Terraform, CI includes", [t_install]),
    ("quality", "Forge mount, parity, E2E, security, docs, performance", [t_forge_e2e, t_extra]),
]
PREFIX_GROUP = {"P": "platform", "A": "api", "W": "worker", "K": "skills", "V": "voice", "C": "connectors", "U": "console", "I": "install", "F": "quality", "E": "quality"}

# ---------------- collect ----------------
seen, tickets = set(), []
extra_ids = {t["tempId"] for t in t_extra.TICKETS}
for key, desc, mods in GROUPS:
    for mod in mods:
        for t in mod.TICKETS:
            if t["tempId"] in seen: continue
            if mod is t_forge_e2e and t["tempId"] in extra_ids: continue   # replaced by t_extra
            if PREFIX_GROUP[t["tempId"][0]] != key: continue
            seen.add(t["tempId"]); t["_group"] = key; tickets.append(t)
byid = {t["tempId"]: t for t in tickets}
ids = [t["tempId"] for t in tickets]
missing = set(ids) ^ set(DEPS)
assert not missing, f"deps.py out of sync with tickets: {sorted(missing)}"

# ---------------- apply deps / lock units / text ----------------
for t in tickets:
    i = t["tempId"]
    t["blockedByTempIds"] = list(DEPS[i])
    t["dependenciesRisks"]["dependsOn"] = list(DEPS[i])
    if i in SERVICES: t["technicalDetails"]["services"] = list(SERVICES[i])
    for a, b in TEXT.get(i, []):
        hit = False
        for fld in ("what",):
            if a in t[fld]: t[fld] = t[fld].replace(a, b); hit = True
        if a in t["technicalDetails"]["implementerNotes"]:
            t["technicalDetails"]["implementerNotes"] = t["technicalDetails"]["implementerNotes"].replace(a, b); hit = True
        assert hit, f"TEXT replacement not found in {i}: {a[:60]}"

SCREEN_NAME = {"02c": "Manual review (one item)", "03": "Ticket workbench", "04": "Run detail", "05": "Plan review",
               "07": "Voice Scenario Studio", "08": "Repository browser", "09": "Reports and ledger", "09b": "Monthly quality report",
               "09c": "Weekly changelog", "10": "Setup wizard"}
# ---------------- UI tickets → screen files ----------------
screens = json.load(open(os.path.join(ROOT, "ui", "screens", "screens.json")))
by_ticket = collections.defaultdict(list)
for s in screens:
    for tk in s["tickets"]: by_ticket[tk].append(s)
for t in tickets:
    ss = by_ticket.get(t["tempId"])
    if not ss: continue
    files = [f"ui/screens/{s['id']}-{s['slug']}" for s in ss]
    for s in ss:   # readable screen name (the page heading in the mock may be example data such as a fixture ticket key)
        s["title"] = SCREEN_NAME.get(s["id"], s["title"])
    t["userInterface"]["designLink"] = files[0] + ".png"
    t["userInterface"]["screens"] = [f"{s['title']} ({s['route']}) — {f}.html / .png" for s, f in zip(ss, files)]
    t["userInterface"]["visualBaseline"] = "Match the layout, content hierarchy and states of " + ", ".join(f + ".png" for f in files) + " (brand tokens from spec/CURSOR_PREAMBLE.md §12)."
    t["what"] += " DESIGN REFERENCES (in the repo, open them before coding): " + "; ".join(f"{f}.html (+ .png) = screen {s['id']} {s['title']} at {s['route']}" for s, f in zip(ss, files)) + ". The screen files show layout, copy, states and fixture data; spec/SCREENS.md is the behaviour contract."
    for s, f in zip(ss, files):
        t["links"].append({"title": f"Screen {s['id']} · {s['title']} (PNG)", "url": f + ".png"})
        t["links"].append({"title": f"Screen {s['id']} · {s['title']} (HTML)", "url": f + ".html"})
    t["links"].append({"title": "All screens gallery", "url": "ui/screens/index.html"})

# ---------------- link remaps ----------------
REMAP = {"spec/CURSOR_PLAN.md": "plan/CURSOR_PLAN.md", "spec/AGENT_AUDIT.md": "plan/AGENT_AUDIT.md", "spec/ESTIMATE.md": "plan/ESTIMATE.md",
         "ui/screens-and-outputs.html": "ui/board/screens-and-outputs.html", "ui/console-mock.html": "ui/board/console-mock.html"}
for t in tickets:
    for l in t["links"]:
        l["url"] = REMAP.get(l["url"], l["url"])
    t["links"].append({"title": "BUILD_PLAN (step-by-step agent runbook)", "url": "plan/BUILD_PLAN.md"})
    # de-dup links
    seenu, out = set(), []
    for l in t["links"]:
        if l["url"] not in seenu: seenu.add(l["url"]); out.append(l)
    t["links"] = out

# ---------------- path qualification (layout.py) ----------------
def q(s, tid=None):
    return qtext(s)

for t in tickets:
    i = t["tempId"]
    t["technicalDetails"]["services"] = [qpath(p) for p in t["technicalDetails"]["services"]]
    for l in t["links"]:
        if not l["url"].startswith("http"): l["url"] = qpath(l["url"])
    if t.get("userInterface"):
        ui = t["userInterface"]
        if ui.get("designLink") and not ui["designLink"].startswith("http"): ui["designLink"] = qpath(ui["designLink"])
        ui["screens"] = [q(x) for x in ui["screens"]]; ui["visualBaseline"] = q(ui["visualBaseline"])
    t["what"] = q(t["what"], i)
    td = t["technicalDetails"]
    td["implementerNotes"] = q(td["implementerNotes"], i); td["dataMigration"] = q(td["dataMigration"], i); td["apiContract"] = q(td["apiContract"], i)
    for a in t["acceptanceCriteria"]: a["text"] = q(a["text"], i)
    t["environment"]["testData"] = q(t["environment"]["testData"], i)
    t["notes"] = (f"Repo {REPO_URL} (FORGE-QA's own repository). Work from the repo root. {PACK}/ is the read-only spec pack "
                  f"(design of record: specs, screens, plan, tickets) — never edit it in an implementation PR. Code and the live contracts "
                  f"(api/openapi, db/migrations, schemas, fixtures/data, docs/technical/contracts, examples, install), docs/technical, docs/user and tasks/ live at the repo root. "
                  f"Paths such as cmd/*, tests/**, src/ inside fixtures describe the target repo under test. " + (t.get("notes") or "")).strip()
    t["labels"] = [l for l in t["labels"] if not l.startswith("wave:")]
    t["forgeRepo"] = REPO_URL

# ---------------- docs pages, screenshots and task folder (docs_map.py) ----------------
DOCS = docs_map.build(tickets, screens)
for t in tickets:
    d = DOCS[t["tempId"]]
    t["docs"] = d
    t["technicalDetails"]["services"] += [p for p in docs_map.locks(d) if p not in t["technicalDetails"]["services"]]
    t["notes"] = (t["notes"] + " " + docs_map.sentence(d)).strip()
    t["links"].append({"title": "DOCS (living documentation: technical + user)", "url": qpath("spec/DOCS.md")})

# ---------------- validation ----------------
errors = []
for t in tickets:
    for b in t["blockedByTempIds"]:
        if b not in byid: errors.append(f"{t['tempId']} blockedBy unknown {b}")
    for l in t["links"]:
        if l["url"].startswith("http"): continue
        p = source_of(l["url"])
        if p is None or not os.path.exists(p): errors.append(f"{t['tempId']} link missing (not in the pack and not seeded by bootstrap): {l['url']}")
if errors: print("\n".join(errors)); sys.exit(1)
level = {}
def lvl(i, stack=()):
    if i in level: return level[i]
    if i in stack: raise SystemExit("cycle: " + " -> ".join(stack + (i,)))
    level[i] = 0 if not byid[i]["blockedByTempIds"] else 1 + max(lvl(d, stack + (i,)) for d in byid[i]["blockedByTempIds"])
    return level[i]
for i in ids: lvl(i)
for t in tickets: t["labels"].append(f"wave:{level[t['tempId']]}")

schema = json.load(open(os.path.join(ROOT, "jira", "forge-qa-jira-tickets.schema.json")))
clean = [{k: v for k, v in t.items() if not k.startswith("_")} for t in tickets]
batch = {"projectKey": "FQA", "defaultIssueType": "Story", "defaultLabels": ["forge-qa-expanded", "from-spec"],
         "source": {"prdTitle": "FORGE-QA vFINAL-3 — full system build (0→1), repo ADDI/HOS-FORGEQA", "prdVersion": "vFINAL-3", "generatedAt": datetime.date.today().isoformat()},
         "tickets": clean}
errs = list(Draft202012Validator(schema).iter_errors(batch))
if errs:
    for e in errs[:20]: print("SCHEMA", list(e.path), e.message[:160])
    sys.exit(1)

os.makedirs(os.path.join(ROOT, "tickets"), exist_ok=True)
json.dump(batch, open(os.path.join(ROOT, "tickets", "forge-qa-tickets.json"), "w"), indent=2, ensure_ascii=False)
for f in os.listdir(os.path.join(ROOT, "tickets")):
    if f.startswith("batch-"): os.remove(os.path.join(ROOT, "tickets", f))
for key, desc, _ in GROUPS:
    b = dict(batch); b["tickets"] = [c for c, t in zip(clean, tickets) if t["_group"] == key]
    b["source"] = dict(batch["source"], prdTitle=f"FORGE-QA vFINAL-3 — {desc}")
    json.dump(b, open(os.path.join(ROOT, "tickets", f"batch-{key}.json"), "w"), indent=2, ensure_ascii=False)

# graph for downstream generators
graph = {"module": MODULE, "generatedAt": batch["source"]["generatedAt"],
         "groups": [{"key": k, "desc": d} for k, d, _ in GROUPS],
         "nodes": [{"id": t["tempId"], "summary": t["summary"], "group": t["_group"], "level": level[t["tempId"]], "deps": t["blockedByTempIds"],
                    "locks": t["technicalDetails"]["services"], "priority": t["priority"], "layer": t["layer"], "acs": len(t["acceptanceCriteria"]),
                    "whatWords": len(t["what"].split()), "why": t["why"],
                    "screens": [f"{MODULE}/ui/screens/{s['id']}-{s['slug']}.png" for s in by_ticket.get(t["tempId"], [])]} for t in tickets]}
os.makedirs(os.path.join(ROOT, "plan"), exist_ok=True)
json.dump(graph, open(os.path.join(ROOT, "plan", "graph.json"), "w"), indent=1, ensure_ascii=False)

# ---------------- TICKETS.md ----------------
md = [f"# FORGE-QA vFINAL-3 — all {len(clean)} tickets", f"Repo {REPO_URL} · spec pack **{MODULE}/** · generated {batch['source']['generatedAt']} from `{MODULE}/tickets/forge-qa-tickets.json` · execution order: `{MODULE}/plan/BUILD_PLAN.md`\n",
      "| tempId | summary | layer | wave | blocked by |", "|---|---|---|---|---|"]
for t in clean: md.append(f"| {t['tempId']} | {t['summary']} | {t['layer']} | {level[t['tempId']]} | {', '.join(t['blockedByTempIds']) or '—'} |")
for key, desc, _ in GROUPS:
    md.append(f"\n---\n\n# {key} — {desc}\n")
    for t in clean:
        if byid[t["tempId"]]["_group"] != key: continue
        td = t["technicalDetails"]
        md += [f"\n## {t['tempId']} — {t['summary']}\n",
               f"**Layer** {t['layer']} · **Priority** {t['priority']} · **Wave** {level[t['tempId']]} · **Blocked by** {', '.join(t['blockedByTempIds']) or '—'}  \n**Lock units** `{'`, `'.join(td['services'])}`\n",
               f"**Why.** {t['why']}\n", f"**What.** {t['what']}\n"]
        if t["outOfScope"]: md.append("**Out of scope.** " + "; ".join(t["outOfScope"]) + "\n")
        md.append("**Acceptance criteria**\n")
        md += [f"- **{a['id']}** [{a['kind']}] {a['text']}" for a in t["acceptanceCriteria"]]
        if t["nfrs"]: md += ["\n**NFRs**\n"] + [f"- **{n['id']}** {n['text']}" for n in t["nfrs"]]
        md.append(f"\n**Technical.** API: {td['apiContract']} · Migration: {td['dataMigration']} · Idempotency: {td['idempotency']} · Config keys: {', '.join(td['configKeys']) or '—'} · Vendors: {', '.join(td['vendors']) or '—'}")
        if td["implementerNotes"]: md.append(f"\n**Implementer notes.** {td['implementerNotes']}")
        if t["userInterface"]:
            ui = t["userInterface"]
            md.append(f"\n**UI.** Design: `{ui.get('designLink')}` · Screens: {'; '.join(ui['screens'])} · Routes: {', '.join(ui['routes'])} · States: {', '.join(ui['states'])}")
        md.append(f"\n**Environment.** {t['environment']['name']} — {t['environment']['testData']}")
        dd = t["docs"]
        md.append(f"\n**Docs.** tasks `{dd['tasks']}` · technical `{'`, `'.join(dd['technical'])}`" + (f" · user `{'`, `'.join(dd['user'])}`" if dd['user'] else "") + (f" · screenshots `{'`, `'.join(dd['screenshots'])}`" if dd['screenshots'] else ""))
        md.append(f"\n**Notes.** {t['notes']}")
        md.append("\n**Links.** " + ", ".join(f"[{l['title']}]({l['url']})" for l in t["links"]))
open(os.path.join(ROOT, "tickets", "TICKETS.md"), "w").write("\n".join(md))
print(f"OK {len(clean)} tickets · levels {max(level.values())+1} · written to {ROOT}/tickets and plan/graph.json")
