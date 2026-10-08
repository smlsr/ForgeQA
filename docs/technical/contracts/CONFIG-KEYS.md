# CONFIG-KEYS.md — every env / config key, names only (vFINAL-3)

Precedence: CLI flag > env var > `forge-qa.yaml` (server) > DB config revision (project) >
`.forge/qa/*.yaml` in repo (when `configSync != store_only`) > built-in default.
Secrets are never values here: a key marked **secret** holds a `secret_ref` name resolved by
`pkg/lib/vault` (`store:<name>` | `env:<VAR>` | `gcpsm:<resource>` | `vault:<path>`).

## Process (env)
| key | default | scope | secret |
|---|---|---|---|
| QA_HTTP_ADDR | :8080 | qa-api | |
| QA_HEALTH_ADDR | :8081 / :8082 | worker / poller | |
| QA_CONSOLE_ADDR | :3100 | console dev | |
| DATABASE_URL | postgres://forgeqa:forgeqa@postgres:5432/forgeqa?sslmode=disable | all | yes (ref in prod) |
| QA_DB_MAX_CONNS | 20 | all | |
| DAPR_HTTP_PORT / DAPR_GRPC_PORT | 3500 / 50001 | all | |
| QA_BUS_COMPONENT | qa-bus | all | |
| QA_ENV | prod | all | |  (dev \| test \| prod; `dev` fills missing ports with fakes and enables `/v1/_debug/publish`)
| QA_OBJSTORE_KIND | s3 | all | |  (s3 \| gcs \| fs)
| QA_OBJSTORE_ENDPOINT | http://minio:9000 | all | |
| QA_OBJSTORE_BUCKET / QA_EVIDENCE_BUCKET | forge-qa-evidence | all | |
| QA_OBJSTORE_ACCESS_KEY_REF / QA_OBJSTORE_SECRET_KEY_REF | store:minio | all | yes |
| QA_OBJSTORE_FS_ROOT | /var/lib/forge-qa/evidence | fs kind | |
| QA_EVIDENCE_TTL_DAYS | 90 | all | |
| QA_VAULT_KEY_REF | env:QA_VAULT_MASTER_KEY | all | yes (AES-GCM master key) |
| QA_UNPACK_TOKEN_MODE | stub | all | |  (stub \| module \| jwks-url)
| QA_UNPACK_STUB_FILE | fixtures/data/tokens.json | dev | |
| QA_UNPACK_STUB_ADDR | :8099 | unpack-stub | |
| QA_API_KEYS_ENABLED | true | qa-api | |
| QA_CORS_ORIGINS | http://localhost:3100 | qa-api | |
| QA_RATE_LIMIT_RPS | 50 | qa-api | |
| QA_UPLOAD_MAX_MIB | 50 | qa-api | |
| QA_UPLOAD_MAX_FILES | 20 | qa-api | |
| LOG_LEVEL | info | all | |
| REDACT_PII | true | all | |
| OTEL_SERVICE_NAME / OTEL_EXPORTER_OTLP_ENDPOINT | qa-api / otel-collector:4317 | all | |
| OTEL_TRACES_ENABLED / OTEL_TRACE_MODULES | true / api,worker,poller,stages,connectors,skills | all | |
| OTEL_TRACES_SAMPLER / OTEL_TRACES_SAMPLER_ARG | parentbased_traceidratio / 0.1 | all | |
| QA_MODE | server | qa-cli | |  (server \| all \| cli)
| QA_SANDBOX_KIND | docker | worker | |  (docker \| k8s-job \| forge \| host)
| QA_SANDBOX_IMAGE_PULL_POLICY | if-not-present | worker | |
| QA_SANDBOX_EGRESS_ALLOW | (project) | worker | |
| QA_WORKER_CONCURRENCY | 2 | worker | |
| QA_RUN_BUDGET_USD_MICROS_DEFAULT | 25000000 | worker | |
| QA_MODEL_PROVIDER | bifrost | worker | |
| QA_MODEL_ENDPOINT | http://bifrost:8080 | worker | |
| QA_MODEL_API_KEY_REF | store:model | worker | yes |
| QA_MODEL_DEBUG_DUMP | (empty) | worker | |  (directory for prompt/completion dumps; honoured only when QA_ENV=dev, local disk only)
| QA_POLL_INTERVAL_SECONDS | 60 | poller | |
| QA_REPO_CACHE_DIR | $TMPDIR/forge-qa-repo-cache | worker / poller | |  (clones kept by `pkg/lib/git` `Cache`; least recently used removed above its size limit)
| QA_POLL_ENABLED | true | poller | |
| QA_WEBHOOK_SECRET_REF_JIRA / _BITBUCKET / _GITHUB / _GITLAB | store:webhook-<x> | qa-api | yes |
| QA_SLACK_WEBHOOK_REF / QA_TEAMS_WEBHOOK_REF | store:slack / store:teams | poller | yes |
| QA_SMTP_HOST / QA_SMTP_PORT / QA_SMTP_FROM | (none) / 587 / forge-qa@localhost | poller (notify) | |
| QA_SMTP_USER_REF / QA_SMTP_PASS_REF | store:… (empty user = no auth) | poller (notify) | yes |
| QA_NOTIFY_WEBHOOK_SECRET_REF | store:notify-webhook | poller (notify) | yes |
| QA_CONSOLE_BASE_URL | http://localhost:3100 | poller (notify) | |
| QA_TTS_GOOGLE_CREDS_REF / QA_TTS_DEEPGRAM_KEY_REF / QA_TTS_AZURE_KEY_REF | store:… | worker (voice) | yes |
| QA_TWOWAY_BIN | /opt/twoway/twoway | worker (voice) | |
| QA_TWOWAY_BUCKET | disk | worker (voice) | |
| QA_ALLOW_COSTLY_SKILLS | false | worker | |
| QA_SKILLS_DIR | /opt/forge-qa/skills | api, worker | |  (bundled skills folder; the images COPY skills/ there)
| QA_SKILLS_IMPORTED_DIR | /var/lib/forge-qa/skills-imported | api, worker | |  (persistent volume of imported and learned skills)
| QA_FORGE_MODE | false | all | |  (true when mounted in Forge)
| QA_FORGE_EVIDENCE_URL / QA_FORGE_SANDBOX_AGENT_URL / QA_FORGE_OPA_URL | — | forge mount | |

## Project config (`qa.yaml` ⇄ `qa_projects.settings`, schema `schemas/project-config.json`)
`configSync store_only|repo_file|both` · `writeScope.allow[] / deny[]` · `openapi[]` · `voice.paths[]`
`voice.areaLabels[]` · `pipeline.planApproval` · `pipeline.requireAcceptedSteps` ·
`phases.autoContinue.{AtoB,BtoC}` · `clarification.mode ask|assume_and_flag` · `clarification.ttlHours 72` ·
`authoring.target inline|jira_subtasks` · `authoring.maxCasesPerTicket 12` · `manualQueue.skipWhen` ·
`manualQueue.slaHours 24` · `report.commentPerPass` · `jira.stepsTarget` · `jira.planTarget` ·
`jira.componentsFromAreas` · `jira.transitions.*` · `jira.fields.*` · `skills.basePack[]` ·
`skills.costCeiling low|medium|high` · `memory.injectTokens 6000` · `memory.sync` · `scout.nightly` ·
`library.autoApproveAfterPasses 2` · `library.retireAfterFails 3` · `learning.*` · `brief.maxTokens 60000` ·
`brief.maxMinutes 10` · `budget.perRunUsd 25` · `budget.perDayUsd` · `evidence.ttlDays 90` ·
`recording.enabled` · `recording.chapters` · `datasets.defaultRows 200` · `notifications[]`.

## thresholds.yaml (⇄ `qa_config_revisions kind=thresholds`)
`coverageChangedPct 80` · `mutationScore 60` · `assertionDensityLines 12` · `retries 2` ·
`a11ySerious 0` · `spectralErrors 0` · `apiBreaking block|risk` · `zapHigh 0` · `securityHigh 0` ·
`k6` (from NFRs) · `voice.werMax 0.15` · `voice.judgeMin 4` · `acSufficiency.min 3 / mean 3.8` ·
`flakeScoreRisk 0.2` · `apiFuzzMinutes 10` · `mutationMinutesCap 10`.
