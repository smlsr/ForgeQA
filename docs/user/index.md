---
title: FORGE-QA user documentation
ticket: P-019
audience: user
related: [P-001]
screens: []
updated: 2026-10-06
---
# FORGE-QA user documentation

How to use FORGE-QA. The same pages are shown in the console under Help.

## What FORGE-QA does for you

FORGE-QA turns a ticket or a pull request into evidence and a verdict. It checks that the ticket has Why, What and Acceptance criteria, writes English test steps, runs the checks that fit the change, and keeps the results in one place. A FAIL never reaches a human reviewer as "looks good".

### If you are a QA lead

- See every run, its verdict and its evidence in the console.
- Review only the runs that need a person. The manual queue never holds a FAIL.
- Set up projects, connectors and regression plans once, and let schedules run them.
- Read the monthly report for the work and cost per project.

### If you are a developer

- Open a pull request or a Jira ticket and get a check on it with the verdict and a link to the evidence.
- Run the same checks from your terminal with the `forge-qa` command line.
- Read the step-by-step results of a failed run, with the logs and recordings that show what happened.
- Ask for a test step to be reworked in plain English and accept it back to Jira.

## How this source is organised

The user source is the folder `docs/user/` in the repository. A page is a task you can finish: what it is for, what you need first, numbered steps in the words on the screen, what each result means and the common problems.

| Folder | Holds |
|---|---|
| `console/` | Pages for each console screen, with screenshots. |
| `cli/` | The `forge-qa` command line. |
| `install/` | Installing and upgrading. |
| `integrations/` | Jira, Bitbucket, GitHub and GitLab. |
| `skills/` and `voice/` | Skills, and the voice testing tools. |
| `img/` | Console screenshots taken from the running console. |
| `getting-started/`, `concepts/`, `guides/` | Overview material that spans features. |

The navigation is built from the folder tree and the page titles, so a new page appears as soon as it is added.
