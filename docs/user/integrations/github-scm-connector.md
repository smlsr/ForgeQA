---
title: Connect GitHub
ticket: C-004
audience: user
related: [C-001, A-021, I-006]
screens: []
updated: 2026-10-07
---
# Connect GitHub

Connect a GitHub repository (GitHub.com or GitHub Enterprise Server) so FORGE-QA can run on its pull requests, post one updated comment per pull request and show a check named **forge-qa**.

## Before you start

- You are an admin of the FORGE-QA project and an owner of the GitHub repository or organisation.
- You have the repository owner and name, for example `ttec` and `shop`.
- Your platform team has stored the credential in the secret vault. You enter its name, never the credential itself.

## Steps

### Option A: GitHub App (recommended)

1. In GitHub, open **Settings**, **Developer settings**, **GitHub Apps** and create an App with these repository permissions: **Contents** read, **Pull requests** read and write, **Checks** read and write, **Metadata** read.
2. Under **Webhook**, set the URL your platform team gives you, choose a secret and tick **Pull request**, **Push** and **Issue comment**.
3. Generate a private key, then install the App on the repository. Note the **App ID** and the **installation ID** (the number at the end of the installation URL).
4. Ask your platform team to store the private key and the webhook secret in the vault, for example `store:github-key` and `store:github-hook`.
5. In FORGE-QA, open **Configuration**, **Connectors**, add a connector of type **GitHub** and fill in: owner, repository, **App ID**, **Installation ID**, **Secret** `store:github-key` and **Webhook secret** `store:github-hook`. For GitHub Enterprise Server, set **Base URL** to `https://your-host/api/v3`.
6. Press **Probe**. A green result shows `github owner/repo`.

### Option B: personal access token

Use this for a trial. Leave App ID and Installation ID empty, set **Secret** to the vault name of a token that can read the repository and write pull requests, and probe. A token cannot write check runs: the result shows as a commit status named **forge-qa** instead, with the same colour.

### Run on every pull request with the GitHub Action

1. Store a FORGE-QA API key as the repository secret `FORGE_QA_API_KEY`.
2. Make sure the `forge-qa` command is installed on the runner (your workflow installs it).
3. Copy the workflow from `deploy/ci/github-action/examples/github-action-usage.yml` to `.github/workflows/forge-qa.yml` and set `api-url` and `project`.

## What you see

| Where | What | Meaning |
|---|---|---|
| Pull request checks | **forge-qa** green | The run passed. |
| Pull request checks | **forge-qa** grey (neutral) | RISK: the run found something a person should accept or fix. |
| Pull request checks | **forge-qa** red | The run failed. |
| Pull request conversation | One FORGE-QA comment | It is rewritten on every run, never repeated. |
| Pull request comment from you | `/forge-qa retest` | Runs the pull request again. Other commands: `fix`, `approve-plan`, `accept-risk`. |

## Common problems

- **Probe says 401.** The key or token is wrong, or the App ID and installation ID are swapped. Check them against the App page.
- **Probe says 404.** The owner or repository name is wrong, or the App is not installed on that repository.
- **Result shows as a status, not a check.** The App lacks the **Checks** permission, or you use a token. Accept the new permission in the installation settings.
- **A comment command does nothing.** The webhook does not include **Issue comment**, or the comment is on an issue instead of a pull request. Open the App's **Advanced** tab and look at the recent deliveries.
- **Webhook deliveries fail with 401.** The webhook secret in GitHub and in the vault differ. Set both again.
- **Code search is slow.** GitHub allows few code searches per minute; FORGE-QA waits for the limit and retries.
