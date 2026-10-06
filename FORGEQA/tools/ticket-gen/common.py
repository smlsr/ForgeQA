"""Shared helpers for the FORGE-QA ticket generator.

Every ticket is fully expanded (ForgeQaJiraBatchExpanded). Helpers only fill mechanical defaults;
prose is written per ticket. `T()` returns a dict; `ac()` / `nfr()` build entries.
"""
import re

PREAMBLE = {"title": "CURSOR_PREAMBLE (long-form rules; auto-loaded in Cursor via .cursor/rules/forge-qa + AGENTS.md)", "url": "spec/CURSOR_PREAMBLE.md"}
SCHEMA = {"title": "SCHEMA + addenda", "url": "spec/SCHEMA.md"}
OPENAPI_CORE = {"title": "OpenAPI core", "url": "spec/openapi/forge-qa.yaml"}
OPENAPI_EXT = {"title": "OpenAPI extensions", "url": "spec/openapi/forge-qa-ext.yaml"}
OPENAPI_CONSOLE = {"title": "OpenAPI console", "url": "spec/openapi/forge-qa-console.yaml"}
OPENAPI_MANUAL = {"title": "OpenAPI manual QA", "url": "spec/openapi/forge-qa-manual.yaml"}
PIPELINE = {"title": "PIPELINE", "url": "spec/PIPELINE.md"}
SKILLS = {"title": "SKILLS", "url": "spec/SKILLS.md"}
STRATEGIES = {"title": "STRATEGIES", "url": "spec/STRATEGIES.md"}
MEMORY = {"title": "MEMORY", "url": "spec/MEMORY.md"}
VOICE = {"title": "VOICE-TWOWAY", "url": "spec/VOICE-TWOWAY.md"}
OUTPUTS = {"title": "OUTPUTS", "url": "spec/OUTPUTS.md"}
JIRA = {"title": "JIRA", "url": "spec/JIRA.md"}
BUS = {"title": "BUS_EVENTS", "url": "spec/BUS_EVENTS.md"}
CONFIG = {"title": "CONFIG-KEYS", "url": "spec/CONFIG-KEYS.md"}
FIXTURES = {"title": "FIXTURES", "url": "spec/FIXTURES.md"}
SCREENS = {"title": "SCREENS", "url": "spec/SCREENS.md"}
FRONTEND = {"title": "FRONTEND (front-end platform rules)", "url": "spec/FRONTEND.md"}
FE_ARCH = {"title": "Front-end platform architecture (source of record)", "url": "spec/frontend-platform-architecture.html"}
INSTALL = {"title": "INSTALL", "url": "spec/INSTALL.md"}
FORGE = {"title": "FORGE-MOUNT", "url": "spec/FORGE-MOUNT.md"}
OTEL = {"title": "OTEL", "url": "spec/OTEL.md"}
UNPACK = {"title": "UNPACK_TOKEN", "url": "spec/UNPACK_TOKEN.md"}
MANUAL = {"title": "MANUAL-QA", "url": "spec/MANUAL-QA.md"}
FUNC = {"title": "FUNCTION-CATALOG", "url": "spec/FUNCTION-CATALOG.md"}
DOCS = {"title": "DOCS-IN-CODE", "url": "spec/DOCS-IN-CODE.md"}
ADDENDUM2 = {"title": "SCHEMA-ADDENDUM-2 + sql/004", "url": "spec/SCHEMA-ADDENDUM-2.md"}

LOG_BACKEND = {
    "events": [],
    "requiredFieldsEveryLine": ["service", "module", "req_id", "tenant_id", "project_id"],
    "neverLog": ["Bearer tokens", "secret values", "PAN", "prompt or completion bodies", "artifact bytes", "production PII"],
    "retention": "30d app logs; audit rows 400d",
}
LOG_UI = {
    "events": [],
    "requiredFieldsEveryLine": ["req_id", "route"],
    "neverLog": ["Bearer tokens", "secret values", "email"],
    "retention": "browser console only; no server persistence",
}
MET_NONE = {"metrics": [], "dashboard": "", "alerts": [], "sloTouched": "none"}
ENV_LOCAL = {
    "name": "local-compose",
    "testData": "spec/fixtures/tokens.json, spec/fixtures/seed-projects.json and fixtures/qa/* systems under test. Synthetic only. No production PII, no live Jira/Bitbucket/vendor calls in unit tests.",
}
DR_DEFAULT = {"dependsOn": [], "vendorsInTest": [], "risks": "none beyond scope creep — implement only the listed ACs", "rollback": "Revert the PR; no data migration to undo unless a migration file is listed in dataMigration."}

_AC_RE = re.compile(r"^Given .+?, when .+?, then .+", re.I | re.S)


def ac(n, kind, text):
    assert kind in ("happy", "negative", "edge", "flag_on", "flag_off", "nfr"), kind
    assert _AC_RE.match(text), f"AC-{n} not Given/when/then: {text[:60]}"
    return {"id": f"AC-{n}", "kind": kind, "text": text}


def nfr(n, text):
    return {"id": f"NFR-{n}", "text": text}


def ev(name, level, when, fields):
    return {"name": name, "level": level, "when": when, "fields": fields}


def metric(name, typ, labels):
    return {"name": name, "type": typ, "labels": labels}


def T(tempId, summary, layer, systems, why, what, acs, *, services, apiContract, dataMigration="none",
      idempotency="n/a", configKeys=(), vendors=(), notes_impl="", outOfScope=(), nfrs=(), blockedBy=(),
      parent=None, labels=(), priority="High", issueType="Story", featureFlag=None, releaseNotes=None,
      ui=None, logging=None, metrics=None, analytics=(), environment=None, risks=None, rollback=None,
      vendorsInTest=(), notes="", links=(), areas=(), forgeMode="feature", forgeRepo="https://bitbucket.org/ttec/forge", noScreen=False):
    assert len(summary) <= 80, f"{tempId} summary too long ({len(summary)})"
    words = len(why.split())
    assert 40 <= words <= 160, f"{tempId} why has {words} words (need 40–150)"
    assert len(what.split()) >= 60, f"{tempId} what too short ({len(what.split())} words)"
    assert len(acs) >= 3, f"{tempId} needs ≥3 ACs"
    kinds = {a["kind"] for a in acs}
    assert kinds & {"negative", "edge"}, f"{tempId} needs a negative or edge AC"
    assert any("go test" in a["text"] or "pnpm test" in a["text"] or "unit test" in a["text"].lower() or "make check" in a["text"] or "selftest" in a["text"] for a in acs), f"{tempId} needs an explicit test AC"
    if layer in ("ui", "full_stack") and not noScreen:
        assert ui is not None, f"{tempId} ui layer needs userInterface"
    base_labels = ["forge-qa-expanded", "from-spec", f"layer:{layer}"] + [f"area:{a}" for a in areas]
    rn = releaseNotes or {
        "title": summary,
        "description": (what.split(". ")[0] + ".")[:280],
        "impacts": ["internal capability; no customer-visible change"],
        "audience": "internal",
        "visibility": "silent",
    }
    assert len(rn["description"]) <= 280
    assert len(rn.get("impacts", [])) <= 3
    dr = dict(DR_DEFAULT)
    dr["dependsOn"] = list(blockedBy)
    dr["vendorsInTest"] = list(vendorsInTest)
    if risks:
        dr["risks"] = risks
    if rollback:
        dr["rollback"] = rollback
    return {
        "tempId": tempId,
        "summary": summary,
        "issueType": issueType,
        "priority": priority,
        "labels": base_labels + list(labels),
        "layer": layer,
        "systems": [{"system": "forge-qa", "component": c} for c in systems],
        "areasProposed": list(areas) or [systems[0]],
        "forgeRepo": forgeRepo,
        "forgeMode": forgeMode,
        "parentTempId": parent,
        "blockedByTempIds": list(blockedBy),
        "why": why,
        "what": what,
        "outOfScope": list(outOfScope),
        "acceptanceCriteria": list(acs),
        "nfrs": list(nfrs),
        "technicalDetails": {
            "services": list(services),
            "apiContract": apiContract,
            "dataMigration": dataMigration,
            "idempotency": idempotency,
            "configKeys": list(configKeys),
            "vendors": list(vendors),
            "implementerNotes": notes_impl,
        },
        "featureFlag": featureFlag,
        "releaseNotes": rn,
        "userInterface": ui,
        "logging": logging or (LOG_UI if layer == "ui" else LOG_BACKEND),
        "metrics": metrics or MET_NONE,
        "analyticsEvents": list(analytics),
        "environment": environment or ENV_LOCAL,
        "dependenciesRisks": dr,
        "notes": notes,
        "links": [PREAMBLE] + list(links),
    }
