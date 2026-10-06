"""gen_plan.py — FORGE-QA build plan generator (writes into the FORGEQA/ spec pack).

Reads  FORGEQA/tickets/forge-qa-tickets.json + FORGEQA/plan/graph.json (written by build.py)
Writes FORGEQA/plan/schedule.json      simulated agent schedule (who runs what, when)
       FORGEQA/plan/BUILD_PLAN.md      step-by-step runbook, one step per merge window, with gates
       FORGEQA/plan/CURSOR_PLAN.md     rules, Day 0, dependency levels (∥ / →)
       FORGEQA/plan/ESTIMATE.md        sizes, agent-hours, finish per agent count and merge cadence
       FORGEQA/plan/AGENT_AUDIT.md     per-ticket readiness audit

Scheduling model (merge windows + list scheduling):
  * working clock 08:00–17:00 (9 h/day); merges happen ONLY at merge windows (default 08:30, 13:00, 17:00);
  * an agent runs its ticket for D working hours (size S 4 h, M 7 h, L 11 h, XL 16 h = agent run + review
    fixes until the PR is green), then the PR waits for the next merge window; the agent window stays
    held until the merge so the same agent can take review fixes;
  * at each window: merge every ready PR, run gates that are now complete, then start every ticket whose
    blockers are all merged, in priority order (longest remaining critical path + 1 h per ticket it unblocks), on a free window with no
    lock overlap; home lane first, otherwise BORROWED by whoever has a free window;
  * a ticket started at the 17:00 window gets OVERNIGHT_CREDIT (3 h) for its first autonomous agent pass,
    so its PR can be ready for review at 08:30 or 13:00 next day; review fixes still happen in working hours.
"""
import json, os, sys, collections, functools, math, re

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))          # …/FORGEQA (spec pack)
sys.path.insert(0, HERE)
from layout import PACK, REPO_URL, source_of
MOD = PACK
AGENTS_PER_PERSON = 6
PEOPLE = ["Shawn", "Dev 1", "Dev 2"]
HOME = {  # lane owner per ticket group
    "platform": "Shawn", "skills": "Shawn", "install": "Shawn", "quality": "Shawn",
    "api": "Dev 1", "connectors": "Dev 1", "console": "Dev 1",
    "worker": "Dev 2", "voice": "Dev 2",
}
HD = 9                     # working hours per day (08:00–17:00)
DAY_START = 8
MERGES_PER_DAY = 3
WINDOWS = {3: [(0.5, "08:30"), (5.0, "13:00"), (9.0, "17:00")],
           2: [(0.5, "08:30"), (9.0, "17:00")],
           0: [(k * 0.5, None) for k in range(1, 19)]}      # reference only: merge every 30 minutes
OVERNIGHT_CREDIT = 3      # working hours: the first autonomous agent pass of a ticket started at 17:00 runs overnight
DUR = {"S": 4, "M": 7, "L": 11, "XL": 16}                  # working hours (≈ earlier day sizes minus the merge wait)
SIZE_OVERRIDE = {"P-001": "M", "P-018": "L", "E-001": "XL", "E-005": "XL", "E-006": "XL", "V-008": "XL",
                 "E-002": "L", "E-004": "L", "I-007": "M", "U-017": "XL", "U-015": "XL", "U-001": "XL", "U-020": "L", "U-016": "M", "U-019": "M"}

d = json.load(open(os.path.join(ROOT, "tickets", "forge-qa-tickets.json")))
T = {t["tempId"]: t for t in d["tickets"]}
g = json.load(open(os.path.join(ROOT, "plan", "graph.json")))
N = {n["id"]: n for n in g["nodes"]}
IDS = [n["id"] for n in g["nodes"]]
children = collections.defaultdict(list)
for i in IDS:
    for b in N[i]["deps"]: children[b].append(i)


def size_of(i):
    if i in SIZE_OVERRIDE: return SIZE_OVERRIDE[i]
    n = N[i]; code_locks = [l for l in n["locks"] if not l.startswith(("docs/technical/", "docs/user/", "tasks/"))]
    s = n["acs"] + n["whatWords"] / 60 + 0.3 * len(code_locks)
    return "S" if s < 7.6 else "M" if s < 8.9 else "L" if s < 10.3 else "XL"


SIZE = {i: size_of(i) for i in IDS}
DOCS_H = {i: 0.5 * len(T[i]["docs"]["technical"]) + 0.5 * len(T[i]["docs"]["user"]) for i in IDS}   # page writing; screenshots come from the harness
D = {i: DUR[SIZE[i]] + DOCS_H[i] for i in IDS}


@functools.lru_cache(None)
def rank(i):  # remaining critical path length in working hours, including i
    return D[i] + max([rank(c) for c in children[i]] or [0])


@functools.lru_cache(None)
def desc(i):  # every ticket that (transitively) waits on i
    s = set()
    for c in children[i]: s |= {c} | desc(c)
    return frozenset(s)


def prio(i):  # start order: remaining critical path (hours) + 1 h per ticket it unblocks
    return rank(i) + len(desc(i))


def overlap(a, b):
    return a == b or a.startswith(b.rstrip("/") + "/") or b.startswith(a.rstrip("/") + "/")


def lock_clash(i, running_ids):
    for r in running_ids:
        for x in N[i]["locks"]:
            for y in N[r]["locks"]:
                if overlap(x, y): return r
    return None


# ---------------- gates ----------------
@functools.lru_cache(None)
def anc(i):
    s = set()
    for b in N[i]["deps"]: s |= {b} | anc(b)
    return frozenset(s)


def gate_of(i):
    p = i[0]
    if i == "P-001": return "G0"
    if i in ("P-002", "P-003", "P-004", "P-018"): return "G1"
    if p == "P": return "G2"
    if p in "AC": return "G3"
    if p == "V": return "G6"
    if p == "U" or i == "E-006": return "G7"
    if i == "E-001" or (p in "WK" and i in anc("E-001")): return "G4"
    if p in "WK" or i == "E-005": return "G5"
    return "G8"


GATES = collections.OrderedDict([
    ("G0", dict(name="Skeleton", blocking=True,
                checks=["`make check` green on Main (lint, forbidden imports, unit tests)",
                        "`make compose-up` then `curl localhost:8080/healthz` → 200 {\"status\":\"ok\"}",
                        "`VERSION` and `versions.yaml` present at the repo root; CI runs on every PR"],
                red="Nobody starts anything. Fix on the P-001 branch; every later agent copies these conventions.")),
    ("G1", dict(name="Contracts (types, utils, CI, ports)", blocking=True,
                checks=["`go build ./...` and `go vet ./...` clean",
                        "`go test ./pkg/lib/ports/...` — every fake passes its `portstest` conformance suite",
                        "`cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` compile with fakes wired",
                        "CI (P-002) runs on every PR and blocks merge when red"],
                red="Freeze the fan-out: the next batch (≈30 agents' worth) codes against these ports. Fix the port/fake first, then release the batch.")),
    ("G2", dict(name="Platform core", blocking=False,
                checks=["`go test ./pkg/lib/db/... -run Isolation` (RLS via qa_set_tenant; Q7 cross-project → 404)",
                        "bus round-trip test (publish → subscribe → dedupe) on `qa-bus`",
                        "`go test ./pkg/lib/sandbox/... ./pkg/lib/policy/...` (fail-closed policy, egress rules)",
                        "`scripts/seed-dev.sh` seeds t1/t2 and fixtures boot with `make -C fixtures/qa/<name> selftest-*`"],
                red="Stop starting new tickets whose blockers include the red ticket; everything else keeps running.")),
    ("G3", dict(name="API surface + connectors", blocking=False,
                checks=["A-024 OpenAPI contract test green (routes ⇔ `spec/openapi/*.yaml`)",
                        "every handler registered in `cmd/qa-api/routes.go`; UnpackToken + membership on every route",
                        "connector suites replay recorded HTTP fixtures (no live Jira/Bitbucket in tests)"],
                red="Console pages that call the red area wait; other lanes continue.")),
    ("G4", dict(name="Pipeline Phase A/B", blocking=False,
                checks=["E-001 green: `go test ./tests/e2e/phaseab/...` (gate, judge, plan, steps rework, clarifications)",
                        "RunBundle for each scenario contains stage JSON S00–S07 and events.jsonl"],
                red="Phase C tickets that are not yet started wait; running ones continue on fakes.")),
    ("G5", dict(name="Phase C + skills", blocking=False,
                checks=["E-005 green: `go test ./tests/e2e/phasec/...` (PASS/FAIL/RISK, Q6 FAIL never in manual queue, Q8 logger ticket loads no browser/SIP, Q10–Q12, re-entry)",
                        "each built-in skill passes `forge-qa skills selftest <key>`"],
                red="Release work (G8) waits; fix-forward on the owning ticket's branch.")),
    ("G6", dict(name="Voice", blocking=False,
                checks=["V-008 green: twoway voice E2E against `fixtures/qa/voice-mock` (four artifacts, WER assert, replay HTML)",
                        "voice stays opt-in: applicability skips voice unless the project enables it"],
                red="Voice lane fixes; nothing else is blocked by voice.")),
    ("G7", dict(name="Console + surfaces", blocking=False,
                checks=["E-006 green: `go test ./tests/e2e/surfaces/...` (web UI, API contract, voice, all-in-one)",
                        "`pnpm turbo run lint typecheck test` + console Playwright smoke against services/mock-api and qa-api; visual baselines match `ui/screens/*.png`; boundary lint clean"],
                red="Only the page ticket that is red is reopened.")),
    ("G8", dict(name="Release", blocking=False,
                checks=["E-002 security suite, E-004 perf/load targets, E-003 docs build",
                        "I-007 release pipeline dry run; installers (I-*) and Forge mount (F-*) green",
                        "tag `forge-qa/v1.0.0`"],
                red="Do not tag. Reopen the failing ticket.")),
])
GATE = {i: gate_of(i) for i in IDS}


# ---------------- simulation ----------------
def clock(t):
    """working-clock hours since Day 1 08:00 -> 'Day 3 13:00' (a time exactly at day end reads 17:00)."""
    d = int(math.floor(t / HD + 1e-9)); r = t - d * HD
    if r < 1e-9 and t > 0: d -= 1; r = HD
    h = DAY_START + r; hh = int(h); mm = int(round((h - hh) * 60))
    if mm == 60: hh += 1; mm = 0
    return f"Day {d + 1} {hh:02d}:{mm:02d}"


def simulate(per_person=AGENTS_PER_PERSON, people=PEOPLE, merges=MERGES_PER_DAY, record=False):
    slots = [(p, k + 1) for p in people for k in range(per_person)]
    running = {}                                     # id -> (slot, pr_ready_time)
    merged = {}                                      # id -> merge time
    started = {}
    events = []

    def step(t, label, merged_now):
        ready = [i for i in IDS if i not in started and all(b in merged for b in N[i]["deps"])]
        ready.sort(key=lambda i: (-prio(i), i))
        starts, queued = [], []
        for i in ready:
            clash = lock_clash(i, running)
            if clash: queued.append((i, f"lock held by {clash}")); continue
            busy = [v[0] for v in running.values()]
            freeslots = [s for s in slots if s not in busy]
            if not freeslots: queued.append((i, "no free agent window")); continue
            home = HOME[N[i]["group"]]
            mine = [s for s in freeslots if s[0] == home]
            if mine: s = mine[0]; borrowed = False
            else:
                cnt = collections.Counter(x[0] for x in freeslots)
                best = max(people, key=lambda p: (cnt[p], -people.index(p)))
                s = [x for x in freeslots if x[0] == best][0]; borrowed = True
            dur = D[i] - (OVERNIGHT_CREDIT if t > 0 and abs(t % HD) < 1e-9 else 0)
            dur = max(dur, 1)
            running[i] = (s, t + dur)
            last = [b for b in N[i]["deps"] if abs(merged[b] - t) < 1e-9]
            started[i] = dict(id=i, owner=s[0], slot=s[1], start=t, ready=t + dur, end=None, size=SIZE[i],
                              borrowed=borrowed, home=home, trigger=last,
                              waited=round(t - max([merged[b] for b in N[i]["deps"]] or [0.0]), 2))
            starts.append(i)
        if record and (merged_now or starts):
            events.append(dict(t=t, label=label, merged=merged_now, starts=starts, queued=queued,
                               running=sorted(running, key=lambda i: running[i][0])))

    step(0.0, "Day 1 08:00", [])
    d = 0
    while len(merged) < len(IDS):
        for off, lab in WINDOWS[merges]:
            tw = d * HD + off
            now = sorted([i for i, (s, rt) in running.items() if rt <= tw + 1e-9], key=lambda i: running[i][0])
            merged_now = []
            for i in now:
                s, _ = running.pop(i); merged[i] = tw; started[i]["end"] = tw; merged_now.append((i, s))
            step(tw, f"Day {d + 1} {lab}" if lab else clock(tw), merged_now)
            if len(merged) == len(IDS): break
            if not running: raise SystemExit("deadlock: nothing running, nothing startable")
        d += 1
    return dict(makespan=max(merged.values()), started=started, events=events, merged=merged)


SIM = simulate(record=True)
S = SIM["started"]
MAKESPAN = SIM["makespan"]
GATE_T = {gk: max(SIM["merged"][i] for i in IDS if GATE[i] == gk) for gk in GATES}
WORKDAYS = math.ceil(MAKESPAN / HD - 1e-9)


def sz(i): return f"{SIZE[i]}·{D[i]:g}h"


def short(i, n=64):
    s = N[i]["summary"]; return s if len(s) <= n else s[:n - 1] + "…"


def agent(i): return f"{S[i]['owner']} · agent {S[i]['slot']}"


def locks_str(i, n=3):
    L = list(N[i]["locks"])
    return ", ".join(f"`{x}`" for x in L[:n]) + (f" +{len(L) - n}" if len(L) > n else "")


# ---------------- critical path ----------------
cp = [max(IDS, key=lambda i: (rank(i) if not N[i]["deps"] else -1, i))]
while children[cp[-1]]:
    cp.append(max(children[cp[-1]], key=lambda c: (rank(c), c)))
CP = set(cp)
peak = max(len(e["running"]) for e in SIM["events"])
agent_hours = sum(D.values())
WIN_TXT = " · ".join(lab for _, lab in WINDOWS[MERGES_PER_DAY])

# ---------------- schedule.json (times in working days = hours / 9, plus clock labels) ----------------
def tick(i):
    s = S[i]
    return dict(s, start=s["start"] / HD, ready=s["ready"] / HD, end=s["end"] / HD, startLabel=clock(s["start"]),
                readyLabel=clock(s["ready"]), mergeLabel=clock(s["end"]), hours=D[i], waited=s["waited"])


sched = dict(module=MOD, generatedAt=d.get("source", {}).get("generatedAt"), agentsPerPerson=AGENTS_PER_PERSON,
             people=PEOPLE, homeLanes=HOME, durationsHours=DUR, hoursPerDay=HD, mergeWindows=[lab for _, lab in WINDOWS[MERGES_PER_DAY]],
             makespanDays=MAKESPAN / HD, makespanLabel=clock(MAKESPAN), workdays=WORKDAYS, agentDays=round(agent_hours / HD, 1),
             agentHours=agent_hours, peakAgents=peak, criticalPath=cp, criticalHours=rank(cp[0]),
             gates=[dict(key=k, name=v["name"], blocking=v["blocking"], reachedDay=GATE_T[k] / HD, reachedLabel=clock(GATE_T[k]),
                         members=[i for i in IDS if GATE[i] == k], checks=v["checks"], ifRed=v["red"]) for k, v in GATES.items()],
             tickets=[dict(tick(i), summary=N[i]["summary"], group=N[i]["group"], gate=GATE[i], deps=N[i]["deps"],
                           unlocks=sorted(children[i]), locks=N[i]["locks"], critical=i in CP, rankDays=rank(i) / HD, priority=round(prio(i), 1),
                           screens=N[i].get("screens", [])) for i in sorted(IDS, key=lambda i: (S[i]["start"], S[i]["owner"], S[i]["slot"]))],
             events=[dict(t=e["t"] / HD, label=e["label"], merged=[m for m, _ in e["merged"]], starts=e["starts"],
                          queued=[q for q, _ in e["queued"]], running=e["running"]) for e in SIM["events"]])
json.dump(sched, open(os.path.join(ROOT, "plan", "schedule.json"), "w"), indent=1)

# ---------------- BUILD_PLAN.md ----------------
L = []
w = L.append
NA = len(PEOPLE) * AGENTS_PER_PERSON
w("# BUILD_PLAN.md — FORGE-QA step-by-step agent runbook")
w("")
w(f"Repo **`ADDI/HOS-FORGEQA`** ({REPO_URL}). Every path below is relative to the repo root: `{MOD}/…` is the read-only spec pack, everything else is product code. "
  f"Tickets: `{MOD}/tickets/forge-qa-tickets.json` (Jira: `{MOD}/JIRA_IMPORT.json`). Cursor loads the FORGE-QA rules automatically (`.cursor/rules/forge-qa/*.mdc` + `AGENTS.md`, installed by `{MOD}/bootstrap.sh`), so an agent needs only `Implement <TEMP_ID>`; other harnesses paste `{MOD}/spec/CURSOR_PREAMBLE.md`.")
w("")
w("## The numbers")
w("")
w(f"| | |\n|---|---|\n| Tickets | **{len(IDS)}** |\n| People × agent windows | **{len(PEOPLE)} × {AGENTS_PER_PERSON} = {NA}** concurrent Cloud Agents |\n"
  f"| Merge windows | **{MERGES_PER_DAY} per day: {WIN_TXT}** (the only times PRs merge and new agents start) |\n"
  f"| Total agent work | **{agent_hours:g} agent-hours** ≈ {agent_hours / HD:.1f} agent-days (S 4 h · M 7 h · L 11 h · XL 16 h of working time per ticket, incl. review fixes) |\n"
  f"| Planned finish | **{clock(MAKESPAN)}** — {WORKDAYS} working days |\n| Peak agents running | **{peak}** of {NA} |\n"
  f"| Critical path | {len(cp)} tickets / {rank(cp[0]):g} agent-hours: {' → '.join(cp)} |")
w("")
w("## Daily rhythm")
w("")
w("| Time | What everyone does |\n|---|---|")
w("| **08:30 merge window** | Review the PRs agents produced overnight (tickets started at 17:00) and anything that missed the 17:00 merge; merge what is green (◆ first); start what that unblocks. The forecast puts most merges at 13:00 and 17:00, because an overnight pass alone rarely finishes a ticket. Anything that does merge at 08:30 pulls the plan forward. |")
w("| **13:00 merge window** | Same: merge what finished this morning, run gates, start the next batch. |")
w("| **17:00 merge window** | Same, then start the next batch before leaving. Those agents do their first autonomous pass overnight (the plan credits 3 working hours), so their PRs are ready for review at 08:30 or 13:00. |")
w("| Between windows | Agents never ask questions and never wait for approval, so there is nothing to answer. Review PRs as they turn green (PR body + `tasks/<TEMP_ID>/PLAN.md` § Decisions and § Blockers) so the next window is a quick merge; for review findings start `Rework <TEMP_ID>` in that ticket's window. Nothing merges between windows. |")
w("| **After every merge window** | `Main` red → start `Fix Main` in the first free window before anything else. |")
w("| **17:00, after merging** | One person starts `Sweep lessons` in a free window (about 30 minutes): it promotes repeated lessons from `tasks/lessons/` into `.cursor/rules/forge-qa-lessons/`, so the next morning's agents start smarter. |")
w("")
w("## How to run this plan (read once)")
w("")
w("1. **A merge window is the trigger.** Each step below is one merge window: *merge these PRs → run these gates → start these agents*. "
  "Times are the forecast. If a PR is late or early, follow the rule instead of the clock: at every window a ticket starts when **all** of its blockers are merged "
  f"(trigger table at the bottom), or run `python3 {MOD}/tools/ticket-gen/next.py --merged <ids> --running <ids>`.")
w("2. **One ticket = one Cloud Agent window = one branch** `feature/<TEMP_ID>-<slug>`. Start it with `Implement <TEMP_ID>` (or the Jira key); the FORGE-QA Cursor rules load automatically and the agent reads the ticket from `tickets/forge-qa-tickets.json`. "
  "The window stays with that ticket until it merges, so the same agent takes the review fixes (`Rework <TEMP_ID>`). "
  "Agents run fully autonomously: they plan in `tasks/<TEMP_ID>/PLAN.md`, decide instead of asking, record decisions and blockers there, and open the PR ready for review.")
w("3. **Never two agents on the same lock folder.** The plan guarantees it (zero lock clashes between tickets that run at the same time). "
  "If you start something out of order, check its locks in the trigger table first.")
w(f"4. **Home lane, then borrow.** Shawn = platform, skills, install, quality · Dev 1 = API, connectors, console · Dev 2 = worker stages/engines, voice. "
  f"Each person runs up to {AGENTS_PER_PERSON} windows; when yours are full and someone has a free one, they take it (**borrowed** below).")
w("5. **Merge order inside a window:** critical-path ◆ PRs first, then by ticket id. You (not the agent) merge after `make check` is green and `tasks/<TEMP_ID>/RESULT.json`, the plan and the docs pages are in the PR. "
  "Append-only files (`cmd/qa-api/routes.go`, `pnpm-workspace.yaml` catalog, `apps/web/console/package.json` deps, `cmd/*/wire.go`, `pkg/lib/bus/types.go`, `cmd/qa-api/ready.go`, `pkg/lib/auth/routes.go`, "
  "`api/openapi/*.yaml`, `docs/technical/contracts/*.md`, `db/migrations/`, `deploy/compose/docker-compose.yml` include list): rebase and keep both sides. Task folders, docs pages and lesson files never conflict (one owner each). `pnpm-lock.yaml`: run `pnpm install` after rebase, never hand-merge; `routeTree.gen.ts` is generated and gitignored.")
w("6. **Gates** (G0–G8) run in the window where their last ticket merges. G0 and G1 are blocking for everyone; the rest stop only the lane that is red.")
w("")
w("## The five prompts (all one line; the rules do the rest)")
w("")
w("| Prompt | When | Branch | What the agent does |\n|---|---|---|---|")
w("| `Implement <TEMP_ID>` | the ticket's start window | `feature/<TEMP_ID>-<slug>` | plan in `tasks/<TEMP_ID>/PLAN.md` → build → prove every AC → docs → PR ready for review |")
w("| `Rework <TEMP_ID>` | review comments or red checks on its PR | same branch | fixes every comment and check, writes a lesson per correction |")
w("| `Fix <TEMP_ID>: <symptom>` | a bug in a merged ticket | `fix/<TEMP_ID>-<slug>` | failing test first, root-cause fix inside that ticket's locks, lesson |")
w("| `Fix Main` | `Main` red after a merge window | `fix/main-<time>` | finds the breaking PR by its `Forge-Ticket` trailer, fixes the root cause, lesson |")
w("| `Sweep lessons` | daily after the 17:00 merge | `chore/lessons-<date>` | promotes repeated or high-severity lessons into `.cursor/rules/forge-qa-lessons/` |")
w("")
w("`Rework`, `Fix` and `Sweep lessons` PRs merge at the next window like any other. They are not in the forecast: budget roughly one window-slot a day for them.")
w("")
w("## Gates")
w("")
w("| Gate | Name | Reached (forecast window) | Tickets | Blocking |\n|---|---|---|---|---|")
for k, v in GATES.items():
    mem = [i for i in IDS if GATE[i] == k]
    w(f"| **{k}** | {v['name']} | {clock(GATE_T[k])} (after {max(mem, key=lambda i: SIM['merged'][i])}) | {len(mem)} | {'yes' if v['blocking'] else 'lane only'} |")
w("")
for k, v in GATES.items():
    mem = [i for i in IDS if GATE[i] == k]
    w(f"### {k} — {v['name']}")
    w("")
    w(f"Members: {', '.join(mem)}")
    w("")
    w("Run:")
    for c_ in v["checks"]: w(f"- {c_}")
    w(f"\nIf red: {v['red']}")
    w("")
w("## Day 0 (humans, before any agent)")
w("")
w(f"1. Create the empty Bitbucket repo `HOS-FORGEQA` in project `ADDI` (slug `hos-forgeqa`). Unzip `FORGEQA.zip` at its root so `{MOD}/` exists (nothing else goes in that folder).")
w(f"   Run `./{MOD}/bootstrap.sh` from the repo root: it installs `.cursor/rules/forge-qa/`, `AGENTS.md` and `CLAUDE.md`, seeds the live contracts "
  "(`api/openapi/`, `db/migrations/`, `fixtures/data/`, `docs/technical/contracts/`, `examples/`, `install/`) and the agent workspace templates "
  "(`tasks/` with the per-ticket PLAN/RESULT templates and `tasks/lessons/`, `docs/` with page templates). Commit everything on `Main`.")
w(f"2. Jira: import `{MOD}/JIRA_IMPORT.json` (System → External system import → JSON). Fallback: `{MOD}/tickets/JIRA_IMPORT.csv`. See `{MOD}/tickets/JIRA_IMPORT_README.md`.")
w(f"3. Each person opens Cursor → Cloud Agents and confirms {AGENTS_PER_PERSON} agent windows can run in parallel on `ADDI/HOS-FORGEQA` (default branch `Main`), and that the Atlassian plugin is connected so agents can read FORGE-QA issues and post progress. Prompts can use the temp id or the Jira key: `Implement P-001` or `Implement FQA-1`.")
w(f"4. Put the three merge windows ({WIN_TXT}) on everyone's calendar.")
w(f"5. Open `{MOD}/plan/CURSOR_SWIMLANE.pdf` (page 1 = who runs what, when) and `{MOD}/plan/BUILD_MAP.html` (tracker).")
w("")
w("## The runbook — one step per merge window")
w("")
step = 0
gate_emitted = set()
for e in SIM["events"]:
    step += 1
    t = e["t"]
    head = "kick-off" if t == 0 else "merge window"
    w(f"### Step {step} — {e['label']} · {head}")
    w("")
    if e["merged"]:
        w(f"Merge **{len(e['merged'])}** PR{'s' if len(e['merged']) > 1 else ''}: " + ", ".join(
            f"**{m}**{' ◆' if m in CP else ''} ({s[0]} a{s[1]}, green ≈ {clock(S[m]['ready']).split(' ', 2)[2]})" for m, s in
            sorted(e["merged"], key=lambda x: (x[0] not in CP, x[0]))))
        w("")
    for gk in GATES:
        if gk not in gate_emitted and abs(GATE_T[gk] - t) < 1e-9:
            gate_emitted.add(gk)
            v = GATES[gk]
            w(f"> **GATE {gk} — {v['name']}** is complete in this window. Run: " + "; ".join(v["checks"]) + f". {'**Blocking** — ' if v['blocking'] else ''}If red: {v['red']}")
            w("")
    if e["starts"]:
        w(f"Start **{len(e['starts'])}** agent{'s' if len(e['starts']) > 1 else ''}:")
        w("")
        for i in e["starts"]:
            s = S[i]
            why = []
            if s["trigger"]: why.append("unblocked by " + ", ".join(s["trigger"]))
            elif not N[i]["deps"]: why.append("no blockers")
            else: why.append(f"was waiting {s['waited']:g} h for an agent window")
            if s["borrowed"]: why.append(f"borrowed from {s['home']}'s lane")
            crit = " · **critical path**" if i in CP else ""
            ui = f" · screens: {', '.join('`' + x + '`' for x in N[i]['screens'][:4])}" if N[i].get("screens") else ""
            w(f"- **{agent(i)}** → **{i}** {short(i)} ({sz(i)}; green ≈ {clock(s['ready'])}, merge {clock(s['end'])}) — {'; '.join(why)}{crit} · locks {locks_str(i)}{ui}")
        w("")
    else:
        w("No new agents: nothing else is unblocked yet.")
        w("")
    if e["queued"]:
        w("Ready but waiting: " + "; ".join(f"{q} ({r})" for q, r in e["queued"]))
        w("")
    run = [i for i in e["running"] if i not in e["starts"]]
    if run:
        w(f"Still running ({len(run)}): " + ", ".join(run))
        w("")
    freecount = NA - len(e["running"])
    if freecount and not e["queued"] and t > 0:
        w(f"_Free windows after this step: {freecount}._")
        w("")
w(f"**Done: all {len(IDS)} tickets merged at {clock(MAKESPAN)}.** Tag `forge-qa/v1.0.0` after G8.")
w("")
w("## Per-person view")
w("")
for p in PEOPLE:
    mine = sorted([i for i in IDS if S[i]["owner"] == p], key=lambda i: (S[i]["slot"], S[i]["start"]))
    w(f"### {p} — {len(mine)} tickets ({sum(D[i] for i in mine):g} agent-hours)")
    w("")
    for k in range(1, AGENTS_PER_PERSON + 1):
        seq = [i for i in mine if S[i]["slot"] == k]
        w(f"- **agent {k}:** " + (" → ".join(f"{i}{'*' if S[i]['borrowed'] else ''} ({clock(S[i]['start']).replace('Day ', 'D')})" for i in seq) or "—"))
    w("")
w("`*` = borrowed from another lane. Time = forecast start (a merge window).")
w("")
w("## Trigger table (every ticket)")
w("")
w("| Ticket | Summary | Agent | Size | Start (window) | Merge (window) | Start when merged | Unlocks | Gate |\n|---|---|---|---|---|---|---|---|---|")
for i in sorted(IDS, key=lambda i: (S[i]["start"], i)):
    w(f"| **{i}**{' ◆' if i in CP else ''} | {short(i, 70)} | {agent(i)}{' (borrowed)' if S[i]['borrowed'] else ''} | {sz(i)} | {clock(S[i]['start'])} | {clock(S[i]['end'])} | "
      f"{', '.join(N[i]['deps']) or '—'} | {', '.join(sorted(children[i])) or '—'} | {GATE[i]} |")
w("")
w("◆ = on the critical path (review these first in every window).")
open(os.path.join(ROOT, "plan", "BUILD_PLAN.md"), "w").write("\n".join(L) + "\n")

# ---------------- CURSOR_PLAN.md ----------------
lv = collections.defaultdict(list)
for i in IDS: lv[N[i]["level"]].append(i)
C = []
c = C.append
c("# CURSOR_PLAN.md — rules, Day 0 and dependency levels")
c("")
c(f"{len(IDS)} tickets for module `{MOD}`. The step-by-step runbook (who starts what, when) is **`{MOD}/plan/BUILD_PLAN.md`**; the picture is **`{MOD}/plan/CURSOR_SWIMLANE.pdf`**. This file is the rulebook and the level view.")
c("")
c("## Rules for every agent")
c("")
c(f"- Branch `feature/<TEMP_ID>-<slug>` off `Main`. In Cursor the rules in `.cursor/rules/forge-qa/` and `AGENTS.md` load automatically: prompt `Implement <TEMP_ID>`. Other harnesses: paste `{MOD}/spec/CURSOR_PREAMBLE.md` first.")
c(f"- All code lives at the repo root, outside `{MOD}/` (Go module `go.mod`, console `apps/web/console`, front-end rules `{MOD}/spec/FRONTEND.md`). `{MOD}/` is read-only. Run every command from the repo root.")
c("- Edit only the ticket's lock folders (`technicalDetails.services`) and the append-only shared files listed in `.cursor/rules/forge-qa/10-forge-qa-core.mdc`.")
c("- Consume other areas through `pkg/lib/ports` and test with `pkg/lib/ports/fakes`; never import another ticket's implementation package.")
c("- Register your implementation with ONE line in the right `cmd/*/wire.go`.")
c("- Fully autonomous: never ask, never wait for approval; plan, decisions, blockers and verification in `tasks/<TEMP_ID>/PLAN.md` (rules: `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc`).")
c("- PR must contain `tasks/<TEMP_ID>/PLAN.md` + `RESULT.json`, green `make check`, contract updates (OpenAPI, schema, bus events, config keys) when touched, and the ticket's docs pages (technical; user + screenshots when listed).")
c("- UI tickets: build to the screen files in `ui/screens/<id>-<slug>.html|png` named in the ticket; those are the design of record. Front-end structure, stack and import rules: `spec/FRONTEND.md`.")
c("")
c("## Levels (a ticket's level = longest chain of blockers under it)")
c("")
c("Everything in one level can run at the same time (∥). Different levels are ordered only through the named blockers — you do **not** wait for a whole level to finish.")
c("")
for k in sorted(lv):
    ids = sorted(lv[k], key=lambda i: (-rank(i), i))
    c(f"### Level {k} — {len(ids)} ticket{'s' if len(ids) > 1 else ''} ∥")
    c("")
    for i in ids:
        c(f"- **{i}** {short(i, 80)} ({sz(i)}) · after {', '.join(N[i]['deps']) or '—'} · {HOME[N[i]['group']]} · locks {locks_str(i, 4)}")
    c("")
open(os.path.join(ROOT, "plan", "CURSOR_PLAN.md"), "w").write("\n".join(C) + "\n")

# ---------------- ESTIMATE.md ----------------
E = []
e_ = E.append
e_("# ESTIMATE.md — size, effort, and how agent count and merge cadence change the finish date")
e_("")
cnt = collections.Counter(SIZE.values())
e_("| Size | Working hours/ticket | Tickets | Agent-hours |\n|---|---|---|---|")
for k in ("S", "M", "L", "XL"):
    e_(f"| {k} | {DUR[k]:g} | {cnt[k]} | {cnt[k] * DUR[k]:g} |")
e_(f"| Docs pages (technical + user, written in the same PR) | 0.5 per page | {sum(1 for i in IDS for _ in T[i]['docs']['technical'] + T[i]['docs']['user'])} pages | {sum(DOCS_H.values()):g} |")
e_(f"| **Total** | | **{len(IDS)}** | **{agent_hours:g}** (≈ {agent_hours / HD:.1f} agent-days) |")
e_("")
e_(f"Critical path: **{rank(cp[0]):g} agent-hours** ({len(cp)} tickets) plus the wait for a merge window after each of them. "
   "No number of agents finishes faster than this chain.")
e_("")
e_(f"Finish = working day of the last merge (08:00–17:00 clock). Tickets started at 17:00 get {OVERNIGHT_CREDIT} h of overnight agent time; everything else runs in working hours.")
e_("")
e_("| Agents per person | Total agents | 2 merges/day (08:30, 17:00) | **3 merges/day (08:30, 13:00, 17:00)** | Merge every 30 min (reference) |\n|---|---|---|---|---|")
for per in (3, 4, 5, 6, 8, 10):
    cells = []
    for m in (2, 3, 0):
        r = simulate(per_person=per, merges=m)
        cells.append(f"{math.ceil(r['makespan'] / HD - 1e-9)} days ({clock(r['makespan'])})")
    mark = " ← plan" if per == AGENTS_PER_PERSON else ""
    e_(f"| {per}{mark} | {per * len(PEOPLE)} | {cells[0]} | **{cells[1]}** | {cells[2]} |")
e_("")
e_(f"Plan of record: **{len(PEOPLE)} × {AGENTS_PER_PERSON} agents, {MERGES_PER_DAY} merge windows** → last merge {clock(MAKESPAN)}. "
   "Size is derived from ACs, scope words and lock folders, with overrides for E2E and ports tickets.")
e_("")
e_("| Ticket | Size | Hours | Remaining path (hours) |\n|---|---|---|---|")
for i in sorted(IDS, key=lambda i: (-rank(i), i)):
    e_(f"| {i} | {SIZE[i]} | {D[i]:g} | {rank(i):g} |")
open(os.path.join(ROOT, "plan", "ESTIMATE.md"), "w").write("\n".join(E) + "\n")

# ---------------- AGENT_AUDIT.md ----------------
A = []
a_ = A.append
a_("# AGENT_AUDIT.md — can a Cloud Agent with zero context finish each ticket?")
a_("")
a_("Checks per ticket: ≥3 ACs incl. a negative/edge AC and a test AC; scope ≥ 60 words; lock folders outside the read-only FORGEQA/ pack; every blocker exists; "
   "every link resolves to a file in this pack; UI tickets name their screen files; no lock clash with any ticket that can run concurrently.")
a_("")
a_("| Ticket | ACs | neg/edge | test AC | scope words | locks | links ok | screens | clash-free | verdict |\n|---|---|---|---|---|---|---|---|---|---|")
fails = 0
for i in IDS:
    t = T[i]
    acs = t["acceptanceCriteria"]
    neg = any(a.get("kind") in ("negative", "edge") for a in acs)
    tst = any(re.search(r"go test|pnpm (?:--filter \S+ )?test|pnpm turbo run[^`]*test|unit test|make check|selftest", a["text"]) for a in acs)
    words = len(t["what"].split())
    lk = all(not x.startswith(MOD + "/") for x in t["technicalDetails"]["services"])   # implementation never writes into the pack
    links_ok = all((source_of(l["url"]) or "") and os.path.exists(source_of(l["url"])) for l in t.get("links", []) if not l["url"].startswith("http"))
    scr = (not t.get("userInterface")) or bool(N[i].get("screens"))
    clash = False
    for j in IDS:
        if j == i or j in anc(i) or i in anc(j): continue
        if any(overlap(x, y) for x in N[i]["locks"] for y in N[j]["locks"]): clash = True; break
    ok = len(acs) >= 3 and neg and tst and words >= 60 and lk and links_ok and scr and not clash
    fails += not ok
    yn = lambda b: "✓" if b else "✗"
    a_(f"| {i} | {len(acs)} | {yn(neg)} | {yn(tst)} | {words} | {yn(lk)} | {yn(links_ok)} | {yn(scr) if t.get('userInterface') else '—'} | {yn(not clash)} | {'READY' if ok else 'FIX'} |")
a_("")
a_(f"**{len(IDS) - fails} / {len(IDS)} READY.**")
open(os.path.join(ROOT, "plan", "AGENT_AUDIT.md"), "w").write("\n".join(A) + "\n")

print(f"plan: last merge {clock(MAKESPAN)} ({WORKDAYS} days) · agent-hours {agent_hours:g} · peak {peak}/{NA} · critical {len(cp)} tickets/{rank(cp[0]):g}h · audit fails {fails}")
print("gates:", {k: clock(GATE_T[k]) for k in GATES})
if fails: sys.exit(1)

