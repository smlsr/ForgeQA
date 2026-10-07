---
title: Sign in and move around the console
ticket: U-001
audience: user
related: [U-015, U-018, U-019]
screens: ["00"]
updated: 2026-10-06
---
# Sign in and move around the console

Use this page to sign in to the FORGE-QA console, pick the project you are working in and find your way around. Every screen of the console works the same way.

## Before you start

- You need a Bearer token or an API key from your administrator.
- Your account must be a member of at least one project.

## Steps

1. Open the console. If you are not signed in you land on **Sign in**.

   ![Sign in with a Bearer token, an API key or a fixture token](../img/00-shell-and-states.png)

2. Choose **Bearer token** or **API key**, paste the value and select **Sign in**. In a development build the **Fixture tokens** box also lists seeded tokens; choose one and select **Sign in with fixture token**.
3. You arrive on the page you asked for, or on the Dashboard. The left side lists the screens in three groups: **Work**, **Proof** and **System**. The current screen is highlighted.
4. Pick your project in the header: select **Project**, then the project name. Every screen now shows that project's data. The choice is remembered when you reload the page.
5. Watch the **Approvals** pill in the header and the numbers next to **Approvals** and **Manual QA**. They count what waits for a person.
6. Select **Account**, then **Sign out** when you are done.

## What you see

| State or result | Meaning | What to do |
|---|---|---|
| Skeleton rows | The page is loading. | Wait a moment. |
| Sign in page after you were working | Your session ended. | Sign in again. You return to the page you were on. |
| **Forbidden** | Your role cannot open or change this. | Ask a project administrator for access. |
| **Not found in this project** | The item is not in the selected project. It may belong to another one. | Check the project in the header and switch if needed. |
| An error message with **Retry** | The server returned an error. The text comes from the server. | Select **Retry**. If it keeps failing, give the message to your administrator. |
| **No project yet** | Your account is in no project. | Ask an administrator to add you, then reload. |
| **Coming soon · /qa/…** | The screen is listed but not available yet. | Use another screen. |
| No **Voice** item in the nav | Voice testing is off for this project. | Ask a project administrator to enable the `twoway-voice-e2e` skill on the Skills screen. |

## Common problems

| Problem | Fix |
|---|---|
| "That credential was not accepted." | Check that you pasted the whole value, without spaces. Tokens expire; ask for a new one. |
| The sign-in box says the API could not be reached | Check your connection and that the console and the API are up, then try again. |
| You switched project but a page shows old data | Reload the page. If it still shows old data, sign out and in again and report it. |
| The project you used yesterday is missing | You may have lost access. The console picks the first project you can open. |
