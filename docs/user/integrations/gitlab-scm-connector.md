---
title: Connect GitLab
ticket: C-005
audience: user
related: [C-001, A-021, I-006]
screens: []
updated: 2026-10-07
---
# Connect GitLab

Connect a GitLab project (gitlab.com or your own server) so that FORGE-QA runs when a merge request opens or changes, reads the code, posts its verdict on the merge request, and sets a `forge-qa` status on the commit.

## Before you start

- You are an admin of the FORGE-QA project.
- You have a GitLab access token for the GitLab project: a project access token with role Developer and scopes `api`, or a personal or group access token that can reach the project. Store it as a named secret in the secret vault; you give FORGE-QA its name, never the value.
- You can add a webhook to the GitLab project (Maintainer role).
- Self-managed GitLab: you know its address, including any path prefix, for example `https://git.corp.example/gitlab`.

## Steps

1. In FORGE-QA open **Configuration**, go to **Connectors** and add a connector of kind **GitLab**.
2. Fill in:
   - **Project path**: the namespace and project as in the GitLab address, for example `platform/shop`.
   - **Base URL**: leave empty for gitlab.com, or enter your server's address.
   - **Secret**: the name of the secret that holds the access token, for example `store:gitlab-token`.
   - Optional **Advanced search**: turn on when your GitLab has advanced search. Optional **Local clone path**: a checked-out copy FORGE-QA searches when advanced search is off.
3. Press **Test connection**. A green result names the project and its default branch.
4. Turn the connector on and save.
5. In GitLab open **Settings > Webhooks** of the project and add a webhook:
   - **URL**: `<your FORGE-QA address>/intake/gitlab`.
   - **Secret token**: the value of the secret named in `QA_WEBHOOK_SECRET_REF_GITLAB`.
   - Triggers: **Merge request events**, **Push events** and **Comments**.
6. Press **Test** next to the webhook in GitLab, then **Merge request events**. GitLab shows HTTP 2xx.
7. Open a merge request whose branch name or title holds a ticket key, for example `feature/HOS-42-login`. FORGE-QA starts a run for HOS-42.

To run again from a merge request, add the comment `/forge-qa rerun`.

### Run QA from a pipeline

Instead of, or as well as, the webhook, add the QA step to the project's `.gitlab-ci.yml`:

```yaml
include:
  - project: platform/ci-templates
    file: /forge-qa/gitlab-ci-template.yml
```

In **Settings > CI/CD > Variables** set `FORGE_QA_URL` (your FORGE-QA address), `FORGE_QA_PROJECT` (the FORGE-QA project id) and `FORGE_QA_API_KEY` (an API key; mark it **Masked** and **Protected**). The job `forge-qa` runs on merge request pipelines, fails the pipeline on a FAIL verdict, and keeps `forge-qa-verdict.json` as a job artifact. Set `FORGE_QA_RISK_EXIT` to `0` if a RISK verdict should not fail the pipeline.

## What you see

| Where | What | Meaning |
|---|---|---|
| Merge request, **Activity** | One FORGE-QA comment, edited on each run | The latest verdict; it is not duplicated |
| Merge request, **Pipelines** or commit page | Status `forge-qa` | green is pass, red is fail, grey (canceled) is risk and needs a person |
| Connector page | **Test connection** result | The token and project path work |

## Common problems

| Problem | Fix |
|---|---|
| Test connection says `authentication failed` | The token is wrong, expired or lacks the `api` scope. Create a new one and update the secret. |
| Test connection says `project not found, or the token cannot see it` | Check the project path (including the group) and that the token's user or project has access. |
| The GitLab webhook test shows 401 | The **Secret token** in GitLab differs from the secret FORGE-QA holds. Paste the same value in both. |
| A merge request starts no run | The branch name and title hold no ticket key like `HOS-42`, or the project has no tracker connector. Rename the branch or add the key to the title. |
| The status stays grey | A RISK verdict ends as canceled in GitLab. Open the run in FORGE-QA and review it. |
| `forge-qa` job fails at once with `CI/CD variable ... is not set` | Add the missing variable in **Settings > CI/CD > Variables**. |
