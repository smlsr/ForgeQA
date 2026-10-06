# Manual QA — evidence and verdicts

Humans do more than Accept/Reject on an automated green run.

## Two entries

1. **After agent pass/risk** — item already on `qa_manual_queue`. Reviewer plays evidence, **adds files**, marks ACs, decides.
2. **Manual-only session** — no skill run required. `POST /v1/queue/manual/start` `{ticketRef}` creates `qa_runs.mode=manual_only`, copies ACs into `qa_manual_ac_results` status=`untested`, queue state=`in_review`. Used when the proof is a person.

Agent **FAIL still never auto-enqueues**. A human on an in-review item **may** mark overall `fail` (that is a human fail, not an agent sneak-in).

## Decisions

Per AC (`qa_manual_ac_results.status`):

`untested | pass | fail | risk | blocked | na`

Overall (`qa_manual_reviews.overall` + queue `state`):

| overall | queue state | effect |
|---|---|---|
| pass | accepted | Jira `qa:pass` |
| fail | rejected | kick engineering, `qa:fail` |
| accept_risk | accepted | `qa:risk` |
| request_test_fix | test_fix | back to worker `mode=test_fix` |

Cannot submit overall pass while any required AC is `untested` or `fail`.

## Evidence files

`POST /v1/queue/manual/{id}/evidence` `multipart/form-data`:

- `file` required
- `kind` screenshot | video | log | note | other
- `acId` optional
- `caption` optional ≤ 500

Stored in object store  
`qa/{tenant}/{project}/{ticket}/manual/{reviewId}/{evidenceId}/{filename}`  
Index `qa_manual_evidence` (sha256, bytes, content_type). **Never** store bytes in Postgres.

Limits: 50 MiB/file, 20 files/review. Types: png jpeg webp mp4 webm txt log json zip. No credentials in notes.

`GET /v1/queue/manual/{id}/evidence/{evidenceId}` 302 or stream.  
`DELETE` same — approver or uploader, 409 if review already accepted.

## Roles

- `approver` or `qa`: start manual-only, attach, mark ACs, submit overall
- `viewer`: read only
- `tok-t1-approver` fixtures cover write; `tok-t1-viewer` 403 on POST
