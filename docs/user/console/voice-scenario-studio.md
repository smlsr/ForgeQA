---
title: Write, compile and run voice scenarios
ticket: U-010
audience: user
related: [U-001, A-018, V-001, V-007]
screens: ["07"]
updated: 2026-10-07
---
# Write, compile and run voice scenarios

Use the Voice Scenario Studio to write a two-party phone call (a caller and an agent), check it before it costs money, run it against a test number and read the replay. It is the screen behind **Voice** in the left menu.

## Before you start

- Your project must have the **Voice** skill (`twoway-voice-e2e`) enabled. Without it the **Voice** item is missing from the menu, and opening `/qa/voice` shows **Voice testing is off for this project** with an **Enable the Voice skill** link to the Skills screen.
- You need the QA role to save, compile and run. Promoting a scenario needs an approver.

## Steps

1. Select **Voice**. The list shows each scenario with its status (**Draft**, **Compiled**, **Run**, **Promoted** or **Needs route**), its route and cost class, its languages and a chip for the last run. Use the status buttons and the search box to narrow it.

   ![The Voice Scenario Studio scenario list](../img/07-voice-studio.png)

2. Select **New scenario**, or open an existing one. Fill in the name, the acceptance criteria it proves (comma-separated, for example `AC-1, AC-2`), the caller and agent languages and the route. The route list shows the cost class of each route; filter it by feature or language.
3. Build the call on the **Timeline**. Caller turns are on the top lane and agent turns below it. Select **Add turn**, then select a turn to edit its party, language, text, voice, DTMF digits, gap, start offset and overlap. Drag a turn onto another to reorder, or use **Move earlier** and **Move later** from the keyboard.
4. Add **Expectations**: what twoway's output must contain. Choose the source (`TRANSCRIPT`, `STATS`, `QA`, `SCORE`, `APP` or one an administrator registered), type the location (suggestions come from the source's well-known paths), the operation and the expected value, and the criterion it proves. Add **Agent assertions** for word error rate, judge score or timing.
5. Select **Save**. **Validate** checks the draft without saving. **Compile** saves, builds the audio and the twoway template and lints it. A waveform preview appears when it succeeds.
6. Read the lint results. Each finding has a rule, a level, a message and a fix hint. Errors block **Run**. The most common one is `no_numeric_not_equal`: twoway has no numeric `!=`, so use `Range("min,max")` or two tests.
7. Select **Run**. A route with cost class **high** asks you to confirm first. The **Run** tab shows the stages as they finish. When the run is finished, select **Replay** to see the replay page of the call and, below it, the native and agent-side results for each acceptance criterion.
8. Select **Promote** (approvers) to open the pull request that adds the scenario to the ADDI suite. The pull request link appears above the editor.

### When no route fits

If the languages differ and no route offers `translation` in both, or you tick a feature no route has, the editor shows **No route provides …** and the status becomes **Needs route** after you save. Run is blocked. Select **Route request…**: the dialog is pre-filled with the features and languages. Name the route user you want, add a reason and select **Send request**. The request goes to the approvals inbox for the dev team.

### Routes and artifact sources

- **Routes** lists the test numbers: features, languages, vendors, the names of the secrets they need, where they are enabled, cost class and greeting lead-in. Project administrators use **Add route** and the route name link to change them.
- **Artifact sources** lists the files twoway writes next to each call. **Add source** registers a new output; its well-known paths then appear in the location suggestions.

## What you see

| State or result | Meaning | What to do |
|---|---|---|
| **Voice testing is off for this project** | The skill is not enabled. | Enable `twoway-voice-e2e` on the Skills screen. |
| **Draft** | Saved, not compiled, or changed since the last compile. | Compile. |
| **Compiled** | The template and audio are ready and lint found no error. | Run, or Promote. |
| **Run** | The scenario has run at least once. | Open Replay. |
| **Promoted** | The suite pull request is open. | Review the pull request. |
| **Needs route** | The selected route cannot serve the scenario. | Pick another route or send a route request. |
| Lint errors | The compiler found a rule violation. | Fix what the hint says, then compile again. Run stays disabled. |
| **Save and compile before running** | You changed the draft after the last compile. | Select Compile. |
| **Nothing to replay yet** | The scenario has no call result. | Run it. |
| **The server did not send per-criterion results** | The replay page loaded but the result data was not served. | Use the replay page; ask an administrator if it persists. |

## Common problems

| Problem | Fix |
|---|---|
| **Run** is disabled | Save and compile first, fix lint errors, and make sure a route serves the scenario. The line next to the buttons says which. |
| Compile says the route is unknown | The route is not in the catalog. Pick another one, or ask a project administrator to add it under **Routes**. |
| **Promote** says only an approver can promote | Ask an approver. |
| An expectation location has no suggestions | The source has no well-known paths yet. Type the path, or add them under **Artifact sources**. |
| A save is refused with `invalid_scenario` | Each issue names the field, for example `turns[2].dtmf`. Fix it and save again. |
