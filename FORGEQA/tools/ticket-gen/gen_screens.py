"""Generate one design file per console screen: FORGEQA/ui/screens/<id>-<slug>.html (+ .png via render).
Brand per spec/00-PHASE-A-FREEZE.md; shell/nav per spec/SCREENS.md; data from spec/fixtures."""
import os, json, html as H

OUT = os.environ.get("SCREENS_OUT", os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", "ui", "screens")))
os.makedirs(OUT, exist_ok=True)

NAV = [("Work", [("Dashboard", "01"), ("Work queue", "02"), ("Manual QA", "02b"), ("Tickets", "03"), ("Runs", "04"), ("Approvals", "22")]),
       ("Proof", [("Steps", "23"), ("Inventory", "06"), ("Library", "17"), ("Strategies", "16"), ("Skills", "18"), ("Datasets", "24"), ("Voice", "07")]),
       ("System", [("Repo", "08"), ("Memory", "19"), ("Scout", "20"), ("Areas & regression", "21"), ("Reports", "09"), ("Config", "11"), ("Setup", "10"), ("Audit", "25")])]
ACTIVE_ALIAS = {"02c": "02b", "03a": "03", "05": "04", "12": "04", "13": "04", "14": "04", "09b": "09", "09c": "09", "26": "22", "27": None, "00": "01"}

CSS = """
:root{--ink:#182A2E;--paper:#F7FAFA;--card:#FFFFFF;--teal:#0B6E6E;--ground:#0E1719;--mint:#43B3AD;--line:#D5DEDE;--muted:#5C6F72;--soft:#EAF1F1;
--pass:#0B6E6E;--fail:#8B2E2E;--risk:#9A6212;--info:#2E6FB5;--await:#6B4FA0}
*{box-sizing:border-box}body{margin:0;background:var(--paper);color:var(--ink);font:14px/1.45 "IBM Plex Sans",system-ui,-apple-system,Segoe UI,Arial,sans-serif}
.mono{font-family:"IBM Plex Mono",ui-monospace,Menlo,monospace}
.frame{width:1440px;height:900px;display:flex;overflow:hidden;position:relative}
nav.side{width:224px;background:var(--ground);color:#C9D4D4;padding:14px 10px;display:flex;flex-direction:column;gap:2px;flex:none}
.brand{display:flex;align-items:center;gap:10px;padding:6px 10px 14px;color:#fff;font-weight:600;letter-spacing:.06em;font-size:13px}
.brand i{width:22px;height:22px;border-radius:5px;background:var(--teal);display:inline-block;box-shadow:inset 0 0 0 5px var(--mint)}
.grp{font-size:10.5px;letter-spacing:.1em;text-transform:uppercase;color:#7F9396;padding:12px 10px 4px}
nav.side a{display:flex;justify-content:space-between;padding:6px 10px;border-radius:6px;color:#C9D4D4;text-decoration:none;font-size:13px}
nav.side a.on{background:rgba(67,179,173,.16);color:#fff;font-weight:600;box-shadow:inset 3px 0 0 var(--mint)}
nav.side a b{font-weight:600;font-size:11px;background:var(--fail);color:#fff;border-radius:9px;padding:0 6px}
main{flex:1;display:flex;flex-direction:column;min-width:0}
header.top{height:52px;display:flex;align-items:center;gap:16px;padding:0 22px;background:var(--card);border-bottom:1px solid var(--line);flex:none}
.switch{display:flex;align-items:center;gap:8px;border:1px solid var(--line);border-radius:7px;padding:5px 10px;font-size:13px;background:var(--paper)}
.switch small{color:var(--muted)}.crumb{color:var(--muted);font-size:13px}.sp{flex:1}
.pill{display:inline-flex;align-items:center;gap:5px;border-radius:999px;padding:1px 9px;font-size:11.5px;font-weight:600;letter-spacing:.02em;border:1px solid currentColor;white-space:nowrap}
.pass{color:var(--pass)}.fail{color:var(--fail)}.risk{color:var(--risk)}.info{color:var(--info)}.await{color:var(--await)}.muted{color:var(--muted)}
.pill.solid.pass{background:var(--pass);color:#fff;border-color:var(--pass)}.pill.solid.fail{background:var(--fail);color:#fff;border-color:var(--fail)}.pill.solid.risk{background:var(--risk);color:#fff;border-color:var(--risk)}
section.body{flex:1;padding:18px 22px;display:flex;flex-direction:column;gap:14px;overflow:hidden}
h1{font-size:20px;margin:0;font-weight:600}h2{font-size:14px;margin:0 0 8px;font-weight:600}
.row{display:flex;gap:14px;align-items:stretch}.col{display:flex;flex-direction:column;gap:14px;min-width:0}
.card{background:var(--card);border:1px solid var(--line);border-radius:8px;padding:12px 14px;min-width:0}
.titlebar{display:flex;align-items:center;gap:12px}.titlebar .sp{flex:1}
.btn{font:inherit;font-size:13px;border:1px solid var(--line);background:var(--card);color:var(--ink);border-radius:6px;padding:6px 12px}
.btn.pri{background:var(--teal);border-color:var(--teal);color:#fff}.btn.dan{border-color:var(--fail);color:var(--fail)}.btn[disabled]{opacity:.45}
table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:7px 8px;border-bottom:1px solid var(--line);font-size:12.5px;vertical-align:top}
th{font-size:10.5px;text-transform:uppercase;letter-spacing:.07em;color:var(--muted);font-weight:600}
td.num,th.num{text-align:right;font-variant-numeric:tabular-nums}
.kpi{display:grid;grid-template-columns:repeat(6,1fr);gap:10px}.kpi .card b{display:block;font-size:22px;font-weight:600;font-variant-numeric:tabular-nums}.kpi .card span{font-size:11.5px;color:var(--muted)}
.tabs{display:flex;gap:2px;border-bottom:1px solid var(--line)}.tabs span{padding:6px 12px;font-size:13px;color:var(--muted)}.tabs span.on{color:var(--ink);font-weight:600;box-shadow:inset 0 -2px 0 var(--teal)}
.chip{display:inline-block;font-family:"IBM Plex Mono",monospace;font-size:11px;background:var(--soft);border-radius:4px;padding:1px 6px;margin:1px 3px 1px 0}
.bar{height:8px;background:var(--soft);border-radius:4px;overflow:hidden}.bar i{display:block;height:100%;background:var(--teal)}
.note{font-size:12px;color:var(--muted)}.kv{display:grid;grid-template-columns:130px 1fr;gap:4px 10px;font-size:12.5px}.kv dt{color:var(--muted)}.kv dd{margin:0}
.stage{display:grid;grid-template-columns:repeat(13,1fr);gap:4px}.stage div{font-size:10.5px;text-align:center;padding:6px 2px;border-radius:5px;background:var(--soft);border-top:3px solid var(--line)}
.stage .ok{border-top-color:var(--pass)}.stage .run{border-top-color:var(--info);background:#E4EEF8}.stage .aw{border-top-color:var(--await)}.stage .kb{border-top-color:var(--fail)}.stage .sk{opacity:.5}
pre{margin:0;font:12px/1.5 "IBM Plex Mono",monospace;background:var(--soft);border-radius:6px;padding:10px;white-space:pre-wrap;overflow:hidden}
.diff-add{background:#E1F2EC}.diff-del{background:#F6E3E1;text-decoration:line-through;color:var(--muted)}
.tag{position:absolute;right:14px;bottom:10px;font-size:10.5px;color:var(--muted);font-family:"IBM Plex Mono",monospace;background:var(--card);padding:2px 6px;border:1px solid var(--line);border-radius:4px}
input.f,select.f,textarea.f{font:inherit;font-size:13px;border:1px solid var(--line);border-radius:6px;padding:6px 8px;background:var(--card);color:var(--ink);width:100%}
.lint{font-size:12px;border-left:3px solid var(--fail);padding:4px 8px;background:#F8ECEA;margin-top:4px}
.tl{position:relative;height:120px;background:var(--soft);border-radius:6px}.tl div{position:absolute;height:26px;border-radius:4px;font-size:11px;color:#fff;padding:4px 6px;overflow:hidden;white-space:nowrap}
"""


def pill(s, solid=False):
    cls = {"pass": "pass", "PASS": "pass", "fail": "fail", "FAIL": "fail", "risk": "risk", "RISK": "risk", "kicked_back": "fail", "running": "info",
           "awaiting": "await", "pending": "await", "in_review": "info", "accepted": "pass", "rejected": "fail", "approved": "pass", "candidate": "info",
           "retired": "muted", "proposed": "await", "active": "pass", "stale": "risk", "open": "await", "answered": "pass", "untested": "muted", "ok": "pass",
           "enabled": "pass", "disabled": "muted", "experimental": "info", "done": "pass", "waiting-author": "fail", "queued": "muted", "test_fix": "risk"}.get(s, "muted")
    return f'<span class="pill {"solid " if solid else ""}{cls}">{H.escape(s)}</span>'


def table(heads, rows, num=()):
    th = "".join(f'<th class="{"num" if i in num else ""}">{h}</th>' for i, h in enumerate(heads))
    tr = "".join("<tr>" + "".join(f'<td class="{"num" if i in num else ""}">{c}</td>' for i, c in enumerate(r)) + "</tr>" for r in rows)
    return f"<table><thead><tr>{th}</tr></thead><tbody>{tr}</tbody></table>"


def card(title, body, extra=""):
    return f'<div class="card" {extra}>{"<h2>"+title+"</h2>" if title else ""}{body}</div>'


def shell(sid, slug, crumb, title, actions, body, route):
    active = ACTIVE_ALIAS.get(sid, sid)
    navh = ""
    for g, items in NAV:
        navh += f'<div class="grp">{g}</div>'
        for name, tid in items:
            badge = '<b>3</b>' if name == "Approvals" else ('<b>2</b>' if name == "Manual QA" else "")
            navh += f'<a class="{"on" if tid == active else ""}" href="{tid}-{SLUGS.get(tid, "")}.html">{name}{badge}</a>'
    acts = "".join(actions)
    return f"""<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=1440">
<title>FORGE-QA · {H.escape(title)}</title>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=IBM+Plex+Mono:wght@400;500&family=IBM+Plex+Sans:wght@400;500;600&display=swap">
<style>{CSS}</style></head><body><div class="frame">
<nav class="side"><div class="brand"><i></i>FORGE-QA</div>{navh}</nav>
<main><header class="top"><div class="switch">Project <b>HOS</b> <small>HumanifyOS · tenant t1</small> ▾</div><span class="crumb">{H.escape(crumb)}</span><span class="sp"></span>
<input class="f" style="width:260px" placeholder="Search tickets, runs, tests, symbols…"><span class="pill await">Approvals 3</span><span class="crumb">u-qa · qa</span></header>
<section class="body"><div class="titlebar"><h1>{title}</h1><span class="sp"></span>{acts}</div>{body}</section></main>
<div class="tag">{sid} · {route} · FORGEQA/ui/screens/{sid}-{slug}.html</div></div></body></html>"""


SCREENS = []
SLUGS = {}


def S(sid, slug, route, crumb, title, actions, body, tickets, job):
    SLUGS[sid] = slug
    SCREENS.append(dict(id=sid, slug=slug, route=route, crumb=crumb, title=title, actions=actions, body=body, tickets=tickets, job=job))


RUNS = [("HOS-77", "run_01J9K…Q2", 2, "C", "S09 execute", "running", "Oct 1 09:12"),
        ("HOS-42", "run_01J9K…7M", 1, "B", "S06 plan", "awaiting", "Oct 1 09:05"),
        ("HOS-91", "run_01J9J…XA", 1, "A", "S01 gate", "waiting-author", "Oct 1 08:47"),
        ("HOS-88", "run_01J9J…4C", 3, "C", "S11 dispose", "done", "Oct 1 08:30"),
        ("HOS-2", "run-fail-1", 1, "C", "S11 dispose", "kicked_back", "Sep 30 17:02")]

# 00 shell / login
S("00", "shell-and-states", "/qa/login + shell", "FORGE-QA / Sign in", "Shell, project switcher and page states", [],
  '<div class="row"><div class="col" style="flex:1">' + card("Sign in", '<p class="note">Paste a Bearer token or API key. Dev mode lists fixture tokens.</p><input class="f" value="fqa_01J9…(api key)"><p></p><select class="f"><option>tok-t1-qa · t1 · qa · p-hos</option></select><p></p><button class="btn pri">Sign in</button>') +
  card("Project switcher (header, every page)", table(["Project", "Key", "Tenant", "Role"], [["HumanifyOS", "HOS", "t1", "qa"], ["Loom", "LOOM", "t1", "—"]]) + '<p class="note">Every request sends <span class="mono">X-Forge-Project</span>; selection persists across reloads.</p>') + '</div><div class="col" style="flex:1.4">' +
  card("Required page states", table(["State", "What the user sees"], [["Loading", "skeleton rows, no layout jump"], ["Empty", "one sentence + the primary action"], ["Error", "message from API <span class='mono'>{code,message}</span> + Retry"], ["401", "Sign-in empty state (never a crash)"], ["403", "Forbidden: your role cannot do this"], ["404 cross-project", "Not found in this project"], ["SSE reconnecting", "banner: reconnecting… / stale after 45 s"]])) +
  card("Nav rules", '<p class="note">Voice appears only when <span class="mono">twoway-voice-e2e</span> is enabled. Manual QA and Work queue are separate inboxes. Badges: Approvals pending, Manual QA pending.</p>') + '</div></div>',
  ["U-001", "U-015"], "Shell, sign-in, project switcher and the states every page implements")

S("01", "dashboard", "/qa", "FORGE-QA / Dashboard", "Dashboard", ['<button class="btn">Start run</button>', '<button class="btn pri">New ticket</button>'],
  '<div class="kpi">' + "".join(card("", f"<b>{v}</b><span>{k}</span>") for k, v in [("in flight", "4"), ("work queue", "9"), ("manual pending", "2 · 1 at risk"), ("cost today", "$18.42"), ("month / budget", "$412 / $1,500"), ("integrity fails 7d", "1")]) + '</div>'
  + '<div class="row"><div class="col" style="flex:1.4">' + card("Last verdicts", table(["Ticket", "Pass", "Overall", "When", ""], [["HOS-88", "3", pill("pass", True), "08:30", "run →"], ["HOS-2", "1", pill("fail", True), "Sep 30", "run →"], ["HOS-4", "2", pill("risk", True), "Sep 30", "run →"], ["HOS-1", "1", pill("pass", True), "Sep 29", "run →"]]))
  + card("Pass / fail / risk · 30 days", '<div style="display:flex;gap:4px;align-items:flex-end;height:90px">' + "".join(f'<div style="flex:1;display:flex;flex-direction:column;justify-content:flex-end;gap:1px"><i style="height:{p}px;background:var(--pass)"></i><i style="height:{r}px;background:var(--risk)"></i><i style="height:{f}px;background:var(--fail)"></i></div>' for p, r, f in [(40, 6, 4), (52, 4, 8), (35, 10, 3), (60, 5, 5), (48, 8, 2), (55, 3, 6), (62, 7, 4), (58, 4, 3), (66, 5, 2), (70, 3, 4)]) + '</div><p class="note">pass rate 30d 81 % · kicked back 7d 5</p>')
  + '</div><div class="col" style="flex:1">' + card("Needs you", table(["Item", "Kind", ""], [["HOS-42 plan", pill("pending"), "approve →"], ["AC-3 accept risk", pill("pending"), "decide →"], ["2 clarifications", pill("open"), "answer →"], ["HOS-4 manual review", pill("in_review"), "SLA 3h"]])) + card("Integrity (7 days)", '<p class="note"><span class="chip">test_removed</span> HOS-2 pass 1 — TestOrders_AC2 deleted; run kicked back.</p>') + '</div></div>',
  ["U-002"], "Project health: in-flight runs, queue depths, last verdicts, cost vs budget, integrity, items needing a human")

S("02", "work-queue", "/qa/queue", "FORGE-QA / Work queue", "Work queue (agent)", ['<select class="f" style="width:160px"><option>All states</option></select>', '<button class="btn">Export CSV</button>'],
  card("", table(["Ticket", "Run", "Pass", "Phase", "Stage", "State", "Reason / link", "Updated", ""],
                  [[r[0], f'<span class="mono">{r[1]}</span>', r[2], r[3], f'<span class="chip">{r[4]}</span>', pill(r[5]),
                    {"awaiting": "plan approval → Approvals", "waiting-author": "gate: AC-2 not Given/When/Then", "kicked_back": "FAIL → engineering (never manual queue)"}.get(r[5], ""), r[6],
                    '<button class="btn">Cancel</button>' if r[5] == "running" else ('<button class="btn">Resume</button>' if r[5] == "awaiting" else "")] for r in RUNS]))
  + '<p class="note">Stage chips update live over SSE. This is the agent\'s queue; human review lives in Manual QA.</p>',
  ["U-002"], "Agent work queue: running, awaiting, waiting-author, kicked-back with live stage chips")

S("02b", "manual-qa-inbox", "/qa/queue/manual", "FORGE-QA / Manual QA", "Manual QA inbox", ['<button class="btn pri">Start manual-only session</button>'],
  card("", table(["Ticket", "Pass", "Agent overall", "Origin", "State", "SLA", "Assignee", ""],
                 [["HOS-88", "3", pill("pass", True), "agent", pill("pending"), "21h", "—", '<button class="btn">Claim</button> <button class="btn pri">Review</button>'],
                  ["HOS-4", "2", pill("risk", True), "agent", pill("in_review"), '<span class="fail">overdue 1h</span>', "u-appr", '<button class="btn pri">Review</button>'],
                  ["HOS-60", "1", "—", "manual_only", pill("in_review"), "12h", "u-qa", '<button class="btn pri">Review</button>']]))
  + card("Rule", '<p class="note">Only <b>pass</b> and <b>risk</b> runs reach this inbox. FAIL runs go back to engineering (run-fail-1 is not listed — Q6).</p>'),
  ["U-003"], "Human inbox for pass/risk runs with SLA; start manual-only sessions")

S("02c", "manual-review", "/qa/queue/manual/:id", "FORGE-QA / Manual QA / HOS-4 pass 2", "Review HOS-4 · pass 2", ['<a class="btn">Run detail</a>', '<a class="btn">Evidence bundle</a>'],
  '<div class="row"><div class="col" style="flex:1.5">' + card("Acceptance criteria", table(["AC", "Text", "Agent", "Human", "Comment"],
      [["AC-1", "Given tenant with retention 365, when Settings opens, then row shows 365 days", pill("pass"), '<select class="f"><option>pass</option></select>', ""],
       ["AC-2", "Given no override, then row shows 30 days and source Default", pill("pass"), '<select class="f"><option>pass</option></select>', ""],
       ["AC-3", "Given API 500, then row shows Unavailable and Retry", pill("risk"), '<select class="f"><option>untested</option></select>', '<input class="f" placeholder="comment">']])) + '</div><div class="col" style="flex:1">'
  + card("Evidence", '<div style="display:grid;grid-template-columns:repeat(3,1fr);gap:6px">' + "".join(f'<div style="height:64px;border-radius:5px;background:var(--soft);display:flex;align-items:center;justify-content:center;font-size:11px" class="mono">{n}</div>' for n in ["ac1.png", "ac2.png", "run.webm ▶"]) + '</div><p></p><div style="border:1px dashed var(--line);border-radius:6px;padding:14px;text-align:center" class="note">Drop files (png jpeg webp mp4 webm txt log json zip · ≤ 50 MiB · ≤ 20 per review)<br>kind: screenshot ▾ · AC: AC-3 ▾ · caption</div>')
  + card("Submit", '<textarea class="f" rows="2" placeholder="comment (required for accept risk / request test fix)"></textarea><p></p><button class="btn pri" disabled title="AC-3 is untested">Pass</button> <button class="btn dan">Fail</button> <button class="btn">Accept risk</button> <button class="btn">Request test fix</button><p class="note">Pass is disabled while AC-3 is untested.</p>') + '</div></div>',
  ["U-003"], "Mark each AC, attach evidence, submit pass/fail/accept_risk/request_test_fix")

S("03a", "ticket-new", "/qa/tickets/new", "FORGE-QA / Tickets / New", "New ticket", ['<button class="btn pri">Create</button>'],
  '<div class="tabs"><span class="on">Paste markdown</span><span>Paste JSON (expanded schema)</span><span>Upload file</span><span>Load from Jira</span></div>'
  + '<div class="row"><div class="col" style="flex:1.3">' + card("", '<pre>## Summary\nExpire conversation logs after 30 days per tenant\n## Why\nLogger keeps conversation logs forever. Loki storage is about $4.1k/month and two client DPAs require deletion after 30 days…\n## What\nIn cmd/logger add default retention 30 days and a per-tenant override 1-3650. Nightly trim at 02:00 UTC. Behind LOGGER_RETENTION_ENABLED…\n## Acceptance Criteria\nAC-1 [happy]: Given a tenant with no override and entries aged 31 and 29 days, when the trim runs, then the 31-day entry is removed…\nAC-2 [happy]: Given tenant t-legal with retention_days=365…\nAC-3 [negative]: Given retention_days=0 or 4000, when config is read, then the default 30 is kept…\nAC-4 [flag_off]: Given LOGGER_RETENTION_ENABLED=false…</pre>') + '</div><div class="col" style="flex:1">'
  + card("Parsed preview", '<dl class="kv"><dt>Why</dt><dd>58 words ✓</dd><dt>What</dt><dd>present ✓</dd><dt>ACs</dt><dd>4 (Given/When/Then) ✓</dd><dt>Layer</dt><dd>backend</dd><dt>Systems</dt><dd>humanifyos-voice / logger</dd><dt>Optional</dt><dd>Feature Flag, Release Notes, Logging, Metrics</dd></dl>')
  + card("Link", '<label class="note">Jira key (optional)</label><input class="f" placeholder="HOS-77"><p class="note">Local tickets get LOCAL-n; link or create in Jira later.</p>') + '</div></div>',
  ["U-004"], "Bring a ticket in: paste markdown/JSON, upload, or load from Jira")

S("03", "ticket-workbench", "/qa/tickets/:ref", "FORGE-QA / Tickets / HOS-77", "HOS-77 · Expire conversation logs after 30 days", ['<span class="pill solid pass">gate pass</span>', '<button class="btn">Run A</button>', '<button class="btn">Run B</button>', '<button class="btn" disabled title="accept test steps first">Run C</button>'],
  '<div class="tabs"><span>Ticket</span><span>Gate</span><span>Code brief</span><span class="on">Steps · rev 2 in review</span><span>Clarifications (0)</span><span>Jira</span><span>Runs</span></div>'
  + '<div class="row"><div class="col" style="flex:1.6">' + card("AC-2 · Given tenant t-legal with retention_days=365 …", table(["#", "Action", "Expected", "Kind", "Proved by"],
      [["1", "Seed hos.logs.raw with entries aged 31 d for t-legal", "stream has 1 entry for t-legal", "automated", '<span class="chip">redis-inject</span>'],
       ['<span class="diff-add">2</span>', '<span class="diff-add">Run the nightly trim with LOGGER_RETENTION_ENABLED=true</span>', '<span class="diff-add">no entries removed for t-legal</span>', "automated", '<span class="chip">gotest-unit</span>'],
       ["3", "Read audit log logs.retention.trimmed", "removed=0, policy_source=tenant, req_id present", "automated", '<span class="chip">observability-logs-metrics</span>']]))
  + card("Comments", '<p class="note"><b>u-appr</b> on step 2: "state the flag value explicitly" — <span class="pass">resolved by rev 2</span></p>') + '</div><div class="col" style="flex:1">'
  + card("Ask AI to rework", '<textarea class="f" rows="4">Split AC-2 into a positive and a negative step and add the ES locale for tenant names.</textarea><p class="note">Scope</p><span class="chip">AC-2</span><span class="chip">+ step</span><p></p><button class="btn pri">Rework</button>')
  + card("Revisions", table(["Rev", "Source", "Status", ""], [["2", "ai_rework", pill("in_review"), "diff vs 1"], ["1", "ai", "superseded", ""]]) + '<p></p><button class="btn pri">Accept rev 2</button> <button class="btn">Reject…</button>') + '</div></div>',
  ["U-004"], "Gate, code brief, English steps editor with AI rework, revisions, clarifications, Jira, phase controls")

S("04", "run-detail", "/qa/runs/:id", "FORGE-QA / Runs / HOS-77 pass 2", "HOS-77 · pass 2 · retest", ['<span class="pill solid risk">RISK</span>', '<span class="crumb">31 min · $3.12 / $25</span>', '<button class="btn">Retest</button>', '<button class="btn">Export zip</button>'],
  '<div class="stage">' + "".join(f'<div class="{c}">{s}</div>' for s, c in [("S00", "ok"), ("S01", "ok"), ("S02", "ok"), ("S03", "sk"), ("S03b", "sk"), ("S04", "sk"), ("S05", "sk"), ("S06", "sk"), ("S07", "sk"), ("S08", "sk"), ("S09", "ok"), ("S10", "ok"), ("S11", "ok")]) + '</div>'
  + '<div class="row"><div class="col" style="flex:1.5">' + card("AC matrix", table(["AC", "Status", "Skills", "Tests", "Evidence", "Note"],
      [["AC-1", pill("pass", True), '<span class="chip">redis-inject</span>', "TestRetention_AC1_trims31d", "junit · log", ""],
       ["AC-2", pill("pass", True), '<span class="chip">gotest-unit</span>', "TestRetention_AC2_override", "junit", ""],
       ["AC-3", pill("risk", True), '<span class="chip">gotest-unit</span>', "TestRetention_AC3_invalid", "junit (attempt 2)", "flaky: passed on retry"],
       ["AC-4", pill("pass", True), '<span class="chip">observability-logs-metrics</span>', "obs: dry_run_or_disabled", "observations.json", ""]]))
  + card("Gates", table(["Gate", "Value", "Threshold", ""], [["coverageChangedPct", "86", "80", pill("pass")], ["mutationScore", "65", "60", pill("pass")], ["assertionDensity", "1/9", "1/12", pill("pass")]])) + '</div><div class="col" style="flex:1">'
  + card("Pass diff vs pass 1", '<p class="note">newly passing: TestRetention_AC1_trims31d · newly failing: — · coverage +4 % · cost −$1.10</p>')
  + card("Integrity", table(["Check", ""], [["allowlist", pill("pass")], ["test_removed", pill("pass")], ["assertion_density", pill("pass")], ["post_hoc_diff", pill("pass")]]))
  + card("Outputs", '<a class="btn">Jira comment</a> <a class="btn">PR check</a> <a class="btn">Bundle</a>') + '</div></div>',
  ["U-005"], "Stages, AC matrix, evidence, gates, integrity, pass diff, outputs")

S("05", "plan-review", "/qa/runs/:id/plan", "FORGE-QA / Runs / HOS-42 / Plan", "Plan review · HOS-42 pass 1", ['<span class="pill await">pending approval</span>', '<button class="btn">Request rework…</button>', '<button class="btn pri">Approve</button>'],
  '<div class="row"><div class="col" style="flex:1.5">' + card("Traceability (AC → cases)", table(["AC", "Case", "Kind", "Skill", "Decision", "Priority"],
      [["AC-1", "C1 refund intent ES→EN", "voice", '<span class="chip">twoway-voice-e2e</span>', "new", "P0"], ["AC-1", "C2 translation contains 49.99", "voice", '<span class="chip">twoway-voice-e2e</span>', "new", "P0"],
       ["AC-2", "C3 DTMF 1 routes to refunds", "voice", '<span class="chip">twoway-voice-e2e</span>', "new", "P1"], ["AC-3", "C4 translation API timeout → fallback", "integration", '<span class="chip">gotest-unit</span>', "amend", "P1"],
       ["AC-4", "C5 transcript never logs PAN", "observability", '<span class="chip">observability-logs-metrics</span>', "reuse", "P0"]]))
  + '</div><div class="col" style="flex:1">' + card("Applicability", table(["Kind", "Applies", "Reason"], [["voice", pill("pass"), "voice.paths: cmd/translate/**"], ["ui", "—", "no UI routes"], ["perf", "—", "no measurable NFR"], ["observability", pill("pass"), "AC-4 mentions logs"]]) + '<p class="note">Override: toggle + reason (before S06 only).</p>')
  + card("Estimate", '<dl class="kv"><dt>authoring</dt><dd>40 min</dd><dt>execution</dt><dd>12 min</dd><dt>cost</dt><dd>$6.80 · twoway route cost class medium</dd></dl>') + '</div></div>',
  ["U-006"], "Cases, RTM, applicability overrides, strategy selections, approve / rework")

S("06", "test-inventory", "/qa/inventory", "FORGE-QA / Inventory", "Test inventory", ['<input class="f" style="width:220px" placeholder="path, framework…">', '<button class="btn">Rebuild</button>'],
  card("", table(["File", "Framework", "Kind", "Areas", "AC map", "Flake"], [
      ["cmd/logger/retention_test.go", "gotest", "unit", '<span class="chip">logger</span>', '<span class="chip">HOS-77/AC-1</span><span class="chip">+ add</span>', '<span class="bar" style="display:inline-block;width:60px"><i style="width:5%"></i></span> 0.05'],
      ["test/redis/stream_test.go", "gotest", "integration", '<span class="chip">logger</span>', '<span class="chip">HOS-77/AC-3</span>', '<span class="bar" style="display:inline-block;width:60px"><i style="width:30%;background:var(--risk)"></i></span> 0.30'],
      ["web/e2e/settings.spec.ts", "playwright", "e2e", '<span class="chip">console-ui</span>', '<span class="chip">HOS-4/AC-1</span>', "0.00"],
      ["api/tests/test_orders.py", "pytest", "api", '<span class="chip">orders</span>', "—", "0.00"]])) + '<p class="note">Inventory = every test file that exists. The approved, reusable subset is the Library.</p>',
  ["U-007"], "Files on disk/repo, flake heat, file→AC map, rebuild")

S("07", "voice-studio", "/qa/voice", "FORGE-QA / Voice", "Voice Scenario Studio · translation-refund-es-en", ['<span class="chip">route 12345-deepl · medium</span>', '<button class="btn">Compile</button>', '<button class="btn pri" disabled>Run</button>'],
  '<div class="row"><div class="col" style="flex:1.6">' + card("Timeline (L = caller es-ES · R = agent en-US)", '<div class="tl">' + "".join(f'<div style="left:{l}%;width:{w}%;top:{t}px;background:{c}">{x}</div>' for l, w, t, c, x in [(2, 22, 10, "#0B6E6E", "caller: Hola, quiero un reembolso"), (27, 20, 50, "#2E6FB5", "agent: Sure, what is the order?"), (50, 18, 10, "#0B6E6E", "caller: DTMF 1 2 #"), (70, 24, 50, "#2E6FB5", "agent: Refund of 49.99 approved")]) + '</div>')
  + card("Expectations", table(["Source", "Location", "Op", "Expected", "AC"], [["TRANSCRIPT", "elements[].translated", "ContainsAnyI", "refund|reembolso", "AC-1"], ["STATS", "sessions[{APP.ClientCID}].telephony.dtmf_count", "=", "3", "AC-2"], ["STATS", "legs", "!=", "0", "AC-2"], ["SCORE", "analysis.csat_score.score", ">=", "4", "AC-1"]]) + '<div class="lint">no_numeric_not_equal · STATS legs uses <b>!=</b> on a numeric value — use Range("1,99") or two tests</div>')
  + '</div><div class="col" style="flex:1">' + card("Agent assertions", table(["Kind", "Target", "Threshold"], [["wer", "caller turns", "≤ 0.15"], ["judge", "translation adequacy", "≥ 4"], ["timing", "tts_ttfa_ms", "≤ 700"]]))
  + card("Routes & artifacts", '<p class="note">Catalog: 12345 · glossary · 12345-dlp · 12345-deepl · 12345_deepgramTTS_stream … Artifact registry: TRANSCRIPT · STATS · QA · SCORE (+ add source).</p><button class="btn">Route request…</button>') + '</div></div>',
  ["U-010"], "Scenario timeline, voices, DTMF, compile lint, run, replay, routes, artifact registry (hidden unless twoway enabled)")

S("08", "repository", "/qa/repo", "FORGE-QA / Repo", "Repository · humanifyos-voice @ main", ['<select class="f" style="width:180px"><option>main</option></select>', '<button class="btn">PRs (3)</button>'],
  '<div class="row"><div class="card" style="width:260px"><h2>Tree</h2><pre>cmd/\n  logger/\n    main.go\n    retention.go\n    retention_test.go\npkg/\n  common/\ntest/\n  redis/\n.env.example  (masked)</pre></div>'
  + '<div class="col" style="flex:1">' + card("cmd/logger/retention.go · blame on", '<pre>12  a3f9e  sl   func Trim(ctx context.Context, t Tenant) (int, error) {\n13  a3f9e  sl       days := t.RetentionDays(30)\n14  b71c2  jd       minID := streamMinID(now().AddDate(0,0,-days))\n15  b71c2  jd       n, err := rdb.XTrimMinID(ctx, key(t), minID).Result()</pre>')
  + card("Propose test-path patch", '<p class="note">Editing is enabled only inside the write scope (tests/**, **/*_test.go). src paths show “outside write scope”.</p><button class="btn">Edit as proposal</button>') + '</div></div>',
  ["U-011"], "Tree, file viewer, blame, PRs, search, propose test-path patch")

S("09", "reports", "/qa/reports", "FORGE-QA / Reports", "Reports · ledger", ['<select class="f" style="width:160px"><option>group by PR</option></select>', '<button class="btn">Export CSV</button>'],
  '<div class="row"><div class="col" style="flex:1.4">' + card("Cost by PR · September", table(["PR", "Ticket", "Runs", "Tokens in/out", "Cost"], [["#142", "HOS-77", "3", "412k / 38k", "$9.84"], ["#139", "HOS-42", "2", "610k / 52k", "$14.10"], ["#131", "HOS-4", "2", "205k / 19k", "$4.02"], ["", "<b>Total</b>", "41", "7.1M / 0.6M", "<b>$412.33</b>"]], num=(2, 3, 4)))
  + '</div><div class="col" style="flex:1">' + card("Cost by stage", "".join(f'<div style="display:flex;gap:8px;align-items:center;font-size:12px;margin:3px 0"><span style="width:44px" class="mono">{s}</span><span class="bar" style="flex:1"><i style="width:{p}%"></i></span><span class="mono">{d}</span></div>' for s, p, d in [("S08", 92, "$138"), ("S06", 55, "$82"), ("S03b", 40, "$61"), ("S10", 28, "$42"), ("S02", 18, "$27"), ("S09", 10, "$15")])) + '</div></div>',
  ["U-012"], "Ledger per PR/ticket/stage/model/skill, trends, CSV")

S("09b", "monthly-report", "/qa/reports/monthly", "FORGE-QA / Reports / Monthly", "Monthly quality report · September 2026", ['<button class="btn">Download PDF</button>'],
  card("", '<div style="max-width:780px;margin:0 auto"><h2 style="font-size:18px">HumanifyOS · QA in September</h2><dl class="kv"><dt>Runs</dt><dd>41 (pass 29 · risk 7 · fail 5)</dd><dt>Kicked back at gate</dt><dd>9 tickets (median fix time 3 h)</dd><dt>Mean time to verdict</dt><dd>38 min</dd><dt>Cost</dt><dd>$412.33 · $10.06 per run</dd><dt>Top flaky tests</dt><dd>test/redis/stream_test.go (0.30)</dd><dt>Coverage on changed lines</dt><dd>84 % (+3)</dd><dt>Learning</dt><dd>1 skill promoted (redis-inject), 2 proposals open</dd></dl><p class="note">No PII. Generated from qa_work_ledger + qa_verdicts.</p></div>'),
  ["U-012"], "Printable monthly quality report (HTML/PDF)")

S("09c", "changelog", "/qa/reports/changelog", "FORGE-QA / Reports / Changelog", "Weekly changelog · 2026-W39", ['<select class="f" style="width:140px"><option>customer</option></select>', '<button class="btn">Copy markdown</button>'],
  card("", '<h2>Logger</h2><p><b>Expire conversation logs after 30 days per tenant</b> — Conversation logs older than the tenant retention window are deleted nightly. Default is 30 days.<br><span class="note">• Logs older than the window disappear after the job is enabled • Legal-hold tenants can set a longer window • No UI in this release</span></p><h2>Console</h2><p><b>See your conversation log retention window</b> — Tenant Settings shows how many days conversation logs are kept.</p>')
  + card("Missing release notes (1)", '<p class="note">HOS-93 passed and merged without a Release Notes block → ask the author.</p>'),
  ["U-012"], "Weekly release notes from tickets that passed and merged")

S("10", "setup-wizard", "/qa/setup", "FORGE-QA / Setup", "Setup · new project LOOM", [],
  '<div class="row"><div class="card" style="width:260px">' + "".join(f'<div style="display:flex;justify-content:space-between;padding:6px 0;border-bottom:1px solid var(--line);font-size:13px"><span>{i}. {n}</span>{pill(s)}</div>' for i, (n, s) in enumerate([("Tracker", "done"), ("SCM", "done"), ("Repos (scan)", "in_review"), ("Models", "queued"), ("Evidence", "queued"), ("Template", "queued"), ("Voice (off)", "disabled"), ("Verify", "queued")], 1)) + '</div>'
  + '<div class="col" style="flex:1">' + card("Repo scan · bitbucket.org/ttec/loom", table(["Proposal", "Kind", "Value", ""], [["☑", "test_commands", "make test", "new"], ["☑", "build_run", "docker compose up api", "new"], ["☑", "environment", "local-compose · docker, db, redis", "new"], ["☑", "skill", "gotest-unit, openapi-schemathesis", "new"], ["☐", "skill", "playwright-ui (web/ found)", "new"]]) + '<p></p><button class="btn pri">Apply selected</button>') + '</div></div>',
  ["U-013"], "Tracker → SCM → repos scan → models → evidence → template → voice → verify")

S("11", "configuration", "/qa/config", "FORGE-QA / Config", "Configuration", ['<button class="btn pri">Save revision</button>'],
  '<div class="tabs"><span>Integrations</span><span>Secrets</span><span>Environments</span><span>Models</span><span class="on">YAML</span><span>Sync</span><span>Notifications</span><span>API keys</span></div>'
  + '<div class="row"><div class="col" style="flex:1.4">' + card("thresholds.yaml", '<pre>coverageChangedPct: <span class="diff-del">80</span> <span class="diff-add">85</span>\nmutationScore: 60\nassertionDensityLines: 12\nretries: 2\na11ySerious: 0\napiBreaking: block\nvoice:\n  werMax: 0.15\n  judgeMin: 4</pre>')
  + '</div><div class="col" style="flex:1">' + card("Revisions", table(["Rev", "Actor", "Diff", ""], [["r14", "u-admin", "coverageChangedPct 80→85", "rollback"], ["r13", "u-admin", "retries 3→2", "rollback"], ["r12", "scout", "areas +billing", "rollback"]]))
  + card("Secrets", '<p class="note">Names only; values are write-only. <span class="chip">store:jira</span><span class="chip">store:bitbucket</span><span class="chip">store:model</span></p>') + '</div></div>',
  ["U-013"], "Integrations, secret vault (names only), environments, models, YAML revisions + rollback, sync, notifications, API keys")

S("12", "output-jira-comment", "/qa/runs/:id/outputs/jira", "FORGE-QA / Runs / HOS-77 / Jira comment", "Output · Jira living comment", ['<span class="pill risk">qa:risk</span>'],
  card("", '<pre>FORGE-QA · HOS-77 · pass 2 · commit b71c2e · RISK · 31 min · $3.12\n\n| AC   | Status | Steps rev | Skills                      | Evidence          |\n| AC-1 | PASS   | 2         | redis-inject                | junit, log        |\n| AC-2 | PASS   | 2         | gotest-unit                 | junit             |\n| AC-3 | RISK   | 2         | gotest-unit                 | junit (flaky)     |\n| AC-4 | PASS   | 2         | observability-logs-metrics  | observations.json |\n\nGates: coverage 86/80 ✓ · mutation 65/60 ✓ · density 1/9 ✓\nPass history: 1 FAIL (Sep 30) → 2 RISK (Oct 1)\nLabels: qa:risk (exclusive)</pre>'),
  ["U-005"], "Rendered Jira living comment preview (from the bundle)")

S("13", "output-pr-check", "/qa/runs/:id/outputs/pr", "FORGE-QA / Runs / HOS-77 / PR", "Output · PR check + comment", ['<span class="pill risk">forge-qa · STOPPED (risk)</span>'],
  card("Bitbucket build status", '<dl class="kv"><dt>key</dt><dd class="mono">forge-qa</dd><dt>state</dt><dd>STOPPED (RISK)</dd><dt>url</dt><dd class="mono">/qa/runs/run_01J9K…Q2</dd></dl>') + card("PR comment (upserted by marker)", '<pre>&lt;!-- forge:qa:HOS-77 --&gt;\nFORGE-QA pass 2 — RISK. AC-3 flaky (passed on retry). Accepted steps rev 2. Cost $3.12.</pre>'),
  ["U-005"], "PR build status/check and the upserted PR comment")

S("14", "output-bundle", "/qa/runs/:id/outputs/bundle", "FORGE-QA / Runs / HOS-77 / Bundle", "Output · RunBundle", ['<button class="btn">Download zip</button>'],
  '<div class="row"><div class="col" style="flex:1">' + card("Files", table(["File", "Bytes", "sha256"], [["bundle.json", "2.1k", "9f2a…"], ["01-completeness.json", "1.4k", "a1c3…"], ["06-test-steps.rev2.json", "8.8k", "77be…"], ["09-execution.json", "12k", "c09d…"], ["10-verdict.json", "4.2k", "e51a…"], ["junit/gotest.xml", "3.3k", "02ff…"], ["observations.json", "1.1k", "5a90…"], ["ledger.json", "0.9k", "31d7…"]], num=(1,))) + '</div><div class="col" style="flex:1">'
  + card("verdict.json", '<pre>{\n  "runId": "run_01J9K…Q2",\n  "ticketRef": "HOS-77", "pass": 2,\n  "overall": "risk",\n  "perAc": [{"acId":"AC-3","status":"risk",\n             "classification":"flaky"}],\n  "gates": [...], "integrity": [...]\n}</pre>') + '</div></div>',
  ["U-005"], "Bundle file list and verdict.json viewer")

S("16", "strategies", "/qa/strategies", "FORGE-QA / Strategies", "Test strategies", ['<button class="btn">Propose in English…</button>', '<button class="btn pri">New strategy</button>'],
  '<div class="tabs"><span class="on">Strategies</span><span>Proposals (2)</span><span>Selections</span></div><div class="row"><div class="col" style="flex:1">'
  + card("", table(["Key", "Status", "Applies when", "Uses 30d"], [["backend-default", pill("active"), "layer backend, not voice", "31"], ["voice-translation", pill("active"), "area voice-*", "6"], ["ui-default", pill("active"), "layer ui", "9"]])) + '</div><div class="col" style="flex:1.2">'
  + card("Proposal · repeated_verifier → skill sip-header-diff", '<p class="note">Evidence: 3 runs used near-identical custom verifiers (HOS-42 p1, HOS-51 p2, HOS-60 p1).</p><pre>sip-header-diff/\n  skill.yaml\n  SKILL.md\n  templates/verify.go.tmpl\n  selftest/</pre><p></p><button class="btn pri">Approve (experimental)</button> <button class="btn">Request changes</button> <button class="btn dan">Reject</button>') + '</div></div>',
  ["U-008"], "Strategy registry, editor, versions, proposals review, selections explorer")

S("17", "library", "/qa/library", "FORGE-QA / Library", "Approved test library", ['<input class="f" style="width:300px" placeholder="Search by AC text: entries older than 30 days…">'],
  card("", table(["Asset", "Kind", "Skill", "Approval", "Uses", "Pass", "Flake", "Provenance"], [
      ["retention_ac1_test.go", "test", '<span class="chip">redis-inject</span>', pill("approved"), "7", "7", "0", "HOS-77 p1 · rev 2"],
      ["translation-refund-es-en.json", "template", '<span class="chip">twoway-voice-e2e</span>', pill("candidate"), "1", "1", "0", "HOS-42 p1"],
      ["orders-baseline v1", "dataset", '<span class="chip">synthetic-data</span>', pill("approved"), "12", "—", "—", "import"],
      ["settings.spec.ts", "test", '<span class="chip">playwright-ui</span>', pill("retired"), "5", "2", "3", "HOS-4 p1"]], num=(4, 5, 6))),
  ["U-007"], "Approved assets with provenance, stats, approve/retire, semantic search")

S("18", "skills", "/qa/skills", "FORGE-QA / Skills", "Skills", ['<button class="btn">Import skill…</button>'],
  '<div class="row"><div class="col" style="flex:1.4">' + card("", table(["Skill", "Proves", "Version", "Maturity", "Cost", "Enabled"], [
      ["gotest-unit", "unit, integration", "1.3.0", pill("approved"), "low", pill("enabled")], ["redis-inject", "integration, data", "1.2.0", pill("approved"), "low", pill("enabled")],
      ["playwright-ui", "ui, a11y, visual", "2.0.1", pill("approved"), "medium", pill("enabled")], ["k6-perf", "perf", "1.1.0", pill("approved"), "medium", pill("enabled")],
      ["twoway-voice-e2e", "voice", "1.0.0", pill("approved"), "high", pill("disabled")], ["sip-header-diff", "custom", "0.1.0", pill("experimental"), "low", pill("enabled")]]))
  + '</div><div class="col" style="flex:1">' + card("redis-inject · SKILL.md", '<pre># When to use\nA service consumes Redis streams …\n# Setup\n# Pattern\n# What to assert\n# Anti-patterns\n# Example</pre><p></p><button class="btn">Run selftest</button> <span class="pill pass">selftest ok · 41 s</span>') + '</div></div>',
  ["U-008"], "Catalog vs project, enable/pin, import, manifest, SKILL.md, selftest, delete guard")

S("19", "memory", "/qa/memory", "FORGE-QA / Memory", "Project memory", ['<button class="btn">Render MEMORY.md</button>', '<button class="btn">Import…</button>'],
  '<div class="tabs">' + "".join(f'<span class="{"on" if s == "build_run" else ""}">{s}</span>' for s in ["purpose", "services", "build_run", "test_commands", "environments", "observe", "known_flakes", "qa_answers", "do_not"]) + '</div>'
  + card("", table(["Entry", "Status", "Confidence", "Source", ""], [["docker compose -f deploy/compose/test.yml up logger redis", pill("active"), "1.0", "clarification · HOS-77", ""],
                                                                     ["make run  (logger)", pill("proposed"), "0.5", "scout · Oct 1", '<button class="btn pri">Confirm</button> <button class="btn">Reject</button>'],
                                                                     ["go run ./cmd/logger", pill("stale"), "0.3", "run learning · failed twice", '<button class="btn">Fix</button>']])),
  ["U-009"], "Sections, entries with confidence and provenance, confirm/reject, render, import, sync")

S("20", "scout", "/qa/scout", "FORGE-QA / Scout", "Scout review", ['<button class="btn pri">Run scout</button>'],
  card("Report · Oct 1 02:10 (nightly, propose-only)", '<dl class="kv"><dt>Languages</dt><dd>go, typescript</dd><dt>Services</dt><dd>logger (consumer), api (http)</dd><dt>Capabilities</dt><dd>docker, redis, db</dd><dt>OpenAPI</dt><dd>spec/openapi-loom.yaml</dd></dl>')
  + card("Proposals", table(["", "Kind", "Value", "State"], [["☑", "memory · test_commands", "make test-integration", pill("proposed")], ["☐", "memory · build_run", "make run ↔ docker compose up (conflict)", pill("stale")], ["☑", "area", "billing ← cmd/billing/**", pill("proposed")]]) + '<p></p><button class="btn pri">Apply selected</button>'),
  ["U-009"], "Scan report, proposals diff vs memory/areas/environments, apply")

S("21", "areas-regression", "/qa/areas", "FORGE-QA / Areas & regression", "Areas & regression", ['<button class="btn">New area</button>', '<button class="btn pri">New plan</button>'],
  '<div class="row"><div class="card" style="width:320px"><h2>Area tree</h2><pre>logger          voice ✗  nightly ✓\n  retention\nvoice-translation voice ✓\nconsole-ui\nbilling         (proposed)</pre></div><div class="col" style="flex:1">'
  + card("Regression plans", table(["Plan", "Kind", "Areas / pins", "Schedule", "Env", "Last", ""], [["logger-nightly", "area", "logger", "0 2 * * * (daily 02:00 UTC)", "local-compose", pill("pass"), '<button class="btn">Run now</button>'], ["full-weekly", "full", "all include_in_full", "0 3 * * 0", "staging", pill("risk"), '<button class="btn">Run now</button>']]))
  + card("Schedules", table(["Kind", "Cron", "Next"], [["scout", "0 2 * * *", "Oct 2 02:00"], ["changelog", "0 6 * * 1", "Oct 5 06:00"], ["sla_sweep", "*/15 * * * *", "09:30"]])) + '</div></div>',
  ["U-009"], "Area tree with rules, regression plans, schedules, run-now")

S("22", "approvals", "/qa/approvals", "FORGE-QA / Approvals", "Approvals inbox", ['<select class="f" style="width:160px"><option>pending</option></select>'],
  card("", table(["Kind", "Subject", "Requested", "Summary", ""], [
      [pill("pending") + ' plan', "HOS-42 pass 1", "worker · 09:05", "5 cases, 4 voice, est. $6.80", '<button class="btn pri">Approve</button> <button class="btn">Reject…</button>'],
      [pill("pending") + ' risk', "HOS-4 AC-3", "u-qa · 08:50", "flaky on retry; env known issue", '<button class="btn pri">Accept risk</button> <button class="btn">Reject…</button>'],
      [pill("pending") + ' costly_skill', "twoway-voice-e2e", "worker · 09:06", "route 12345-deepl cost class high", '<button class="btn pri">Allow for run</button>']])),
  ["U-014"], "Plan, steps, risk, costly skill, proposal, memory, route-request approvals")

S("23", "steps-browser", "/qa/steps", "FORGE-QA / Steps", "Test steps", ['<input class="f" style="width:200px" placeholder="ticket ref">'],
  card("", table(["Ticket", "Rev", "Status", "Source", "Author", "Updated"], [["HOS-77", "2", pill("in_review"), "ai_rework", "worker", "09:14"], ["HOS-77", "1", "superseded", "ai", "worker", "08:40"], ["HOS-42", "1", pill("accepted"), "ai", "u-appr", "Sep 30"]])),
  ["U-014"], "All step sets by ticket with revision and status")

S("24", "datasets", "/qa/datasets", "FORGE-QA / Datasets", "Synthetic datasets", ['<button class="btn pri">Generate…</button>'],
  card("", table(["Name", "Version", "Rows", "Seed", "Fingerprint", ""], [["orders-baseline", "2", "customers 50 · orders 200", "43", "c1f0…", '<button class="btn">Download</button>'], ["tenants-retention", "1", "tenants 3 · entries 600", "42", "88ab…", '<button class="btn">Download</button>']]))
  + card("Generate", '<pre>{ "tables": [{ "name": "orders", "rows": 200, "columns": [\n  {"name":"id","generator":"uuid"}, {"name":"customer_id","generator":"ref:customers.id"},\n  {"name":"total","generator":"money"} ]}] }</pre>'),
  ["U-007"], "Datasets with schema, seed, versions, download, generate")

S("25", "audit", "/qa/audit", "FORGE-QA / Audit", "Audit log", ['<button class="btn">Export CSV</button>'],
  card("", table(["When", "Actor", "Action", "Target"], [["09:15", "u-appr", "steps.accepted", "HOS-77 rev 2"], ["09:02", "u-admin", "config.revised", "thresholds r14"], ["08:58", "apikey:ci", "run.started", "HOS-77 pass 2"], ["08:40", "u-qa", "auth.denied", "POST /v1/approvals (role)"]])),
  ["U-012"], "Who did what, filters, CSV")

S("26", "clarifications", "/qa/clarifications", "FORGE-QA / Clarifications", "Clarifications", [],
  card("HOS-51 · S03b · expires in 2 h", '<p><b>1.</b> How do I start the translation service locally? <span class="note">why: steps 3–5 need a running service · blocks st_4, st_5</span></p><input class="f" placeholder="answer (becomes memory qa_answers)"><p></p><p><b>2.</b> Which Redis stream carries translated segments? <span class="note">blocks st_6</span></p><input class="f" value="hos.translate.out"><p></p><button class="btn pri">Answer</button>'),
  ["U-014"], "Open questions across tickets; answer inline; answers become memory")

S("27", "tenants-admin", "/qa/admin/tenants", "FORGE-QA / Admin / Tenants", "Tenants (platform admin)", ['<button class="btn pri">New tenant</button>'],
  card("", table(["Tenant", "Projects", "Members", "Runs 30d", "Quota"], [["t1 · Acme", "HOS, LOOM", "14", "53", "runs 500/mo"], ["t2 · Other", "OTH", "3", "4", "runs 100/mo"]], num=(2, 3))),
  ["U-014"], "Tenants, projects, quotas (platform_admin only)")

# write
index_rows = []
for s in SCREENS:
    fn = f"{s['id']}-{s['slug']}.html"
    open(os.path.join(OUT, fn), "w").write(shell(s["id"], s["slug"], s["crumb"], s["title"], s["actions"], s["body"], s["route"]))
    index_rows.append(s)
json.dump([{k: v for k, v in s.items() if k in ("id", "slug", "route", "title", "tickets", "job")} for s in SCREENS], open(os.path.join(OUT, "screens.json"), "w"), indent=1)
gal = "".join(f'<a class="g" href="{s["id"]}-{s["slug"]}.html"><img src="{s["id"]}-{s["slug"]}.png" alt="{H.escape(s["title"])}"><b>{s["id"]} · {H.escape(s["title"])}</b><span>{s["route"]} · {", ".join(s["tickets"])}</span></a>' for s in SCREENS)
open(os.path.join(OUT, "index.html"), "w").write(f"""<!doctype html><html lang="en"><head><meta charset="utf-8"><title>FORGE-QA Screens</title>
<style>body{{margin:0;padding:20px 24px;background:#F7FAFA;color:#182A2E;font:14px/1.4 "IBM Plex Sans",system-ui,sans-serif}}h1{{font-size:20px}}
.grid{{display:grid;grid-template-columns:repeat(auto-fill,minmax(320px,1fr));gap:14px}}a.g{{display:flex;flex-direction:column;gap:4px;text-decoration:none;color:inherit;background:#fff;border:1px solid #D5DEDE;border-radius:8px;padding:8px}}
a.g img{{width:100%;border-radius:4px;border:1px solid #D5DEDE}}a.g span{{font-size:12px;color:#5C6F72}}</style></head><body>
<h1>FORGE-QA console screens — design references (FORGEQA/ui/screens)</h1><p>Each screen is an HTML file (open in a browser) and a PNG (1440×900). UI tickets link the files they implement. Behaviour: spec/SCREENS.md.</p>
<div class="grid">{gal}</div></body></html>""")
print(len(SCREENS), "screens written to", OUT)
