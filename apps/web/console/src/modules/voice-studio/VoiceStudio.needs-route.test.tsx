import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "../../app/test/harness";
import { enableVoiceSkill, installVoiceApi, REFUND_TIMELINE, scenarioRow } from "./test/voice-api";

const { server, state } = setupMsw();

const ENGLISH = {
  ...REFUND_TIMELINE,
  id: "english-greeting",
  name: "english-greeting",
  route: "12345",
  languages: { caller: "en-US", agent: "en-US" },
  turns: [{ party: "caller", lang: "en-US", text: "Hello" }],
  expectations: [],
  agentAssertions: [],
};

beforeEach(() => {
  stubDashboard(server);
  enableVoiceSkill(state);
});

async function open(timeline: Record<string, unknown> = ENGLISH) {
  const api = installVoiceApi(server, { scenarios: [scenarioRow(timeline, { status: "draft" })] });
  const view = await mountConsole({ token: "tok-t1-qa", path: `/qa/voice/${String(timeline["id"])}` });
  await screen.findByRole("heading", { name: /Voice Scenario Studio · / });
  return { view, api };
}

const header = () => screen.getByRole("heading", { name: /Voice Scenario Studio/ }).parentElement as HTMLElement;

describe("VoiceStudio route request", () => {
  it("AC-5 saving a scenario no route can serve sets needs_route, and the Route request dialog pre-fills features and languages and posts them", async () => {
    const { view, api } = await open();
    expect(within(header()).getByText("Draft")).toBeInTheDocument();
    expect(screen.queryByRole("alert", { name: "" })).toBeNull();
    expect(document.querySelector("[data-state='needs-route']")).toBeNull();

    const caller = screen.getByRole("textbox", { name: "Caller language" });
    await view.user.clear(caller);
    await view.user.type(caller, "ja-JP");
    const alert = await screen.findByText(/No route provides features translation in ja, en/);
    expect(alert.closest("[data-state='needs-route']")).not.toBeNull();
    expect(within(header()).getByText("Draft")).toBeInTheDocument();

    await view.user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Saved english-greeting.");
    await waitFor(() => expect(within(header()).getByText("Needs route")).toBeInTheDocument());
    expect(screen.getByRole("button", { name: "Run" })).toBeDisabled();
    expect(screen.getByText("Run is blocked: no route serves this scenario.")).toBeInTheDocument();

    await view.user.click(within(alert.closest("[data-state='needs-route']") as HTMLElement).getByRole("button", { name: "Route request…" }));
    const dialog = await screen.findByRole("dialog", { name: "Route request" });
    expect(within(dialog).getByRole("textbox", { name: /Route user/ })).toHaveValue("english-greeting");
    expect(within(dialog).getByRole("textbox", { name: "Features" })).toHaveValue("translation");
    expect(within(dialog).getByRole("textbox", { name: "Languages" })).toHaveValue("ja, en");

    await view.user.type(within(dialog).getByRole("textbox", { name: "Reason" }), "Japanese greeting AC");
    await view.user.click(within(dialog).getByRole("button", { name: "Send request" }));

    expect(await within(dialog).findByText(/Route request sent \(rr-1\)/)).toBeInTheDocument();
    const [post] = api.find("POST", /\/v1\/voice\/route-requests$/);
    expect(post?.body).toEqual({ dest: "english-greeting", features: ["translation"], flags: [], languages: ["ja", "en"], reason: "Japanese greeting AC" });
    await view.user.click(within(dialog).getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Route request" })).toBeNull());
  });

  it("ticking a feature no route offers raises the same alert and the dialog lists that feature", async () => {
    const { view, api } = await open();
    await view.user.click(screen.getByRole("checkbox", { name: "numbers" }));
    const alert = await screen.findByText(/No route provides features numbers/);
    expect(alert).toBeInTheDocument();
    await view.user.click(within(alert.closest("[data-state='needs-route']") as HTMLElement).getByRole("button", { name: "Route request…" }));
    const dialog = await screen.findByRole("dialog", { name: "Route request" });
    expect(within(dialog).getByRole("textbox", { name: "Features" })).toHaveValue("numbers");
    await view.user.click(within(dialog).getByRole("button", { name: "Send request" }));
    await within(dialog).findByText(/Route request sent/);
    expect((api.find("POST", /route-requests$/)[0]?.body as { features: string[] }).features).toEqual(["numbers"]);
  });

  it("the dialog needs a route user and at least one feature, flag or language", async () => {
    const { view, api } = await open();
    await view.user.click(screen.getAllByRole("button", { name: "Route request…" })[0] as HTMLElement);
    const dialog = await screen.findByRole("dialog", { name: "Route request" });
    await view.user.clear(within(dialog).getByRole("textbox", { name: /Route user/ }));
    await view.user.clear(within(dialog).getByRole("textbox", { name: "Languages" }));
    await view.user.click(within(dialog).getByRole("button", { name: "Send request" }));
    expect(await within(dialog).findByText("Name the route user the dev team should add")).toBeInTheDocument();
    expect(await within(dialog).findByText("List at least one feature, flag or language")).toBeInTheDocument();
    expect(api.find("POST", /route-requests$/)).toEqual([]);
  });

  it("a scenario whose languages and features a route covers is not flagged", async () => {
    await open(REFUND_TIMELINE);
    expect(document.querySelector("[data-state='needs-route']")).toBeNull();
    expect(within(header()).getByText("Draft")).toBeInTheDocument();
  });

  it("the route picker filters by feature and language and keeps the current route", async () => {
    const { view } = await open(REFUND_TIMELINE);
    await view.user.click(screen.getByRole("combobox", { name: "Filter routes by feature" }));
    await view.user.click(await screen.findByRole("option", { name: "dlp" }));
    await view.user.click(screen.getByRole("combobox", { name: /^Route/ }));
    const options = (await screen.findAllByRole("option")).map((option) => option.textContent);
    expect(options).toEqual(expect.arrayContaining(["12345-dlp · low cost", "12345-deepl · medium cost"]));
    expect(options).not.toContain("12345 · low cost");
    expect(options).not.toContain("12345_assemblyaiASR_googleTTS_deepl · high cost");
  });
});
