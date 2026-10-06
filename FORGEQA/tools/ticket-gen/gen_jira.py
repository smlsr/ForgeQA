"""gen_jira.py — Jira import files for FORGE-QA (repo ADDI/HOS-FORGEQA).

Writes FORGEQA/JIRA_IMPORT.json          Jira JSON importer (System → External system import → JSON)
       FORGEQA/tickets/JIRA_IMPORT.csv   Jira CSV importer fallback (adds 9 epics via Parent)
       FORGEQA/tickets/JIRA_IMPORT_README.md

JSON shape (Atlassian "Import data from JSON"): {"users":[], "links":[{"name","sourceId","destinationId"}],
"projects":[{"name","key","description","components":[...],"issues":[{externalId, issueType, summary,
description, priority, status, labels, components}]}]}. Link "Blocks": sourceId BLOCKS destinationId.
Descriptions are Jira wiki markup, < 32,767 chars.
"""
import json, os, sys, re, csv, io, collections

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
sys.path.insert(0, HERE)
from layout import PACK, REPO_URL, BROWSE, NAME, JIRA_PROJECT_NAME, JIRA_KEY, DEFAULT_BRANCH
MOD = PACK
KEY, PNAME = JIRA_KEY, JIRA_PROJECT_NAME
d = json.load(open(os.path.join(ROOT, "tickets", "forge-qa-tickets.json")))
TICKETS = d["tickets"]
S = {t["id"]: t for t in json.load(open(os.path.join(ROOT, "plan", "schedule.json")))["tickets"]}
REPO = REPO_URL
SRC = BROWSE
COMP = {"platform": "Platform", "api": "API", "worker": "Worker", "skills": "Skills", "voice": "Voice",
        "connectors": "Connectors", "console": "Console", "install": "Install", "quality": "Quality"}
EPIC = {"platform": "Platform core + ports", "api": "API surface (cmd/qa-api)", "worker": "Worker: pipeline stages S00–S11 and engines",
        "skills": "Skills registry, runtime and built-in skills", "voice": "Voice: twoway scenarios, audio, replay",
        "connectors": "Connectors, poller, notifications, reports", "console": "Front end: console app, UI/platform/contracts packages, mock API",
        "install": "CLI, all-in-one and installers", "quality": "Forge mount, E2E, security, docs, performance"}

SPECIAL = re.compile(r"([*_{}\[\]|^~+?#!-])")


def esc(s):
    """Escape wiki markup outside code; `code` → {{code}}; **bold** → *bold*."""
    out = []
    for k, part in enumerate(re.split(r"(`[^`]*`)", s or "")):
        if k % 2:
            code = part[1:-1].replace("{", "\\{").replace("}", "\\}")
            out.append("{{" + code + "}}" if code.strip() else "")
        else:
            bolds = re.split(r"(\*\*[^*]+\*\*)", part)
            for j, b in enumerate(bolds):
                if j % 2: out.append("*" + SPECIAL.sub(r"\\\1", b[2:-2]) + "*")
                else:
                    t = SPECIAL.sub(r"\\\1", b)
                    t = t.replace("\\-", "-")                     # hyphens are safe except as '-word-' (rare); keep readable
                    t = re.sub(r"(^|\s)-(\S)", r"\1\\-\2", t)     # but escape a leading '-' that could open strikethrough
                    out.append(t)
    return "".join(out).replace("\n", " ")


def link(path, title=None):
    if path.startswith("http"): return f"[{esc(title or path)}|{path}]"
    return f"[{esc(title or path)}|{SRC}{path}] ({{{{{path}}}}})"


def describe(t):
    i = t["tempId"]; s = S[i]; td = t["technicalDetails"]
    L = []
    L.append(f"{{panel:title={NAME} · repo ADDI/HOS-FORGEQA (branch {DEFAULT_BRANCH}) · spec pack {MOD}/ (read-only)|borderColor=#0B6E6E}}"
             f"Code for this ticket lives at the root of {link(REPO, 'ADDI/HOS-FORGEQA')} (paths below are repo-root-relative). *{MOD}/* is the read-only spec pack: read it, never edit it. Run every command from the repo root. "
             f"The FORGE-QA rules load automatically (Cursor: {{{{.cursor/rules/forge-qa}}}} + {link('AGENTS.md', 'AGENTS.md')}; Claude Code: {link('CLAUDE.md', 'CLAUDE.md')}): start the agent with *Implement {i}* (or this issue's key — with the Atlassian plugin the agent reads this issue, comments when it starts and when the PR is open). The agent works autonomously — it never stops to ask; decisions and blockers are recorded in {{{{tasks/{i}/PLAN.md}}}}. Other harnesses paste {link(MOD + '/spec/CURSOR_PREAMBLE.md', 'CURSOR_PREAMBLE')} first. "
             f"Branch: {{{{feature/{i}-<slug>}}}}. Temp id: *{i}*.{{panel}}")
    L.append(f"h3. Plan\n||Owner (planned)||Agent window||Size||Start (merge window)||Merge (window)||Gate||Critical path||\n"
             f"|{s['owner']}{' (borrowed; home ' + s['home'] + ')' if s['borrowed'] else ''}|agent {s['slot']}|{s['size']} ({s['hours']} h)|{s['startLabel']}|{s['mergeLabel']}|{s['gate']}|{'yes' if s['critical'] else 'no'}|\n"
             f"Start when merged: {', '.join('*' + b + '*' for b in t['blockedByTempIds']) or 'no blockers'}. "
             f"Unlocks: {', '.join(s['unlocks']) or '—'}. Runbook: {link(MOD + '/plan/BUILD_PLAN.md', 'BUILD_PLAN.md')}.")
    L.append("h3. Why\n" + esc(t["why"]))
    L.append("h3. What\n" + esc(t["what"]))
    if t.get("outOfScope"): L.append("h3. Out of scope\n" + "\n".join("* " + esc(x) for x in t["outOfScope"]))
    L.append("h3. Acceptance criteria\n" + "\n".join(f"# *{a['id']}* ({a['kind']}) {esc(a['text'])}" for a in t["acceptanceCriteria"]))
    if t.get("nfrs"):
        L.append("h3. Non-functional\n" + "\n".join("* " + esc(n if isinstance(n, str) else "; ".join(f"{k}: {v}" for k, v in n.items())) for n in t["nfrs"]))
    tech = ["h3. Technical details",
            "*Lock folders (edit only these + append-only shared files):* " + ", ".join("{{" + p + "}}" for p in td["services"]),
            "*API contract:* " + esc(td.get("apiContract", "")), "*Data migration:* " + esc(td.get("dataMigration", "")),
            "*Idempotency:* " + esc(td.get("idempotency", ""))]
    if td.get("configKeys"): tech.append("*Config keys:* " + ", ".join("{{" + k + "}}" for k in td["configKeys"]))
    if td.get("implementerNotes"): tech.append("*Implementer notes:* " + esc(td["implementerNotes"]))
    L.append("\n".join(tech))
    ui = t.get("userInterface")
    if ui:
        u = ["h3. UI design (files in the repo — Jira import cannot attach them)"]
        if ui.get("designLink"): u.append("*Design of record:* " + link(ui["designLink"]))
        u += ["* " + esc(x) for x in ui.get("screens", [])]
        for k in ("routes", "states"):
            if ui.get(k): u.append(f"*{k.capitalize()}:* " + esc(", ".join(ui[k])))
        if ui.get("visualBaseline"): u.append("*Visual baseline:* " + esc(ui["visualBaseline"]))
        L.append("\n".join(u))
    lg, mt = t.get("logging", {}), t.get("metrics", {})
    ob = ["h3. Observability"]
    if lg.get("events"): ob.append("*Log events:* " + esc(", ".join(e["name"] if isinstance(e, dict) else str(e) for e in lg["events"])))
    if lg.get("neverLog"): ob.append("*Never log:* " + esc(", ".join(lg["neverLog"])))
    if mt.get("metrics"): ob.append("*Metrics:* " + ", ".join("{{" + m["name"] + "}}" for m in mt["metrics"]))
    if len(ob) > 1: L.append("\n".join(ob))
    env = t.get("environment", {})
    if env: L.append("h3. Environment and test data\n" + esc(f"{env.get('name', '')}: {env.get('testData', '')}"))
    dr = t.get("dependenciesRisks", {})
    L.append("h3. Risks and rollback\n" + esc(f"Risks: {dr.get('risks', '')} Rollback: {dr.get('rollback', '')}"))
    dd = t["docs"]
    L.append("h3. Work state and documentation (owned by this ticket)\n"
             f"* Plan, progress, decisions: {{{{{dd['tasks']}PLAN.md}}}} · result: {{{{{dd['tasks']}RESULT.json}}}}\n"
             f"* Technical page: {{{{{dd['technical'][0]}}}}}" + (f"\n* User page: {{{{{dd['user'][0]}}}}}" if dd["user"] else "") +
             ("\n* Screenshots: " + ", ".join("{{" + x + "}}" for x in dd["screenshots"]) if dd["screenshots"] else "") +
             f"\n* Rules: {link(MOD + '/spec/DOCS.md', 'DOCS.md')}")
    L.append("h3. References (repo paths)\n" + "\n".join("* " + link(l["url"], l["title"]) for l in t.get("links", [])))
    L.append(f"h3. Definition of done\n* {{{{make check}}}} green; every acceptance criterion above has a passing test named in {{{{tasks/{i}/RESULT.json}}}}\n"
             f"* {{{{tasks/{i}/PLAN.md}}}} complete: steps ticked, decisions, verification evidence, review\n"
             "* Technical page (and user page + screenshots when listed) written in the same PR; OpenAPI / schema / bus / config contracts updated when touched\n"
             "* Only lock units + new lesson files + append-only shared files changed\n* PR opened ready for review; it merges at the next merge window")
    L.append(esc(t.get("notes", "")))
    return "\n\n".join(L)


def labels(t):
    s = S[t["tempId"]]
    ls = [x.replace(" ", "-") for x in t.get("labels", [])] + [f"temp:{t['tempId']}", f"owner:{s['owner'].lower().replace(' ', '-')}",
          f"agent:{s['owner'].lower().replace(' ', '-')}-{s['slot']}", f"size:{s['size']}", f"gate:{s['gate']}", f"lane:{s['group']}", "module:FORGE-QA"]
    if s["critical"]: ls.append("critical-path")
    if s["borrowed"]: ls.append("borrowed")
    return sorted(set(ls))


issues, links = [], []
order = sorted(TICKETS, key=lambda t: (S[t["tempId"]]["start"], t["tempId"]))
for t in order:
    i = t["tempId"]; desc = describe(t)
    assert len(desc) < 32767, (i, len(desc))
    issues.append({"externalId": i, "issueType": t.get("issueType", "Story"), "status": "To Do", "priority": t["priority"],
                   "summary": f"[{i}] {t['summary']}", "description": desc, "labels": labels(t), "components": [COMP[S[i]["group"]]]})
    for b in t["blockedByTempIds"]:
        links.append({"name": "Blocks", "sourceId": b, "destinationId": i})
ids = {x["externalId"] for x in issues}
assert all(l["sourceId"] in ids and l["destinationId"] in ids for l in links)
doc = {"users": [], "links": links, "projects": [{
    "name": PNAME, "key": KEY, "type": "software",
    "description": f"FORGE-QA (repo ADDI/HOS-FORGEQA; spec pack {MOD}/). Generated from {MOD}/tickets/forge-qa-tickets.json; plan in {MOD}/plan/BUILD_PLAN.md.",
    "components": [COMP[g] for g in COMP], "issues": issues}]}
json.dump(doc, open(os.path.join(ROOT, "JIRA_IMPORT.json"), "w"), indent=1, ensure_ascii=False)

# ---------------- CSV fallback (epics via Parent, links via repeated 'Blocks' columns) ----------------
maxb = max(len(S[t["tempId"]]["unlocks"]) for t in TICKETS)
maxl = max(len(labels(t)) for t in TICKETS)
hdr = ["Issue ID", "Parent", "Issue Type", "Summary", "Priority", "Status", "Component"] + ["Labels"] * maxl + ["Blocks"] * maxb + ["Description"]
buf = io.StringIO(); w = csv.writer(buf, quoting=csv.QUOTE_ALL)
w.writerow(hdr)
epic_id = {g: f"EPIC-{g.upper()}" for g in COMP}
for g in COMP:
    w.writerow([epic_id[g], "", "Epic", f"[{MOD}] {EPIC[g]}", "High", "To Do", COMP[g]] + ["module:FORGE-QA"] + [""] * (maxl - 1) + [""] * maxb +
               [f"Epic for the {COMP[g]} lane of FORGE-QA ({MOD}). Children carry label lane:{g}."])
for x in issues:
    i = x["externalId"]; lb = x["labels"] + [""] * (maxl - len(x["labels"])); bl = S[i]["unlocks"] + [""] * (maxb - len(S[i]["unlocks"]))
    w.writerow([i, epic_id[S[i]["group"]], x["issueType"], x["summary"], x["priority"], x["status"], x["components"][0]] + lb + bl + [x["description"]])
open(os.path.join(ROOT, "tickets", "JIRA_IMPORT.csv"), "w", newline="").write(buf.getvalue())

# ---------------- README ----------------
R = f"""# Importing FORGE-QA into Jira

Two equivalent files carry all {len(issues)} tickets. Both put **every repo path** in the description (Jira imports cannot attach files):
lock folders, spec links, and for console tickets the screen files under `{MOD}/ui/screens/`. Links point at
`{SRC}…` (repo-root paths) so they open in Bitbucket once the pack is committed and `{MOD}/bootstrap.sh` has run.

## Option A — JSON (recommended): `{MOD}/JIRA_IMPORT.json`

1. Jira admin → **System → External system import → JSON** (Jira Cloud: Settings → System → Import and export → External system import → JSON).
2. Upload `JIRA_IMPORT.json`. Map project **{KEY}** ({PNAME}) to a new or existing Software project with that key.
3. Accept default mappings. Result:
   - {len(issues)} Stories, status *To Do*, priorities Highest/High/Medium/Low.
   - Summary prefixed with the temp id, e.g. `[P-001] Monorepo skeleton…` (search `summary ~ "P-001"` or label `temp:P-001`).
   - {len(links)} **Blocks** links (P-001 *blocks* P-003, …) rebuilt from `blockedByTempIds`. The link type "Blocks" must exist (it is a Jira default).
   - Components = lanes: {', '.join(COMP.values())}.
   - Labels: `temp:<id>`, `owner:shawn|dev-1|dev-2`, `agent:<owner>-<n>`, `size:S|M|L|XL`, `gate:G0…G8`, `lane:<area>`, `critical-path`, `borrowed`, `wave:<level>`.
4. Board filter suggestion: `project = {KEY} ORDER BY labels, Rank` with swimlanes by **Assignee** after you assign by the `owner:` label, or quick filters on `gate:` labels.

The JSON importer has no reliable field for epics, so lanes are Components. If you want epics, use Option B or bulk-create 9 epics and bulk-edit *Parent* by component.

## Option B — CSV: `{MOD}/tickets/JIRA_IMPORT.csv`

1. Jira → **System → External system import → CSV** (or the project's Import issues).
2. Map columns: `Issue ID` → Issue ID · `Parent` → Parent (links each story to its lane epic `EPIC-<LANE>`) · `Issue Type` · `Summary` · `Priority` · `Status` · `Component` → Component/s · every `Labels` column → Labels · every `Blocks` column → **Link "Blocks"** (this row blocks the listed ids) · `Description` → Description (wiki markup).
3. The 9 epic rows come first so parents exist before children.

## After import

- Assign by label: `labels = owner:shawn` → Shawn, `owner:dev-1`, `owner:dev-2`.
- The source of truth stays `{MOD}/tickets/forge-qa-tickets.json`; regenerate with `python3 {MOD}/tools/ticket-gen/make_all.py`.
- Run order: `{MOD}/plan/BUILD_PLAN.md` (steps), `{MOD}/plan/CURSOR_SWIMLANE.pdf` (picture), `{MOD}/plan/BUILD_MAP.html` (tracker).
"""
open(os.path.join(ROOT, "tickets", "JIRA_IMPORT_README.md"), "w").write(R)
print(f"jira: {len(issues)} issues · {len(links)} Blocks links · max description {max(len(x['description']) for x in issues)} chars")
