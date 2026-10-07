---
title: Connect GitHub
ticket: C-004
audience: user
related: [C-001, C-004, I-006]
screens: []
updated: 2026-10-07
---
# Connect GitHub

Connect a GitHub repository to FORGE-QA so that every pull request gets a `forge-qa` check with the verdict, one comment that is updated on each run, and `/forge-qa` commands you can type in a comment. This works for GitHub.com and for GitHub Enterprise Server.

## Before you start

- You are an admin of the FORGE-QA project.
- You can create a GitHub App (or a personal access token) in the organisation that owns the repository.
- The App private key or the token is stored as a named secret in the FORGE-QA secret vault. You enter the secret's name, never the key itself.

## Steps

1. In GitHub, create a GitHub App and install it on the repository. Give it these permissions: Contents (read), Pull requests (read and write), Issues (write), Checks (write), Metadata (read). Subscribe it to Pull request, Push and Issue comment events. Note the App id and the installation id, and download the private key.
2. In FORGE-QA, open **Configuration**, then **Integrations**, and add a connector of type **GitHub**.
3. Fill in **Owner** and **Repository**. For GitHub Enterprise Server also set **Base URL** to `https://your-host/api/v3`.
4. Choose **Authentication**. **App** is recommended. Enter the **App id**, the **Installation id** and the name of the secret that holds the private key. With **Token**, enter the name of the secret that holds the personal access token.
5. Enter the name of the secret that holds the webhook signing secret in **Webhook secret**. Use the same value as the **Secret** field of the GitHub App's webhook.
6. Optional: set **Ticket key project** (for example `FQA`) so that only keys of that tracker project are read from branch names, titles and descriptions.
7. Press **Probe**. FORGE-QA reads the repository with the credentials and shows the repository name and default branch, or the reason it failed.
8. Enable the connector.

To run FORGE-QA from your own pipeline, add the action to a workflow:

1. Store the FORGE-QA API key as the repository secret `FORGE_QA_API_KEY`.
2. Copy `deploy/ci/github-action/example-workflow.yml` to `.github/workflows/forge-qa.yml` and set `api-url` and `project`.
3. Open a pull request. The job waits for the verdict and fails when it is FAIL.

## What you see

| Where | What | Meaning | What to do |
|---|---|---|---|
| Pull request checks | `forge-qa` running | The run has started. | Wait. |
| Pull request checks | `forge-qa` passed | The verdict is PASS. | Nothing. |
| Pull request checks | `forge-qa` failed | The verdict is FAIL. The summary lists the failing acceptance criteria. | Fix the code, push, the check updates itself. |
| Pull request checks | `forge-qa` neutral | The verdict is RISK: something could not be proven. A neutral check does not block the merge. | Read the summary, then accept the risk or fix it. |
| Pull request commit status | `forge-qa` with the text `RISK:` | Same as neutral, shown as a commit status because the credential cannot write checks. | Give the App the Checks permission to get check runs. |
| Pull request conversation | A comment starting with the run header | The latest verdict. FORGE-QA edits this comment on every run instead of adding a new one. | Do not edit it; your edits are overwritten. |

Commands you can type as the first line of a pull request comment:

| Comment | Effect |
|---|---|
| `/forge-qa retest` | Runs the pull request again. |
| `/forge-qa fix "<text>"` | Asks FORGE-QA to fix what the text describes. |
| `/forge-qa approve-plan` | Approves the test plan. |
| `/forge-qa accept-risk AC-2 "<reason>"` | Accepts the risk of one acceptance criterion. |

Every command is answered with a comment.

## Common problems

| Problem | Fix |
|---|---|
| Probe says `http 401` | The token or key is wrong or expired. Store the new value under the same secret name and probe again. |
| Probe says `http 404` | Owner or repository is misspelled, or the App is not installed on the repository. |
| Only a commit status appears, no check | The credential cannot write checks. Use an App with the Checks permission; a personal access token cannot. |
| Commands are ignored | The webhook secret differs between GitHub and FORGE-QA, or the App is not subscribed to Issue comment events. Check **Recent deliveries** in the App's advanced settings: a 401 means the secret differs. |
| The action stops with `pr must be a pull request number` | The workflow was triggered by an event without a pull request. Run it on `pull_request`, or set the `pr` input. |
| Search finds nothing right after a push | GitHub indexes code with a delay of a few minutes. |
