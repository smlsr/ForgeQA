import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "../../app/test/harness";
import { enableVoiceSkill, installVoiceApi, REFUND_TIMELINE, REPLAY_HTML, scenarioRow } from "./test/voice-api";

const { server, state } = setupMsw();

beforeEach(() => {
  stubDashboard(server);
  enableVoiceSkill(state);
});

async function open(options: Parameters<typeof installVoiceApi>[1] = {}, path = "/qa/voice/translation-refund-es-en") {
  const api = installVoiceApi(server, options);
  const view = await mountConsole({ token: "tok-t1-qa", path });
  await screen.findByRole("heading", { name: /Voice Scenario Studio · / });
  return { view, api };
}

describe("VoiceStudio replay", () => {
  it("AC-4 after a run reaches finished, Replay loads the replay HTML in an iframe and the JSON viewer shows native and agent results per AC", async () => {
    const { view, api } = await open();
    await view.user.click(screen.getByRole("button", { name: "Run" }));
    const progress = await screen.findByRole("region", { name: "Run progress" });
    await waitFor(() => expect(within(progress).getByRole("status")).toHaveTextContent("finished: pass"));

    await view.user.click(screen.getByRole("button", { name: "Replay" }));

    const frame = (await screen.findByTitle("Replay of translation-refund-es-en")) as HTMLIFrameElement;
    expect(frame.tagName).toBe("IFRAME");
    expect(frame.getAttribute("srcdoc")).toBe(REPLAY_HTML);
    expect(frame.getAttribute("sandbox")).toBe("");
    expect(api.find("GET", /replay$/).some((call) => call.accept?.includes("text/html") === true)).toBe(true);

    const verdicts = await screen.findByRole("list", { name: "Verdicts" });
    expect(within(verdicts).getByText("AC-1 pass")).toBeInTheDocument();
    expect(within(verdicts).getByText("AC-2 fail")).toBeInTheDocument();
    const viewer = await screen.findByRole("list", { name: "Replay results" });
    for (const text of ["AC-1", "AC-2", "native", "agent", "dtmf-count", "transcript-refund", "wer", "caller turns"]) {
      expect(within(viewer).getAllByText(new RegExp(text)).length).toBeGreaterThan(0);
    }
    expect(within(viewer).getByText('"fail"', { exact: false })).toBeInTheDocument();
    expect(view.router.state.location.search).toMatchObject({ panel: "replay" });
  });

  it("a scenario with a last run opens on the replay, and ?panel=replay is shareable", async () => {
    await open({ scenarios: [scenarioRow(REFUND_TIMELINE, { status: "run", lastRunId: "vr-0" })] });
    expect(await screen.findByTitle("Replay of translation-refund-es-en")).toBeInTheDocument();
    expect(await screen.findByRole("list", { name: "Replay results" })).toBeInTheDocument();
  });

  it("when the server sends only the HTML page the iframe still loads and the viewer explains the missing data", async () => {
    await open({ scenarios: [scenarioRow(REFUND_TIMELINE, { status: "run", lastRunId: "vr-0" })], replayJson: false });
    expect(await screen.findByTitle("Replay of translation-refund-es-en")).toBeInTheDocument();
    expect(await screen.findByText("The server did not send per-criterion results for this replay yet.")).toBeInTheDocument();
  });

  it("Replay is disabled for a scenario that never ran", async () => {
    await open();
    expect(screen.getByRole("button", { name: "Replay" })).toBeDisabled();
  });

  it("opening ?panel=replay for a scenario without a call shows the nothing-to-replay state", async () => {
    installVoiceApi(server, { scenarios: [scenarioRow(REFUND_TIMELINE, { status: "compiled", lastRunId: "vr-0" })] });
    server.use(http.get("*/v1/voice/scenarios/:id/replay", () => HttpResponse.json({ code: "no_result", message: "no result" }, { status: 404 })));
    await mountConsole({ token: "tok-t1-qa", path: "/qa/voice/translation-refund-es-en?panel=replay" });
    expect(await screen.findByText("Nothing to replay yet")).toBeInTheDocument();
  });
});
