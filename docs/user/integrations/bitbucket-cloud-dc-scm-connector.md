---
title: Connect Bitbucket to FORGE-QA
ticket: C-003
audience: user
related: [C-001]
screens: []
updated: 2026-10-07
---
# Connect Bitbucket to FORGE-QA

Connect a Bitbucket repository (Bitbucket Cloud or Bitbucket Data Center) so that FORGE-QA starts when a pull request opens or changes, posts its verdict on the pull request, and marks the commit as passed, failed or at risk. This page is for the project administrator who sets up the connector.

## Before you start

- A Bitbucket account that can read the repository, comment on pull requests and set build statuses on commits.
- Cloud: a repository access token, or an app password with the Repositories (read, write) and Pull requests (read, write) permissions. Data Center: a personal access token with project read and repository write permission.
- A webhook secret you choose (any long random string). FORGE-QA checks it on every delivery.
- Both the credential and the webhook secret are stored as secret references (`store:<name>`, `env:<VAR>`, `gcpsm:<resource>` or `vault:<path>`), never typed into the settings as plain text.

## Steps

1. Create the connector for the project. Pick the kind and fill the settings:

   | Setting | Cloud (`bitbucket`) | Data Center (`bitbucket_dc`) |
   |---|---|---|
   | Base URL | leave empty | the address of your Bitbucket, with its context path, for example `https://git.example.com/stash` |
   | Workspace / Project key | the workspace slug | the project key |
   | Repository | the repository slug | the repository slug |
   | Username | only for an app password | not used |
   | Jira key | the Jira project key, for example `HOS` | the same |
   | Webhook secret | secret reference of your webhook secret | the same |
   | Secret | secret reference of the token or app password | secret reference of the personal access token |

2. Select **Probe**. A green result shows the repository name. A red result names the HTTP status, for example `status 401` (wrong credential) or `status 404` (wrong workspace, project or repository).

3. Add the webhook in Bitbucket and point it at the webhook address of your FORGE-QA installation (your administrator has it from the install notes).
   - Cloud: Repository settings, Webhooks, Add webhook. Choose the triggers Pull request: created, updated, merged, declined and comment created, plus Repository: push. Enter your webhook secret.
   - Data Center: Repository settings, Webhooks, Create webhook. Choose Pull request: opened, source branch updated, modified, merged, declined and comment added, plus Repository: push. Enter your webhook secret.

4. Open a pull request whose branch or title contains the Jira key, such as `feature/HOS-7-add-login`. FORGE-QA reads `HOS-7` from the branch first, then the title, then the description. Keys of other Jira projects are ignored.

5. Optional, when you cannot use webhooks: leave step 3 out. FORGE-QA then polls the repository for pull requests that changed since its last visit.

6. Optional, to run the QA step from Bitbucket Pipelines: copy the step from `deploy/ci/bitbucket-pipelines-include.yml` into `bitbucket-pipelines.yml`. In the repository variables set `FORGE_QA_API_KEY` (secured) and `FORGE_QA_CLI_IMAGE`. The step runs `forge-qa ci --pr $BITBUCKET_PR_ID` on every pull request.

## What you see

| State or result | Meaning | What to do |
|---|---|---|
| Build status `forge-qa` SUCCESSFUL on the commit | The verdict is PASS. | Nothing; the status links to the run in the console. |
| Build status `forge-qa` FAILED | The verdict is FAIL. | Open the run from the status link and read the failing criteria. |
| Build status `forge-qa` STOPPED (Cloud) | The verdict is RISK: a person must decide. | Open the run and approve or reject it. |
| Build status `forge-qa` FAILED with a description starting `risk:` (Data Center) | The verdict is RISK. Data Center has no stopped state, so the commit is held like a failure. | Open the run and approve or reject it. |
| Build status `forge-qa` in progress | The run has started. | Wait for the verdict. |
| One comment with the verdict on the pull request | The latest result. FORGE-QA edits this comment on each run; it does not add another. | Do not delete it; if you do, the next run adds a new one. |
| A comment `/forge-qa rerun` that you write on a pull request | A command for FORGE-QA. Other comments are ignored. | Write the command at the start of the comment. |

## Common problems

| Problem | Fix |
|---|---|
| Probe says `status 401` or `status 403` | The credential is wrong, expired or lacks a permission. Create a new one and update the secret. |
| Probe says `status 404` | Check workspace (Cloud) or project key (Data Center), the repository slug and, on Data Center, the base URL with its context path. |
| Pull requests do not start a run | The webhook secret differs on the two sides, or the webhook is not set for the pull request events. Check the delivery log in Bitbucket: a wrong secret is refused. |
| The run starts but has no ticket | The branch, title and description have no key of the project in `Jira key`, or the setting is empty. |
| Search in the repository browser fails on Data Center | Data Center has no code search API. Set the path of a local clone of the repository in the connector settings. |
| The pipeline step stops at once | It prints which variable or pull request id is missing; set `FORGE_QA_API_KEY`, and run the step only on pull requests. |

For how the connector works inside FORGE-QA, see the technical page `docs/technical/connectors/bitbucket-cloud-dc-scm-connector.md`.
