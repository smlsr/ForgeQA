# UI catalog vFINAL-3

See SCREENS.md for the 27 screens (17 attached frames + 10 added), FUNCTION-CATALOG.md for behaviour,
openapi/*.yaml for calls, and tickets U-001…U-015 for the build. Visual contract: FORGEQA/ui/screens-and-outputs.html,
FORGEQA/ui/console-mock.html (brand). Reference visuals from the previous iteration: FORGEQA/decks/ScreensDesign-v1.pdf,
FORGEQA/decks/Forge-QA-Agent-Walkthrough-v1.pptx.

Show-me (acceptance):
- Q1 GET /v1/runs/run-1 tok-t1-qa → fixtures/run-pass.json rendered on /qa/runs/run-1
- Q7 GET /v1/runs/run-1 tok-t1-loom → 404, console shows "not found in this project"
- Q6 /qa/queue/manual never shows run-fail-1
- Q8 logger ticket plan shows "voice: not applicable — no voice surfaces"; no playwright/twoway chips
- Voice nav hidden unless twoway-voice-e2e enabled; Manual QA and Work queue are separate inboxes
