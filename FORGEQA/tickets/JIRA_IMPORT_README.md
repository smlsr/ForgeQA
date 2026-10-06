# Importing FORGE-QA into Jira

Two equivalent files carry all 145 tickets. Both put **every repo path** in the description (Jira imports cannot attach files):
lock folders, spec links, and for console tickets the screen files under `FORGEQA/ui/screens/`. Links point at
`https://bitbucket.org/ttec-digital-ip/hos-forgeqa/src/Main/…` (repo-root paths) so they open in Bitbucket once the pack is committed and `FORGEQA/bootstrap.sh` has run.

## Option A — JSON (recommended): `FORGEQA/JIRA_IMPORT.json`

1. Jira admin → **System → External system import → JSON** (Jira Cloud: Settings → System → Import and export → External system import → JSON).
2. Upload `JIRA_IMPORT.json`. Map project **FQA** (FORGE-QA) to a new or existing Software project with that key.
3. Accept default mappings. Result:
   - 145 Stories, status *To Do*, priorities Highest/High/Medium/Low.
   - Summary prefixed with the temp id, e.g. `[P-001] Monorepo skeleton…` (search `summary ~ "P-001"` or label `temp:P-001`).
   - 382 **Blocks** links (P-001 *blocks* P-003, …) rebuilt from `blockedByTempIds`. The link type "Blocks" must exist (it is a Jira default).
   - Components = lanes: Platform, API, Worker, Skills, Voice, Connectors, Console, Install, Quality.
   - Labels: `temp:<id>`, `owner:shawn|dev-1|dev-2`, `agent:<owner>-<n>`, `size:S|M|L|XL`, `gate:G0…G8`, `lane:<area>`, `critical-path`, `borrowed`, `wave:<level>`.
4. Board filter suggestion: `project = FQA ORDER BY labels, Rank` with swimlanes by **Assignee** after you assign by the `owner:` label, or quick filters on `gate:` labels.

The JSON importer has no reliable field for epics, so lanes are Components. If you want epics, use Option B or bulk-create 9 epics and bulk-edit *Parent* by component.

## Option B — CSV: `FORGEQA/tickets/JIRA_IMPORT.csv`

1. Jira → **System → External system import → CSV** (or the project's Import issues).
2. Map columns: `Issue ID` → Issue ID · `Parent` → Parent (links each story to its lane epic `EPIC-<LANE>`) · `Issue Type` · `Summary` · `Priority` · `Status` · `Component` → Component/s · every `Labels` column → Labels · every `Blocks` column → **Link "Blocks"** (this row blocks the listed ids) · `Description` → Description (wiki markup).
3. The 9 epic rows come first so parents exist before children.

## After import

- Assign by label: `labels = owner:shawn` → Shawn, `owner:dev-1`, `owner:dev-2`.
- The source of truth stays `FORGEQA/tickets/forge-qa-tickets.json`; regenerate with `python3 FORGEQA/tools/ticket-gen/make_all.py`.
- Run order: `FORGEQA/plan/BUILD_PLAN.md` (steps), `FORGEQA/plan/CURSOR_SWIMLANE.pdf` (picture), `FORGEQA/plan/BUILD_MAP.html` (tracker).
