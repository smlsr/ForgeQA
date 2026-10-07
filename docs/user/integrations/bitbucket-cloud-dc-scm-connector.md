---
title: Connect Bitbucket
ticket: C-003
audience: user
related: [C-001, I-006]
screens: []
updated: 2026-10-07
---
# Connect Bitbucket

Connect Bitbucket so FORGE-QA can read your repository, run on every pull request, post its verdict as a build status and keep one comment on the pull request up to date. Both Bitbucket Cloud and Bitbucket Data Center work.

## Before you start

- You are an admin of the project in FORGE-QA.
- You can create a token for the repository in Bitbucket and a webhook for it.
- Both secrets are stored by name in the secret vault. You never type a token into the connector; you give its name.

## Steps

1. In Bitbucket, create the credential FORGE-QA will use.
   - **Cloud:** a repository access token (or an app password with repository read and write and pull request read and write).
   - **Data Center:** a personal access token with repository write and pull request write.
2. Store the credential in **Secret vault**, for example as `store:bitbucket-token`. Store a long random string as the webhook secret, for example `store:bitbucket-webhook`.
3. Open **Configuration** and go to **Connectors**. Add a connector and pick **Bitbucket** (Cloud) or **Bitbucket Data Center**.
4. Fill in the fields.
   - Cloud: **Workspace** and **Repository** slugs. If you use an app password, also enter your Bitbucket **Username**.
   - Data Center: **Base URL** of your server, **Project key** and **Repository**.
   - **Jira key**: the project key of your Jira project, for example `HOS`. FORGE-QA finds `HOS-7` in the branch name, the pull request title or its description.
   - **Secret**: `store:bitbucket-token`. **Webhook secret**: `store:bitbucket-webhook`.
5. Press **Probe**. A green result means FORGE-QA can read the repository.
6. In Bitbucket, add a webhook that points at the address shown in the connector, with the same webhook secret.
   - Cloud: repository settings, **Webhooks**, secret, then pick *Pull request: created, updated, merged, declined, comment created* and *Repository: push*.
   - Data Center: repository settings, **Webhooks**, secret, then pick *Pull request: opened, source branch updated, modified, merged, declined, deleted, comment added* and *Repository: push*.
7. Enable the connector.

If your Bitbucket cannot reach FORGE-QA, skip step 6: FORGE-QA checks for changed pull requests on a schedule instead.

## Add the check to Bitbucket Pipelines (optional)

Copy the step from `deploy/ci/bitbucket/bitbucket-pipelines-include.yml` into your `bitbucket-pipelines.yml`. Add two repository variables: `FORGE_QA_API_KEY` (mark it **Secured**) and `FORGE_QA_URL`. The pipeline then runs `forge-qa ci --pr $BITBUCKET_PR_ID` for each pull request. Your build image needs the `forge-qa` command.

## What you see

| Where | What | Meaning |
|---|---|---|
| Pull request, **Builds** | `forge-qa` | The verdict for the latest commit. |
| Pull request, comments | One FORGE-QA comment | The verdict and its summary. It is edited on every run; it is never duplicated. |
| Comment `/forge-qa rerun` | FORGE-QA receives the command | Only comments that start with `/forge-qa` are commands. |

| Verdict | Build status on Cloud | Build status on Data Center |
|---|---|---|
| Pass | Successful | Successful |
| Fail | Failed | Failed |
| Risk | Stopped | Failed, with "RISK" in the description (Data Center has no stopped state) |
| Running | In progress | In progress |

## Common problems

| Problem | Fix |
|---|---|
| **Probe** says authentication failed | The token expired or lacks repository read. Create a new one and update the secret. |
| **Probe** says repository not found | Check the workspace or project key and the repository slug. |
| Pull requests do not start a run | The webhook secret differs from the secret in the vault, or the webhook events are not selected. Redeliver from Bitbucket's webhook page and check the response. |
| The ticket is not linked | The branch, title and description have no key of the configured **Jira key**. Name the branch `feature/HOS-7-short-name`. |
| No verdict on Data Center as "stopped" | Data Center only knows successful, failed and in progress. A risk verdict shows as failed with the reason. |
| Search finds nothing on Data Center | Data Center has no code search. Ask your platform team to set a local clone for the connector. |
