import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "../../app/test/harness";
import { enableVoiceSkill, installVoiceApi, REFUND_TIMELINE, scenarioRow } from "./test/voice-api";

const { server, state } = setupMsw();

beforeEach(() => {
  stubDashboard(server);
  enableVoiceSkill(state);
});

async function open(options: Parameters<typeof installVoiceApi>[1] = {}) {
  const api = installVoiceApi(server, options);
  const view = await mountConsole({ token: "tok-t1-qa", path: "/qa/voice/translation-refund-es-en" });
  await screen.findByRole("heading", { name: /Voice Scenario Studio · / });
  return { view, api };
}

describe("VoiceStudio run progress", () => {
  it("Run posts to /run and follows the run over SSE until it is finished", async () => {
    const { view, api } = await open();
    await view.user.click(screen.getByRole("button", { name: "Run" }));

    const panel = await screen.findByRole("region", { name: "Run progress" });
    expect(api.find("POST", /\/run$/)).toHaveLength(1);
    expect(view.router.state.location.search).toMatchObject({ panel: "run" });
    expect(screen.getByRole("tab", { name: "Run" })).toHaveAttribute("aria-selected", "true");

    await waitFor(() => expect(within(panel).getByRole("status")).toHaveTextContent("Run vr-1 finished: pass."));
    expect(panel).toHaveAttribute("data-state", "run-finished");
    const stages = within(panel).getByRole("list", { name: "Stages" });
    expect(within(stages).getByText("S10 ok")).toBeInTheDocument();
    expect(api.calls.some((call) => call.path === "/v1/runs/vr-1/events")).toBe(true);
  });

  it("a failed run is announced with its overall result", async () => {
    const { view } = await open({ runOverall: "fail" });
    await view.user.click(screen.getByRole("button", { name: "Run" }));
    const panel = await screen.findByRole("region", { name: "Run progress" });
    await waitFor(() => expect(within(panel).getByRole("status")).toHaveTextContent("Run vr-1 finished: fail."));
  });

  it("a high-cost route asks for confirmation first and starts nothing on Cancel", async () => {
    const { view, api } = await open({ scenarios: [scenarioRow({ ...REFUND_TIMELINE, route: "12345_assemblyaiASR_googleTTS_deepl" }, { status: "compiled" })] });
    expect(screen.getAllByText("high cost").length).toBeGreaterThan(0);
    await view.user.click(screen.getByRole("button", { name: "Run" }));
    const dialog = await screen.findByRole("dialog", { name: "Run on a high-cost route?" });
    expect(within(dialog).getByText("Run on a high-cost route?")).toBeInTheDocument();
    await view.user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Run on a high-cost route?" })).toBeNull());
    expect(api.find("POST", /\/run$/)).toEqual([]);

    await view.user.click(screen.getByRole("button", { name: "Run" }));
    await view.user.click(within(await screen.findByRole("dialog", { name: "Run on a high-cost route?" })).getByRole("button", { name: "Run anyway" }));
    await screen.findByRole("region", { name: "Run progress" });
    expect(api.find("POST", /\/run$/)).toHaveLength(1);
  });

  it("a medium-cost route runs without a confirmation", async () => {
    const { view } = await open();
    await view.user.click(screen.getByRole("button", { name: "Run" }));
    expect(screen.queryByRole("dialog", { name: "Run on a high-cost route?" })).toBeNull();
    await screen.findByRole("region", { name: "Run progress" });
  });

  it("the Run tab says so when no run was started in this session", async () => {
    const { view } = await open({ scenarios: [scenarioRow(REFUND_TIMELINE, { status: "run", lastRunId: "vr-0" })] });
    expect(view.router.state.location.search).toEqual({});
    expect(await screen.findByRole("tab", { name: "Replay" })).toHaveAttribute("aria-selected", "true");
    await view.user.click(screen.getByRole("tab", { name: "Run" }));
    expect(await screen.findByText("No run started in this session. Compile, then Run.")).toBeInTheDocument();
  });
});
