---
title: Connect GitLab
ticket: C-005
audience: user
related: [C-001, C-005]
screens: []
updated: 2026-10-07
---
# Connect GitLab

Connect a GitLab project (gitlab.com or your own server) so FORGE-QA can read the code, follow merge requests, mark a commit with the QA result and keep one QA note up to date on each merge request.

## Before you start

- You are an admin of the FORGE-QA project.
- You can create an access token in GitLab: a personal, project or group access token with the `api` scope. For a project that FORGE-QA only reads, `read_api` is enough, but then the result cannot be written back.
- You can add a webhook to the GitLab project (Maintainer role).
- The token is stored as a named secret in the secret vault. You give the name, never the token.

## Steps

1. Open **Configuration**, go to **Connectors** and add a connector of kind **GitLab**.
2. Enter the **Project path**, for example `acme/app` or `acme/team/app`. A numeric project id also works.
3. For a self-managed server, enter the **Base URL**, for example `https://git.example.com` (or `https://example.com/gitlab` when GitLab sits below a path). Leave it empty for gitlab.com.
4. In **Secret**, enter the name of the secret that holds the access token, for example `store:gitlab-token`.
5. To receive events, create a second secret with a long random value, for example `store:gitlab-hook`, and enter its name in **Webhook secret**.
6. Save, then press **Probe**. A green result names the project it reached.
7. In GitLab, open the project, **Settings > Webhooks**, and add the FORGE-QA webhook URL that your platform team gives you. Paste the random value into **Secret token**. Tick **Merge request events**, **Push events** and **Comments**.
8. Optional, for pipelines: add the GitLab job from the CI section below.

## What you see

| Where | What | Meaning |
|---|---|---|
| Merge request, a note starting with a hidden marker | QA verdict | FORGE-QA writes one note per merge request and edits it on every run, so the page never fills with copies. |
| Commit, **Pipelines / External** | Status `forge-qa` | Green is a pass, red is a fail, grey (canceled) is a risk or an error. The link opens the run in the console. |
| Merge request opened or pushed to | A run starts | The webhook told FORGE-QA about the new commit. The ticket is taken from the branch name or the title (for example `feature/FQA-12-login`). |
| A comment `/forge-qa run` | A run starts on demand | Anything after `run` is passed on, for example `/forge-qa run --strategy smoke`. |

## Run QA from a GitLab pipeline

Include the template in `.gitlab-ci.yml`:

```yaml
include:
  - project: acme/forge-qa-ci
    file: /deploy/ci/gitlab/gitlab-ci-template.yml
```

Set these CI/CD variables on the project (mark the key as masked and protected): `FORGE_QA_URL` (the address of FORGE-QA), `FORGE_QA_API_KEY` and `FORGE_QA_PROJECT`. The `forge-qa` job runs on merge request pipelines, waits for the verdict and keeps `forge-qa-verdict.json` as a job artifact. A fail or a run that is still waiting for a person fails the job; a risk turns it orange but does not block the merge request.

## Common problems

| Problem | Fix |
|---|---|
| **Probe** says "token rejected" | The token expired, was revoked, or lacks the `api` scope. Create a new one and update the secret. |
| **Probe** says "project not found" | Check the project path (case matters) and that the token's user or project can see it. |
| Webhook shows a 4xx in GitLab | The **Secret token** in GitLab differs from the value of the **Webhook secret**. Make them the same. |
| No run starts for a merge request | The branch name and title hold no ticket key like `ABC-123`. Add one, or comment `/forge-qa run`. |
| The QA status is missing on a commit | The token cannot write: it needs `api`, and Developer role or higher on the project. |
| Search finds nothing | Either turn on **Advanced search** (only if your GitLab has it) or set a **Clone directory** that holds a checkout of the default branch. |
| The self-managed server uses a private certificate | Ask your platform team to add the certificate authority to the FORGE-QA host. |
