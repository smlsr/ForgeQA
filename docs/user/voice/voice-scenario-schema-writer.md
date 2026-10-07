---
title: Voice scenarios the agent writes for you
ticket: V-001
audience: user
related: [V-005]
screens: []
updated: 2026-10-06
---
# Voice scenarios the agent writes for you

When a ticket needs a phone call to be tested, FORGE-QA writes one voice scenario for each voice test case. A scenario is the script of the call: who speaks, in which language, and what must be true afterwards. You review it before it is turned into audio and run.

## Before you start

- The ticket has voice test steps (steps proved by the voice skill).
- The project has a voice route catalog. Ask the platform team if you cannot see routes.

## Steps

1. Open the test steps of the ticket and check the voice cases. Write each step in English. Name the languages of the call in the criteria, for example "Spanish caller, English agent".
2. Write expected results the way a person would say them: "agent says the refund amount 49.99". Put the amount in digits.
3. Run the plan. The agent writes one scenario per voice case and saves it as a draft.
4. Open the scenario. Check the turns: the caller and the agent take turns, each in the right language. Check that every expectation names the criterion it proves.
5. Check the route. The route reason says which features and languages it offers, for example translation and Spanish.
6. If the scenario is marked **needs_route**, read the route request. Send it to the dev team, or change the criteria if the feature is not needed.

## What you see

| State or result | Meaning | What to do |
|---|---|---|
| draft | The scenario has a route and is ready to be compiled | Review it, then continue the run |
| needs_route | No route offers every feature and language the case needs | Send the route request to the dev team; the scenario is not compiled |
| Warning: the same party speaks twice | Two caller or two agent turns in a row | Fine for a long answer; otherwise ask for a rewrite |
| Error: turns[2].startMs | An overlapping turn has no start time | Give the turn a start time, or remove the overlap |
| Error: turns[1].dtmf | A DTMF string has a character that is not 0-9, A-D, * or # | Fix the digits |
| Transcript check with several spellings | The agent accepts any of them, for example `49.99`, `forty-nine ninety-nine` and `49,99`, because speech recognition varies | Nothing; this is on purpose |

## Common problems

| Problem | Fix |
|---|---|
| The scenario has the wrong route | Name the features in the criteria (translation, numbers, glossary, DLP); the route is chosen from them |
| Only a high-cost route fits | Ask an approver to allow costly routes, or choose a cheaper stack |
| The agent could not write a scenario | The error names the field that was wrong; correct the steps and run again |
