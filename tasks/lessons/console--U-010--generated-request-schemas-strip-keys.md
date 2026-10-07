---
area: console
ticket: U-010
trigger: re-plan
severity: medium
status: new
seen-before: []
date: 2026-10-07
---
# A generated request schema made of empty objects strips every key before the body is sent

**Pattern.** `postVoiceScenariosBody` declares `expectations`, `agentAssertions` and `audio` as `zod.object({})`. Zod removes the keys a schema does not name, and `useApiMutation({ request })` sends the parsed value, so a scenario created through `useCreateVoiceScenario` arrived at the API with every expectation reduced to `{}`. The shared mock hid it: its create handler does not read those fields. The same happens to any other `zod.any()` or `zod.object({})` part of a generated body.

**Rule.** Before relying on a generated `*Body` for a create, parse a realistic body with it and compare the output with the input. When keys disappear, send the typed part with the create and the rest in an update that has no `request` schema (`useUpdateVoiceScenario`), and record the OpenAPI gap so the owner of `api/openapi` can name the fields. Validate with the schema, but never send its output for open-ended parts.

**Check.** A test that saves a new scenario with one expectation and asserts the `PUT` body holds `{source, location, op}` (`VoiceStudio.editor.test.tsx`, "a new scenario is created, then the expectations the create schema cannot carry follow in a PUT").
