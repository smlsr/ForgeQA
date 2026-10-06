#!/usr/bin/env python3
"""next.py — what can each person start RIGHT NOW?

Usage (from the ADDI/HOS-FORGEQA repo root or anywhere):
  python3 FORGEQA/tools/ticket-gen/next.py --merged P-001,P-003,P-004 --running P-002,P-006
  python3 FORGEQA/tools/ticket-gen/next.py --merged-file merged.txt --running-file running.txt
  python3 FORGEQA/tools/ticket-gen/next.py --merged P-001 --who "Dev 1"

Reads FORGEQA/plan/schedule.json. A ticket is startable when every blocker is merged, it is not
running/merged, and none of its lock folders overlaps a running ticket's lock folders. Output is in
priority order (longest remaining critical path first), with the planned owner and the home lane.
"""
import argparse, json, os, sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
S = json.load(open(os.path.join(ROOT, "plan", "schedule.json")))
T = {t["id"]: t for t in S["tickets"]}


def ids(arg, path):
    out = set()
    if arg: out |= {x.strip().upper() for x in arg.split(",") if x.strip()}
    if path: out |= {l.strip().upper() for l in open(path) if l.strip() and not l.startswith("#")}
    bad = out - set(T)
    if bad: sys.exit(f"unknown ticket ids: {sorted(bad)}")
    return out


def overlap(a, b):
    return a == b or a.startswith(b.rstrip("/") + "/") or b.startswith(a.rstrip("/") + "/")


ap = argparse.ArgumentParser()
ap.add_argument("--merged"); ap.add_argument("--merged-file")
ap.add_argument("--running"); ap.add_argument("--running-file")
ap.add_argument("--who", help="only show tickets whose home lane or planned owner is this person")
a = ap.parse_args()
merged = ids(a.merged, a.merged_file); running = ids(a.running, a.running_file)
ready, held = [], []
for i, t in T.items():
    if i in merged or i in running: continue
    if not all(b in merged for b in t["deps"]): continue
    clash = next((r for r in running for x in t["locks"] for y in T[r]["locks"] if overlap(x, y)), None)
    (held if clash else ready).append((i, clash))
key = lambda p: (-T[p[0]].get("priority", T[p[0]]["rankDays"]), p[0])
ready.sort(key=key); held.sort(key=key)
if a.who: ready = [p for p in ready if a.who in (T[p[0]]["home"], T[p[0]]["owner"])]
print(f"merged {len(merged)}/{len(T)} · running {len(running)} · startable now {len(ready)} · held by lock {len(held)}\n")
for i, _ in ready:
    t = T[i]
    print(f"START {i:6} {t['size']:2} home={t['home']:6} planned={t['owner']} agent {t['slot']}"
          f"{'  ◆critical' if t['critical'] else ''}  {t['summary'][:70]}")
for i, c in held:
    print(f"HOLD  {i:6} lock overlaps running {c}")
free = len(S["people"]) * S["agentsPerPerson"] - len(running)
print(f"\nfree agent windows: {free}. At this merge window ({' / '.join(S.get('mergeWindows', []))}), start the top {min(free, len(ready))} START lines (critical ◆ first); home lane first, anyone may borrow.")
