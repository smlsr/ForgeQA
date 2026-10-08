import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "../../app/test/harness";
import { enableVoiceSkill, installVoiceApi } from "./test/voice-api";

const { server, state } = setupMsw();

beforeEach(() => {
  stubDashboard(server);
  enableVoiceSkill(state);
});

async function open(path: string) {
  const api = installVoiceApi(server);
  const view = await mountConsole({ token: "tok-t1-admin", path });
  return { view, api };
}

describe("VoiceStudio routes catalog", () => {
  it("lists the catalog with features, languages, vendors, secret names, environments, cost class and lead-in", async () => {
    await open("/qa/voice/routes");
    const table = await screen.findByRole("table", { name: "Voice route catalog" });
    const deepl = within(table).getByRole("link", { name: "Edit route 12345-deepl" }).closest("tr") as HTMLElement;
    expect(deepl).toHaveTextContent("translation, deepl, deepgram_asr, google_tts, numbers");
    expect(deepl).toHaveTextContent("en, es");
    expect(deepl).toHaveTextContent("deepgram, google, deepl");
    expect(deepl).toHaveTextContent("ci, local");
    expect(deepl).toHaveTextContent("medium cost");
    const high = within(table).getByRole("link", { name: "Edit route 12345_assemblyaiASR_googleTTS_deepl" }).closest("tr") as HTMLElement;
    expect(high).toHaveTextContent("ASSEMBLYAI_API_KEY");
    expect(high).toHaveTextContent("high cost");
    expect(screen.getByRole("link", { name: "Routes" })).toHaveAttribute("aria-current", "page");
  });

  it("the search box filters the table and the URL keeps the text", async () => {
    const { view } = await open("/qa/voice/routes");
    await screen.findByRole("table", { name: "Voice route catalog" });
    await view.user.type(screen.getByRole("textbox", { name: "Search routes" }), "dlp");
    await waitFor(() => expect(view.router.state.location.search).toMatchObject({ q: "dlp" }));
    const table = screen.getByRole("table", { name: "Voice route catalog" });
    expect(within(table).getAllByRole("row")).toHaveLength(2);
    expect(within(table).getByRole("link", { name: "Edit route 12345-dlp" })).toBeInTheDocument();
  });

  it("Add route posts the new route with its lists, environments, cost class and lead-in", async () => {
    const { view, api } = await open("/qa/voice/routes");
    await screen.findByRole("table", { name: "Voice route catalog" });
    await view.user.click(screen.getByRole("link", { name: "Add route" }));
    const dialog = await screen.findByRole("dialog", { name: "Add route" });
    expect(view.router.state.location.search).toMatchObject({ add: true });

    await view.user.type(within(dialog).getByRole("textbox", { name: /Dest/ }), "12345-ja");
    await view.user.type(within(dialog).getByRole("textbox", { name: "Features" }), "translation, numbers");
    await view.user.type(within(dialog).getByRole("textbox", { name: "Languages" }), "ja, en");
    await view.user.type(within(dialog).getByRole("textbox", { name: "Required secrets" }), "JA_TTS_KEY");
    await view.user.click(within(dialog).getByRole("checkbox", { name: "staging" }));
    await view.user.click(within(dialog).getByRole("combobox", { name: "Cost class" }));
    await view.user.click(await screen.findByRole("option", { name: "high" }));
    await view.user.type(within(dialog).getByRole("textbox", { name: "Greeting lead-in (ms)" }), "1500");
    await view.user.click(within(dialog).getByRole("button", { name: "Add route" }));

    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Add route" })).toBeNull());
    const [post] = api.find("POST", /\/v1\/voice\/routes$/);
    expect(post?.body).toEqual({
      dest: "12345-ja",
      features: ["translation", "numbers"],
      languages: ["ja", "en"],
      vendors: [],
      requiredSecrets: ["JA_TTS_KEY"],
      enabledIn: ["ci", "local", "staging"],
      costClass: "high",
      greetingLeadInMs: 1500,
    });
    expect(await screen.findByRole("link", { name: "Edit route 12345-ja" })).toBeInTheDocument();
  });

  it("Add route refuses a dest that is not a route user", async () => {
    const { view, api } = await open("/qa/voice/routes?add=true");
    const dialog = await screen.findByRole("dialog", { name: "Add route" });
    await view.user.type(within(dialog).getByRole("textbox", { name: /Dest/ }), "sip:bad route");
    await view.user.click(within(dialog).getByRole("button", { name: "Add route" }));
    expect(await within(dialog).findByText(/Use letters, digits, dot, dash or underscore/)).toBeInTheDocument();
    expect(api.find("POST", /voice\/routes$/)).toEqual([]);
  });

  it("Edit route opens the route in a dialog from the URL and PUTs the change to its dest", async () => {
    const { view, api } = await open("/qa/voice/routes");
    await view.user.click(await screen.findByRole("link", { name: "Edit route 12345-dlp" }));
    const dialog = await screen.findByRole("dialog", { name: "Edit route 12345-dlp" });
    expect(view.router.state.location.search).toMatchObject({ edit: "12345-dlp" });
    expect(within(dialog).getByRole("textbox", { name: /Dest/ })).toBeDisabled();
    expect(within(dialog).getByRole("textbox", { name: "Features" })).toHaveValue("dlp");
    await view.user.type(within(dialog).getByRole("textbox", { name: "Features" }), ", redaction");
    await view.user.click(within(dialog).getByRole("button", { name: "Save route" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const [put] = api.find("PUT", /\/v1\/voice\/routes\/12345-dlp$/);
    expect(put?.body).toMatchObject({ dest: "12345-dlp", features: ["dlp", "redaction"], costClass: "low" });
  });

  it("a refused save keeps the dialog open with the API message", async () => {
    const { view } = await open("/qa/voice/routes?add=true");
    server.use(http.post("*/v1/voice/routes", () => HttpResponse.json({ code: "conflict", message: 'route "12345" exists; use PUT to change it' }, { status: 409 })));
    const dialog = await screen.findByRole("dialog", { name: "Add route" });
    await view.user.type(within(dialog).getByRole("textbox", { name: /Dest/ }), "12345");
    await view.user.click(within(dialog).getByRole("button", { name: "Add route" }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent('route "12345" exists; use PUT to change it');
    expect(screen.getByRole("dialog", { name: "Add route" })).toBeInTheDocument();
  });
});

describe("VoiceStudio artifact sources", () => {
  it("lists the registry with suffix, required flag and well-known paths", async () => {
    await open("/qa/voice/artifact-sources");
    const table = await screen.findByRole("table", { name: "Artifact registry" });
    const stats = within(table).getByText("STATS").closest("tr") as HTMLElement;
    expect(stats).toHaveTextContent("_stats");
    expect(stats).toHaveTextContent("yes");
    expect(stats).toHaveTextContent("2 paths");
    expect(within(stats).getByText(/sessions\[\{APP.ClientCID\}\].telephony.dtmf_count/)).toBeInTheDocument();
    expect(within(table).getByText("TRANSCRIPT").closest("tr")).toHaveTextContent("(none)");
    expect(screen.getByRole("link", { name: "Artifact sources" })).toHaveAttribute("aria-current", "page");
  });

  it("Add source posts one registry entry, with value types parsed from the paths", async () => {
    const { view, api } = await open("/qa/voice/artifact-sources");
    await screen.findByRole("table", { name: "Artifact registry" });
    await view.user.click(screen.getByRole("link", { name: "Add source" }));
    const dialog = await screen.findByRole("dialog", { name: "Add artifact source" });
    await view.user.type(within(dialog).getByRole("textbox", { name: /^Source/ }), "EMPATHY");
    await view.user.type(within(dialog).getByRole("textbox", { name: "Object suffix" }), "_empathy");
    await view.user.click(within(dialog).getByRole("checkbox", { name: /Required/ }));
    await view.user.click(within(dialog).getByRole("textbox", { name: "Well-known paths" }));
    await view.user.paste("analysis.empathy.score:int, analysis.empathy.label");
    await view.user.click(within(dialog).getByRole("button", { name: "Add source" }));

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const [post] = api.find("POST", /\/v1\/voice\/artifact-sources$/);
    expect(post?.body).toEqual({
      source: "EMPATHY",
      objectSuffix: "_empathy",
      required: true,
      fieldMap: {},
      wellKnownPaths: [{ path: "analysis.empathy.score", valueType: "int" }, { path: "analysis.empathy.label" }],
    });
    expect(await screen.findByText("EMPATHY")).toBeInTheDocument();
  });

  it("Add source refuses a source name that is not capitals and a value type that does not exist", async () => {
    const { view, api } = await open("/qa/voice/artifact-sources?add=true");
    const dialog = await screen.findByRole("dialog", { name: "Add artifact source" });
    await view.user.type(within(dialog).getByRole("textbox", { name: /^Source/ }), "empathy");
    await view.user.type(within(dialog).getByRole("textbox", { name: "Well-known paths" }), "a.b:float");
    await view.user.click(within(dialog).getByRole("button", { name: "Add source" }));
    expect(await within(dialog).findByText(/Use capitals, digits and underscore/)).toBeInTheDocument();
    expect(await within(dialog).findByText(/A value type is one of int, int32, int64, string, bool/)).toBeInTheDocument();
    expect(api.find("POST", /artifact-sources$/)).toEqual([]);
  });

  it("a source added to the registry is offered by the expectation autocomplete with no code change", async () => {
    const api = installVoiceApi(server);
    api.fixture.sources.push({ source: "EMPATHY", objectSuffix: "_empathy", required: false, wellKnownPaths: ["analysis.empathy.score"] });
    await mountConsole({ token: "tok-t1-admin", path: "/qa/voice/translation-refund-es-en" });
    await screen.findByRole("heading", { name: /Voice Scenario Studio · / });
    const user = (await import("@testing-library/user-event")).default.setup();
    await user.click(screen.getByRole("combobox", { name: "Expectation 1 source" }));
    await user.click(await screen.findByRole("option", { name: "EMPATHY" }));
    const location = screen.getByRole("combobox", { name: "Expectation 1 location" });
    const listId = location.getAttribute("list") ?? "";
    await waitFor(() => expect(Array.from(document.querySelectorAll(`datalist[id="${listId}"] option`)).map((option) => option.getAttribute("value"))).toEqual(["analysis.empathy.score"]));
  });
});
