import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "../../app/test/harness";
import { enableVoiceSkill, installVoiceApi, REFUND_TIMELINE, scenarioRow, type VoiceApi } from "./test/voice-api";

const { server, state } = setupMsw();

const NOT_EQUAL_MESSAGE = 'STATS legs uses != on a numeric value — use Range("1,99") or two tests';
const LEGS_NOT_ZERO = { source: "STATS", location: "legs", op: "!=", expected: 0, acId: "AC-2" };
const WITH_NOT_EQUAL = { ...REFUND_TIMELINE, expectations: [...REFUND_TIMELINE.expectations, LEGS_NOT_ZERO] };

beforeEach(() => {
  stubDashboard(server);
  enableVoiceSkill(state);
});

async function open(api: Parameters<typeof installVoiceApi>[1], id = "translation-refund-es-en"): Promise<{ view: Awaited<ReturnType<typeof mountConsole>>; api: VoiceApi }> {
  const installed = installVoiceApi(server, api);
  const view = await mountConsole({ token: "tok-t1-qa", path: `/qa/voice/${id}` });
  await screen.findByRole("heading", { name: /Voice Scenario Studio · / });
  return { view, api: installed };
}

describe("VoiceStudio compile", () => {
  it("AC-3 a numeric != fails the compile: the lint panel names the rule with its hint and Run stays disabled", async () => {
    const { view, api } = await open({
      scenarios: [scenarioRow(WITH_NOT_EQUAL, { status: "compiled" })],
      compile: () => ({ status: 422, body: { code: "lint_failed", message: "the template has lint errors", lint: [{ level: "error", rule: "no_numeric_not_equal", message: NOT_EQUAL_MESSAGE }] } }),
    });
    expect(screen.getByRole("button", { name: "Run" })).toBeEnabled();

    await view.user.click(screen.getByRole("button", { name: "Compile" }));

    const panel = await screen.findByRole("region", { name: "Lint results" });
    const row = within(panel).getByText("no_numeric_not_equal").closest("tr");
    if (row === null) throw new Error("no lint row");
    expect(row).toHaveTextContent("error");
    expect(row).toHaveTextContent(NOT_EQUAL_MESSAGE);
    expect(row).toHaveTextContent('There is no numeric !=. Use Range("min,max") or two tests');
    expect(within(panel).getByRole("status")).toHaveTextContent("Compile: 1 error, 0 warnings. Run is blocked until the errors are fixed.");
    expect(screen.getByRole("button", { name: "Run" })).toBeDisabled();
    expect(screen.getByText("Run is blocked by lint errors.")).toBeInTheDocument();
    expect(api.find("POST", /\/compile$/)).toHaveLength(1);
    expect(api.find("PUT", /translation-refund-es-en$/)).toHaveLength(1);
  });

  it("Validate finds a numeric != locally, without a compile call, and blocks Run", async () => {
    const { view, api } = await open({ scenarios: [scenarioRow(WITH_NOT_EQUAL, { status: "compiled" })] });
    await view.user.click(screen.getByRole("button", { name: "Validate" }));
    const panel = await screen.findByRole("region", { name: "Lint results" });
    expect(within(panel).getByText("no_numeric_not_equal")).toBeInTheDocument();
    expect(within(panel).getByRole("status")).toHaveTextContent("Validate: 1 error");
    expect(screen.getByRole("button", { name: "Run" })).toBeDisabled();
    expect(api.find("POST", /compile/)).toEqual([]);
  });

  it("Validate on a clean scenario reports no findings and keeps Run available", async () => {
    const { view } = await open({});
    await view.user.click(screen.getByRole("button", { name: "Validate" }));
    expect(await screen.findByText("Validate: no lint findings.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Run" })).toBeEnabled();
  });

  it("a save the API refuses with invalid_scenario shows each issue as a lint finding and does not compile", async () => {
    const { view, api } = await open({ scenarios: [scenarioRow(WITH_NOT_EQUAL, { status: "draft" })] });
    server.use(
      http.put("*/v1/voice/scenarios/:id", () =>
        HttpResponse.json({ code: "invalid_scenario", message: "invalid scenario", issues: [{ path: "expectations[3]", message: "there is no numeric !=; use Range or two tests" }] }, { status: 422 }),
      ),
    );
    await view.user.click(screen.getByRole("button", { name: "Compile" }));
    const panel = await screen.findByRole("region", { name: "Lint results" });
    expect(within(panel).getByText("no_numeric_not_equal")).toBeInTheDocument();
    expect(within(panel).getByText(/expectations\[3\]: there is no numeric !=/)).toBeInTheDocument();
    expect(within(panel).getByRole("status")).toHaveTextContent("Save: 1 error");
    expect(api.find("POST", /compile/)).toEqual([]);
  });

  it("a clean compile shows warnings and the waveform preview and enables Run", async () => {
    const { view } = await open({
      scenarios: [scenarioRow(REFUND_TIMELINE, { status: "draft" })],
      compile: () => ({ status: 200, body: { wavKey: "k.wav", templateKey: "k.json", audioLength: 12.4, audioPackets: 620, lint: [{ level: "warning", rule: "lint", message: "turn 2 language differs from the agent language" }] } }),
    });
    expect(screen.getByRole("button", { name: "Run" })).toBeDisabled();
    expect(screen.getByText("Compile before running.")).toBeInTheDocument();

    await view.user.click(screen.getByRole("button", { name: "Compile" }));
    const panel = await screen.findByRole("region", { name: "Lint results" });
    expect(within(panel).getByRole("status")).toHaveTextContent("Compile: 0 errors, 1 warning.");
    expect(await screen.findByRole("img", { name: "Waveform preview of the compiled audio, 12.4 seconds" })).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("button", { name: "Run" })).toBeEnabled());
  });

  it("editing after a compile blocks Run until the scenario is saved and compiled again", async () => {
    const { view } = await open({});
    expect(screen.getByRole("button", { name: "Run" })).toBeEnabled();
    await view.user.click(screen.getByRole("button", { name: "Add turn" }));
    expect(screen.getByRole("button", { name: "Run" })).toBeDisabled();
    expect(screen.getByText("Save and compile before running.")).toBeInTheDocument();
  });

  it("Promote opens the suite pull request and links to it", async () => {
    const { view, api } = await open({});
    await view.user.click(screen.getByRole("button", { name: "Promote" }));
    const link = await screen.findByRole("link", { name: "Open the pull request" });
    expect(link).toHaveAttribute("href", "https://example.test/pull/42");
    expect(api.find("POST", /promote$/)).toHaveLength(1);
  });

  it("Promote is disabled until the scenario is compiled", async () => {
    await open({ scenarios: [scenarioRow(REFUND_TIMELINE, { status: "draft" })] });
    expect(screen.getByRole("button", { name: "Promote" })).toBeDisabled();
  });

  it("a promote the role may not do says so", async () => {
    const { view } = await open({});
    server.use(http.post("*/v1/voice/scenarios/:id/promote", () => HttpResponse.json({ code: "forbidden", message: "role" }, { status: 403 })));
    await view.user.click(screen.getByRole("button", { name: "Promote" }));
    expect(await screen.findByText("Only an approver can promote a scenario.")).toBeInTheDocument();
  });
});
