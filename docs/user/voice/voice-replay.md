---
title: Read a voice call replay
ticket: V-007
audience: user
related: [P-018, A-018]
screens: []
updated: 2026-10-06
---
# Read a voice call replay

Use the replay to listen to a test call and see what each side said, what was translated, what twoway checked itself and what the agent measured. It is attached to the run as evidence, shown in the console and summarised in the Jira comment.

## Before you start

- The run used a voice scenario and has finished.
- You can open the run's evidence (the replay link in the Jira comment or in the console).

## Steps

1. Open the replay. The header names the scenario, the route and the call ids. The banner shows the overall result and the classification, and one chip per acceptance criterion shows pass, fail or risk.
2. Press play on **Input WAV** to hear what the test sent, or on **twoway recording (-out)** to hear what the call recorded. Use **Caller (L)** or **Agent (R)** under a player to hear one side only, and **Both** to hear both again.
3. Watch the **Timeline**. The top lane is the caller and the bottom lane is the agent. A dashed orange region is an overlap, where both sides spoke at once. A pink marker is a DTMF key press. The black line follows the player.
4. Click a bar on the timeline or a row in the **Transcript** to jump both players to that turn.
5. Read the **Transcript**. Caller turns are in the left column and agent turns in the right column. Each turn shows the scripted text, what the speech recognition heard (ASR), the translation, the word error rate (WER) and any quality flags.
6. Read **twoway native**. Each row is one check twoway ran: its name, where it looked, the expected value, the value it had (`Have`) and the result.
7. Read **Agent assertions**. These are the checks the agent ran on the same call: word error rate, timing and similar, each with its threshold and the measured value.
8. Read the **STATS**, **QA** and **SCORE** panels for latencies, dead air and the scores with the reason for each. Use **Raw artifacts** to download the original files.

## What you see

| State or result | Meaning | What to do |
|---|---|---|
| Overall `pass` | Every criterion passed and every artifact arrived | Nothing |
| Overall `fail`, classification `product` | A check failed while all artifacts were present | Read the failed rows in **twoway native** and **Agent assertions**; the Jira comment lists them with their criterion |
| Overall `risk`, classification `environment` | An artifact did not arrive, so the call could not be judged | Fix the route or the environment and run again; do not treat it as a product bug |
| Panel says `not produced — enable qa_scoring on route <dest>` | The route did not write that output | Ask the voice team to enable `qa_scoring` on that route |
| Criterion `risk` | No test proved it, or a test was skipped | Add or fix the test, then run again |
| `Audio not produced for this run.` | The recording was not stored | Check the run's evidence list |

## Common problems

| Problem | Fix |
|---|---|
| The **Caller (L)** and **Agent (R)** buttons give no sound | The storage bucket must allow cross-origin reads from the console; ask your administrator. **Both** still plays |
| A player will not start | The signed link expired; reload the run and open the replay again |
| A word error rate shows `n/a` | The turn has no scripted or recognised text, for example a DTMF-only turn |
