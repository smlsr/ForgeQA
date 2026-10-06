"""docs_map.py — which documentation pages, screenshots and task folder each ticket owns.

Two documentation sources (spec/DOCS.md):
  docs/technical/   how it works   — one page per ticket: docs/technical/<area>/<slug>.md
  docs/user/        how to use it  — one page per user-facing ticket: docs/user/<area>/<slug>.md
                                     + one screenshot per console screen: docs/user/img/<screen-id>-<slug>.png
Per-ticket working state: tasks/<TEMP_ID>/ (PLAN.md, RESULT.json).

Every path here is added to the ticket's lock units, so two agents never write the same page, image or task file.
Navigation is generated from the folder tree (no shared index to edit); cross-links go in page frontmatter `related:`.
"""
import re, json, os, collections

TECH_AREA = {"P": "platform", "A": "api", "W": "worker", "K": "skills", "V": "voice", "C": "connectors",
             "U": "console", "I": "install", "F": "forge", "E": "quality"}

# user-facing tickets → docs/user/<area>/
USER_AREA = {}
USER_AREA.update({f"U-{n:03d}": "console" for n in range(1, 15)})
USER_AREA.update({"I-001": "cli", "P-009": "cli", "I-002": "install", "I-003": "install", "I-004": "install",
                  "I-005": "install", "I-007": "install", "I-006": "integrations"})
USER_AREA.update({i: "integrations" for i in ["C-002", "C-003", "C-004", "C-005", "C-007", "C-008", "C-009", "C-012", "F-002"]})
USER_AREA.update({f"K-{n:03d}": "skills" for n in range(2, 13)})
USER_AREA.update({"V-001": "voice", "V-007": "voice"})

STOP = {"and", "with", "the", "a", "of", "for", "to", "per", "on", "in", "+"}


def slug(summary, max_words=5):
    head = summary.split(":")[0] if ":" in summary and len(summary.split(":")[0].split()) <= 6 else summary
    words = [w for w in re.split(r"[^a-z0-9]+", head.lower()) if w and w not in STOP]
    return "-".join(words[:max_words]) or "page"


def build(tickets, screens):
    """tickets: list of dicts with tempId/summary; screens: ui/screens/screens.json. Returns {tempId: docs}."""
    out, used = {}, collections.defaultdict(set)
    shot_owner = {}
    for s in screens:   # each screenshot has exactly one owner: the first user-facing console ticket that lists the screen
        own = [t for t in s["tickets"] if USER_AREA.get(t) == "console"] or s["tickets"]
        shot_owner[s["id"]] = (own[0], f"docs/user/img/{s['id']}-{s['slug']}.png")
    for t in tickets:
        i, summ = t["tempId"], t["summary"]
        area = TECH_AREA[i[0]]
        sl = slug(summ)
        if sl in used[("t", area)]: sl = f"{sl}-{i.lower()}"
        used[("t", area)].add(sl)
        d = {"tasks": f"tasks/{i}/", "technical": [f"docs/technical/{area}/{sl}.md"], "user": [], "screenshots": []}
        if i in USER_AREA:
            ua = USER_AREA[i]; us = slug(summ)
            if us in used[("u", ua)]: us = f"{us}-{i.lower()}"
            used[("u", ua)].add(us)
            d["user"].append(f"docs/user/{ua}/{us}.md")
        d["screenshots"] = [p for sid, (o, p) in sorted(shot_owner.items()) if o == i]
        out[i] = d
    return out


def locks(d):
    return [d["tasks"].rstrip("/")] + d["technical"] + d["user"] + d["screenshots"]


def sentence(d):
    s = (f"WORK + DOCS (part of the definition of done): keep your plan, progress and RESULT.json in `{d['tasks']}` "
         f"(PLAN.md from tasks/_TEMPLATE/PLAN.md); write the technical page `{d['technical'][0]}` (how it works)")
    if d["user"]:
        s += f" and the user page `{d['user'][0]}` (how to use it)"
    if d["screenshots"]:
        s += ("; capture " + ", ".join(f"`{p}`" for p in d["screenshots"]) +
              " with `pnpm --filter @forge-qa/console docs:shots -- --only <screen-id>` and embed them in the user page")
    return s + ". Use the templates in docs/_templates/, add a Mermaid diagram for any flow, never edit another ticket's page (link it in `related:`)."
