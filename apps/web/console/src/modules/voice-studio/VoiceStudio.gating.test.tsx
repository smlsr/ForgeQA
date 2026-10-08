import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "../../app/test/harness";
import { enableVoiceSkill, installVoiceApi, scenarioRow, REFUND_TIMELINE } from "./test/voice-api";

const { server, state } = setupMsw();

beforeEach(() => stubDashboard(server));

describe("VoiceStudio gating", () => {
  it("AC-1 with twoway disabled /qa/voice shows the disabled page, no editor, no voice API call and no nav item", async () => {
    const api = installVoiceApi(server);
    const view = await mountConsole({ token: "tok-t1-qa", path: "/qa/voice" });

    const disabled = await screen.findByText("Voice testing is off for this project");
    expect(disabled.closest("[data-state='skill-disabled']")).not.toBeNull();
    expect(screen.getByRole("link", { name: "Enable the Voice skill" })).toHaveAttribute("href", "/qa/skills");
    expect(screen.queryByRole("button", { name: "New scenario" })).toBeNull();
    expect(screen.queryByRole("link", { name: "New scenario" })).toBeNull();
    expect(screen.queryByRole("toolbar", { name: "Scenario actions" })).toBeNull();

    const nav = await screen.findByRole("navigation", { name: "Main" });
    await screen.findByRole("link", { name: "Library" });
    expect(within(nav).queryByRole("link", { name: "Voice" })).toBeNull();

    await waitFor(() => expect(view.requests.some((request) => request.path === "/v1/skills")).toBe(true));
    expect(view.requests.filter((request) => request.path.startsWith("/v1/voice"))).toEqual([]);
    expect(api.voiceCalls()).toEqual([]);
  });

  it("AC-1 the editor, routes and artifact-source routes are gated the same way", async () => {
    const api = installVoiceApi(server);
    for (const path of ["/qa/voice/translation-refund-es-en", "/qa/voice/routes", "/qa/voice/artifact-sources"]) {
      const view = await mountConsole({ token: "tok-t1-qa", path });
      await screen.findByText("Voice testing is off for this project");
      expect(screen.queryByRole("heading", { name: /Voice Scenario Studio/ })).toBeNull();
      view.unmount();
    }
    expect(api.voiceCalls()).toEqual([]);
  });

  it("with twoway enabled the enable link goes away and the nav item opens the list", async () => {
    enableVoiceSkill(state);
    installVoiceApi(server);
    const view = await mountConsole({ token: "tok-t1-qa", path: "/qa" });
    const nav = await screen.findByRole("navigation", { name: "Main" });
    await view.user.click(await within(nav).findByRole("link", { name: "Voice" }));
    expect(await screen.findByRole("heading", { name: "Voice Scenario Studio" })).toBeInTheDocument();
    expect(screen.queryByText("Voice testing is off for this project")).toBeNull();
    expect(view.router.state.location.pathname).toBe("/qa/voice");
    expect(await within(nav).findByRole("link", { name: "Voice" })).toHaveAttribute("aria-current", "page");
  });
});

describe("VoiceStudio list", () => {
  it("lists scenarios with status, route with cost, languages and the last run chip", async () => {
    enableVoiceSkill(state);
    installVoiceApi(server, {
      scenarios: [
        scenarioRow(REFUND_TIMELINE, { status: "run", lastRunId: "vr-9" }),
        scenarioRow({ ...REFUND_TIMELINE, id: "dlp-1", name: "dlp-redaction", route: "12345-dlp", languages: { caller: "en-US", agent: "en-US" } }, { status: "draft" }),
        scenarioRow({ ...REFUND_TIMELINE, id: "ja-1", name: "japanese-greeting", route: "12345", languages: { caller: "ja-JP", agent: "en-US" } }, { status: "compiled" }),
      ],
    });
    await mountConsole({ token: "tok-t1-qa", path: "/qa/voice" });

    const table = await screen.findByRole("table", { name: "Voice scenarios" });
    const rows = within(table).getAllByRole("row");
    expect(rows).toHaveLength(4);
    const refund = within(table).getByRole("link", { name: "translation-refund-es-en" }).closest("tr");
    if (refund === null) throw new Error("no row");
    expect(within(refund).getByText("Run")).toBeInTheDocument();
    expect(refund).toHaveTextContent("route 12345-deepl · medium");
    expect(refund).toHaveTextContent("es-MX / en-US");
    expect(within(refund).getByRole("link", { name: "run vr-9" })).toBeInTheDocument();

    const dlp = within(table).getByRole("link", { name: "dlp-redaction" }).closest("tr");
    if (dlp === null) throw new Error("no row");
    expect(dlp).toHaveTextContent("never run");
    expect(dlp).toHaveTextContent("Draft");

    const japanese = within(table).getByRole("link", { name: "japanese-greeting" }).closest("tr");
    if (japanese === null) throw new Error("no row");
    expect(within(japanese).getByText("Needs route")).toBeInTheDocument();
  });

  it("filters by status and by search text, and keeps both in the URL", async () => {
    enableVoiceSkill(state);
    installVoiceApi(server, {
      scenarios: [
        scenarioRow(REFUND_TIMELINE, { status: "compiled" }),
        scenarioRow({ ...REFUND_TIMELINE, id: "dlp-1", name: "dlp-redaction", route: "12345-dlp", languages: { caller: "en-US", agent: "en-US" } }, { status: "draft" }),
      ],
    });
    const view = await mountConsole({ token: "tok-t1-qa", path: "/qa/voice" });
    await screen.findByRole("table", { name: "Voice scenarios" });

    await view.user.click(screen.getByRole("link", { name: "Draft" }));
    await waitFor(() => expect(view.router.state.location.search).toMatchObject({ status: "draft" }));
    const table = screen.getByRole("table", { name: "Voice scenarios" });
    expect(within(table).queryByRole("link", { name: "translation-refund-es-en" })).toBeNull();
    expect(within(table).getByRole("link", { name: "dlp-redaction" })).toBeInTheDocument();

    await view.user.click(screen.getByRole("link", { name: "All" }));
    await view.user.type(screen.getByRole("textbox", { name: "Search scenarios" }), "refund");
    await waitFor(() => expect(view.router.state.location.search).toMatchObject({ q: "refund" }));
    expect(screen.queryByRole("link", { name: "dlp-redaction" })).toBeNull();
    expect(screen.getByRole("link", { name: "translation-refund-es-en" })).toBeInTheDocument();

    await view.user.clear(screen.getByRole("textbox", { name: "Search scenarios" }));
    await view.user.type(screen.getByRole("textbox", { name: "Search scenarios" }), "nothing-like-it");
    expect(await screen.findByText("No scenario matches the filters")).toBeInTheDocument();
  });

  it("shows the empty state with a New scenario link when the project has no scenario", async () => {
    enableVoiceSkill(state);
    installVoiceApi(server, { scenarios: [] });
    const view = await mountConsole({ token: "tok-t1-qa", path: "/qa/voice" });
    expect(await screen.findByText("No voice scenarios yet")).toBeInTheDocument();
    const links = screen.getAllByRole("link", { name: "New scenario" });
    expect(links.length).toBeGreaterThan(0);
    await view.user.click(links[0] as HTMLElement);
    await waitFor(() => expect(view.router.state.location.pathname).toBe("/qa/voice/new"));
  });
});
