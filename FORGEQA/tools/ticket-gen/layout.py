"""layout.py — one place that knows where things live in the FORGE-QA repo.

Repository  FORGE-QA = Bitbucket ttec-digital-ip / project ADDI / repo HOS-FORGEQA, default branch Main (its own repo, separate from FORGE).
  FORGEQA/            the spec pack: design of record, READ-ONLY for implementation agents
                      (spec, plan, tickets, ui/screens, jira, e2e-spec, decks, tools/ticket-gen, repo-root templates)
  <everything else>   source code, live contracts, docs, CI — at the repo root

Live contracts are seeded once from the pack by FORGEQA/bootstrap.sh and are owned by code tickets afterwards:
  FORGEQA/spec/openapi/*.yaml     → api/openapi/
  FORGEQA/spec/sql/*.sql          → db/migrations/
  FORGEQA/spec/fixtures/*         → fixtures/data/
  FORGEQA/spec/<contract>.md      → docs/technical/contracts/<contract>.md   (BUS_EVENTS, CONFIG-KEYS, SCHEMA*, PORTS, OTEL)
  FORGEQA/examples/               → examples/
  FORGEQA/install/                → install/
Created by tickets (no seed): schemas/ (JSON Schemas, P-003).
Also seeded once: tasks/ (per-ticket PLAN.md + RESULT.json, lessons) and docs/ templates from FORGEQA/repo-root/.
Installed (refreshed by --rules): .cursor/rules/forge-qa/, AGENTS.md, CLAUDE.md.
"""
import os, re

PACK = "FORGEQA"
# Repository identity — change here only, then run make_all.py.
#   Everyone (people, Jira, the Atlassian plugin in Cursor) calls it FORGE-QA.
#   Bitbucket Cloud: workspace ttec-digital-ip, project ADDI, repository HOS-FORGEQA (slug hos-forgeqa),
#   default branch "Main" (capital M — branch names are case-sensitive).
#   Example: https://bitbucket.org/ttec-digital-ip/hos-forgeqa/src/Main/
NAME = "FORGE-QA"
WORKSPACE = "ttec-digital-ip"
PROJECT = "ADDI"
REPO_NAME = "HOS-FORGEQA"
REPO_SLUG = f"{PROJECT}/{REPO_NAME}"                 # project/repo: ADDI/HOS-FORGEQA
REPO_URL = f"https://bitbucket.org/{WORKSPACE}/{REPO_NAME.lower()}"   # the project is not part of a Cloud URL
DEFAULT_BRANCH = "Main"
BROWSE = f"{REPO_URL}/src/{DEFAULT_BRANCH}/"
GO_MODULE = f"bitbucket.org/{WORKSPACE}/{REPO_NAME.lower()}"
JIRA_PROJECT_NAME, JIRA_KEY = "FORGE-QA", "FQA"       # Jira keys cannot contain a hyphen
HERE = os.path.dirname(os.path.abspath(__file__))
PACK_DIR = os.path.abspath(os.path.join(HERE, "..", ".."))       # …/FORGEQA
REPO_DIR = os.path.dirname(PACK_DIR)                              # repo root (parent of FORGEQA)

LIVE_MD = ["BUS_EVENTS.md", "CONFIG-KEYS.md", "SCHEMA.md", "SCHEMA-ADDENDUM.md", "SCHEMA-ADDENDUM-2.md", "PORTS.md", "OTEL.md"]
SEED = [("spec/openapi", "api/openapi"), ("spec/sql", "db/migrations"), ("spec/fixtures", "fixtures/data")] + \
       [(f"spec/{m}", f"docs/technical/contracts/{m}") for m in LIVE_MD] + [("examples", "examples"), ("install", "install")]
CREATED = [("spec/schemas", "schemas")]
# agent-workflow templates seeded once (never overwritten): per-ticket task folders, lessons, docs page templates
TEMPLATE_SEED = [("repo-root/tasks", "tasks"), ("repo-root/docs", "docs")]
# installed (overwritten on --rules): Cursor rules, AGENTS.md, CLAUDE.md
INSTALLED = [("repo-root/.cursor/rules/forge-qa", ".cursor/rules/forge-qa"), ("repo-root/AGENTS.md", "AGENTS.md"), ("repo-root/CLAUDE.md", "CLAUDE.md")]
PACK_PREFIXES = ["spec", "plan", "tickets", "ui", "jira", "e2e-spec", "decks", "tools/ticket-gen", "tools/build-pack", "repo-root"]

# prefix rewrite table, longest first: (source prefix as written in ticket sources, rewritten prefix)
_MAP = sorted([(a, b) for a, b in SEED + CREATED if a != b] + [(p, f"{PACK}/{p}") for p in PACK_PREFIXES],
              key=lambda x: -len(x[0]))
_PAT = re.compile(r"(?<![\w./@:-])(" + "|".join(
    re.escape(a) + (r"(?![\w-]|\.\w)" if "." in a.rsplit("/", 1)[-1] else r"(?=/|(?![\w-]|\.\w))" if "/" in a else r"(?=/)")
    for a, _ in _MAP) + r")")


def qpath(p):
    """Map a path as written in ticket sources to its repo-root-relative location."""
    if not p or p.startswith(("http", PACK + "/")) or p.startswith(".") and not p.startswith("./"):
        return p
    p = p[2:] if p.startswith("./") else p
    for a, b in _MAP:
        if p == a or p.startswith(a + "/"):
            return b + p[len(a):]
    return p


def qtext(s):
    """Rewrite every pack/live path inside prose."""
    return _PAT.sub(lambda m: dict(_MAP)[m.group(1)], s) if s else s


def source_of(path):
    """Where a repo-root-relative path's content comes from in this build: a file in the pack, or None if a ticket creates it."""
    if path.startswith(PACK + "/"):
        return os.path.join(PACK_DIR, path[len(PACK) + 1:])
    for a, b in SEED:
        if path == b or path.startswith(b + "/"):
            return os.path.join(PACK_DIR, a + path[len(b):])
    return None


def browse(path):
    return BROWSE + path
