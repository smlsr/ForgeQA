---
title: Get notified in Slack, Teams or email
ticket: C-008
audience: user
related: [A-021, C-008]
screens: []
updated: 2026-10-07
---
# Get notified in Slack, Teams or email

FORGE-QA can post a short message when a run finishes, a ticket is kicked back, a manual QA item needs a decision, someone has to answer a question or approve something, or a budget stops a run. Use this page to choose where those messages go and to check that they arrive.

## Before you start

- You are an admin of the project.
- You have a webhook URL for the place you want messages in: a Slack incoming webhook, a Teams incoming webhook, or a URL of your own system. For email, you have the addresses and your platform team has set the mail server.
- The URL is stored as a named secret in the secret vault. You never type the URL into a notification; you give its name.

## Steps

1. Open **Configuration** and go to **Notifications**.
2. Add a notification. Pick the channel (**Slack**, **Teams**, **Email** or **Webhook**).
3. Pick the event it should react to. Add one notification per event and channel.
4. In **Target**, enter the name of the secret that holds the destination, for example `store:qa-slack`. For email the secret holds the recipients, separated by commas.
5. Leave **Enabled** on and save.
6. Press **Send test**. A message marked **[Test]** arrives in the destination. If it does not, the console shows why.

## What you see

| Message | Meaning | What to do |
|---|---|---|
| QA run finished | A run ended. It shows the ticket, the result (PASS, RISK or FAIL) and the pass number. | Open the run from the button. |
| QA run kicked back | A ticket was sent back to its author. It shows the reason and what is missing. | Ask the author to fix the ticket. |
| Item added to the manual QA queue / Manual QA decision recorded / Manual QA SLA breached | A manual item is waiting, was decided, or is late. | Open the queue and decide. |
| Clarification requested | The agent needs answers about a ticket. | Answer in the console. |
| Approval requested / Approval decided | Something needs your approval, or was approved or rejected. | Open Approvals. |
| Strategy proposed | The learner suggests a change to a strategy. | Review it in Strategies. |
| Scout finished | A scout run has proposals. | Open Scout. |
| Run stopped at its budget | A run reached its spending limit and stopped. | Raise the budget or review the run. |
| Notifications dropped (rate limit) | More than 60 messages in a minute went to a project; the extra ones were not sent. | Open the console for the full list. |

Messages carry only the facts above and a link. They never contain ticket text, prompts or secrets, and tokens and email addresses are masked.

A **Webhook** notification posts JSON and signs it. The header `X-Forge-QA-Signature` holds the hex HMAC-SHA256 of the request body, using the secret your platform team set for webhooks. Check it before you trust the request.

## Common problems

| Problem | Fix |
|---|---|
| **Send test** fails with a status 404 or 410 | The webhook was deleted or rotated. Create a new one and update the secret. |
| Nothing arrives and **Send test** also succeeds | The notification is not subscribed to that event, or it is disabled. Check the event and **Enabled**. |
| Email fails | Ask your platform team to check the mail server settings and that the recipients are valid addresses. |
| The target is not found | The secret name is wrong. Add the secret in **Secret vault** first. |
| Messages stop for a minute during a burst | The limit is 60 per minute per project. One summary message follows. |
