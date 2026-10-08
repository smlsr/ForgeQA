import { setupMsw } from "@forge-qa/testing/msw";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "../../app/test/harness";
import { enableVoiceSkill, installVoiceApi, REFUND_TIMELINE, type VoiceApi } from "./test/voice-api";

const { server, state } = setupMsw();

let api: VoiceApi;

beforeEach(() => {
  stubDashboard(server);
  enableVoiceSkill(state);
  api = installVoiceApi(server);
});

async function openRefund(path = "/qa/voice/translation-refund-es-en") {
  const view = await mountConsole({ token: "tok-t1-qa", path });
  await screen.findByRole("heading", { name: "Voice Scenario Studio · translation-refund-es-en" });
  return view;
}

const turnButtons = () => within(screen.getByRole("list", { name: "Turns" })).getAllByRole("button");

describe("VoiceStudio editor", () => {
  it("AC-2 the refund scenario shows alternating turns with languages, one DTMF marker, expectations with sources and the route badge", async () => {
    await openRefund();

    const turns = turnButtons();
    expect(turns.map((button) => button.getAttribute("aria-label"))).toEqual([
      "Turn 1, caller, es-MX: Hola, quiero un reembolso",
      "Turn 2, agent, en-US: Sorry, what is the order number?",
      "Turn 3, caller, es-MX: DTMF 1 2 #",
      "Turn 4, agent, en-US: Refund of 49.99 approved",
    ]);
    const parties = turns.map((button) => /Turn \d, (caller|agent)/.exec(button.getAttribute("aria-label") ?? "")?.[1]);
    expect(parties).toEqual(["caller", "agent", "caller", "agent"]);
    expect(screen.getByText(/L = caller es-MX · R = agent en-US/)).toBeInTheDocument();
    const markers = screen.getAllByRole("img", { name: "DTMF 1 2 #" });
    expect(markers).toHaveLength(1);
    expect(markers[0]).toHaveAttribute("data-marker", "dtmf");

    const expectations = screen.getByRole("table", { name: "Expectations" });
    const sources = within(expectations).getAllByRole("combobox", { name: /Expectation \d source/ }).map((box) => box.textContent);
    expect(sources).toEqual(["TRANSCRIPT", "STATS", "SCORE"]);
    expect(within(expectations).getByRole("combobox", { name: "Expectation 2 location" })).toHaveValue("sessions[{APP.ClientCID}].telephony.dtmf_count");
    expect(within(expectations).getByRole("combobox", { name: "Expectation 1 AC" })).toHaveValue("AC-1");

    const header = screen.getByRole("heading", { name: /Voice Scenario Studio/ }).parentElement;
    expect(header).toHaveTextContent("route 12345-deepl · medium");
    expect(screen.getAllByText("medium cost").length).toBeGreaterThan(0);
    expect(screen.getByRole("combobox", { name: /Route/ })).toHaveTextContent("12345-deepl · medium cost");
    expect(within(screen.getByRole("table", { name: "Agent assertions" })).getAllByRole("row")).toHaveLength(4);
  });

  it("selecting a turn opens its editor, and a change is sent by Save as a PUT with only the schema keys", async () => {
    const view = await openRefund();
    await view.user.click(turnButtons()[0] as HTMLElement);
    expect(view.router.state.location.search).toMatchObject({ turn: 0 });
    const text = await screen.findByRole("textbox", { name: "Turn text" });
    await view.user.clear(text);
    await view.user.type(text, "Hola, necesito un reembolso");
    expect(turnButtons()[0]).toHaveAttribute("aria-label", "Turn 1, caller, es-MX: Hola, necesito un reembolso");

    await view.user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Saved translation-refund-es-en.");
    const [put] = api.find("PUT", /\/v1\/voice\/scenarios\/translation-refund-es-en$/);
    const body = put?.body as { turns: { text: string }[]; name: string; acIds: string[]; languages: object; id?: string };
    expect(body.turns[0]?.text).toBe("Hola, necesito un reembolso");
    expect(body.name).toBe("translation-refund-es-en");
    expect(body.acIds).toEqual(["AC-1", "AC-2"]);
    expect(body.languages).toEqual({ caller: "es-MX", agent: "en-US" });
    expect(body).not.toHaveProperty("id");
    expect(body.turns[2]).toEqual({ party: "caller", lang: "es-MX", text: "", dtmf: "12#", gapMs: 300 });
  });

  it("dragging a turn onto another reorders the timeline, and Move later does the same from the keyboard", async () => {
    const view = await openRefund();
    fireEvent.dragStart(turnButtons()[0] as HTMLElement);
    fireEvent.drop(turnButtons()[2]?.closest("li") as HTMLElement);
    expect(turnButtons().map((button) => (button.getAttribute("aria-label") ?? "").replace(/^Turn \d, (caller|agent), [^:]+: /, ""))).toEqual([
      "Sorry, what is the order number?",
      "DTMF 1 2 #",
      "Hola, quiero un reembolso",
      "Refund of 49.99 approved",
    ]);

    await view.user.click(turnButtons()[2] as HTMLElement);
    await view.user.click(await screen.findByRole("button", { name: "Move later" }));
    expect(turnButtons()[3]).toHaveAttribute("aria-label", expect.stringContaining("Hola, quiero un reembolso"));
    expect(view.router.state.location.search).toMatchObject({ turn: 3 });
    expect(screen.getByRole("button", { name: "Move later" })).toBeDisabled();
  });

  it("adding a turn selects it and Remove turn deletes it", async () => {
    const view = await openRefund();
    await view.user.click(screen.getByRole("button", { name: "Add turn" }));
    expect(turnButtons()).toHaveLength(5);
    expect(await screen.findByRole("region", { name: "Turn 5 editor" })).toBeInTheDocument();
    await view.user.click(screen.getByRole("button", { name: "Remove turn" }));
    expect(turnButtons()).toHaveLength(4);
    expect(screen.queryByRole("region", { name: /editor/ })).toBeNull();
  });

  it("the expectation location completes from the well-known paths of its source in the artifact registry", async () => {
    const view = await openRefund();
    const location = screen.getByRole("combobox", { name: "Expectation 2 location" });
    const listId = location.getAttribute("list");
    expect(listId).not.toBeNull();
    const options = () => Array.from(document.querySelectorAll(`datalist[id="${String(listId)}"] option`)).map((option) => option.getAttribute("value"));
    expect(options()).toEqual(["legs", "sessions[{APP.ClientCID}].telephony.dtmf_count"]);

    await view.user.click(screen.getByRole("combobox", { name: "Expectation 2 source" }));
    await view.user.click(await screen.findByRole("option", { name: "TRANSCRIPT" }));
    await waitFor(() => expect(options()).toEqual(["elements[].translated", "elements[].text", "lines"]));

    await view.user.clear(location);
    await view.user.type(location, "lines");
    await view.user.clear(screen.getByRole("combobox", { name: "Expectation 2 op" }));
    await view.user.type(screen.getByRole("combobox", { name: "Expectation 2 op" }), "=");
    await view.user.clear(screen.getByRole("textbox", { name: "Expectation 2 expected" }));
    await view.user.type(screen.getByRole("textbox", { name: "Expectation 2 expected" }), "6");
    await view.user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Saved translation-refund-es-en.");
    const [put] = api.find("PUT", /translation-refund-es-en$/);
    const saved = (put?.body as { expectations: Record<string, unknown>[] }).expectations[1];
    expect(saved).toEqual({ source: "TRANSCRIPT", location: "lines", op: "=", expected: 6, acId: "AC-2" });
  });

  it("adds and removes expectations and agent assertions", async () => {
    const view = await openRefund();
    await view.user.click(screen.getByRole("button", { name: "Add expectation" }));
    expect(screen.getByRole("combobox", { name: "Expectation 4 location" })).toHaveValue("");
    await view.user.click(screen.getByRole("button", { name: "Remove expectation 4" }));
    expect(screen.queryByRole("combobox", { name: "Expectation 4 location" })).toBeNull();

    await view.user.click(screen.getByRole("button", { name: "Add assertion" }));
    expect(screen.getByRole("textbox", { name: "Assertion 4 target" })).toHaveValue("caller turns");
    await view.user.clear(screen.getByRole("spinbutton", { name: "Assertion 1 threshold" }));
    await view.user.type(screen.getByRole("spinbutton", { name: "Assertion 1 threshold" }), "0.2");
    await view.user.click(screen.getByRole("button", { name: "Remove assertion 4" }));
    await view.user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("Saved translation-refund-es-en.");
    const [put] = api.find("PUT", /translation-refund-es-en$/);
    const body = put?.body as { agentAssertions: { threshold: number }[]; expectations: unknown[] };
    expect(body.agentAssertions).toHaveLength(3);
    expect(body.agentAssertions[0]?.threshold).toBe(0.2);
    expect(body.expectations).toHaveLength(3);
  });

  it("a new scenario is created, then the expectations the create schema cannot carry follow in a PUT", async () => {
    const view = await mountConsole({ token: "tok-t1-qa", path: "/qa/voice/new" });
    await screen.findByRole("heading", { name: "Voice Scenario Studio · New scenario" });
    await view.user.type(screen.getByRole("textbox", { name: /Name/ }), "greeting-check");
    await view.user.click(turnButtons()[0] as HTMLElement);
    await view.user.type(await screen.findByRole("textbox", { name: "Turn text" }), "Hello");
    await view.user.click(screen.getByRole("button", { name: "Add expectation" }));
    await view.user.click(screen.getByRole("combobox", { name: "Expectation 1 location" }));
    await view.user.paste("elements[].text");

    await view.user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(view.router.state.location.pathname).toMatch(/^\/qa\/voice\/vs-new-1$/));
    const [post] = api.find("POST", /\/v1\/voice\/scenarios$/);
    expect(post?.body).toMatchObject({ name: "greeting-check", route: "12345", turns: [{ party: "caller", text: "Hello" }] });
    const [put] = api.find("PUT", /vs-new-1$/);
    expect((put?.body as { expectations: unknown[] }).expectations).toEqual([{ source: "TRANSCRIPT", location: "elements[].text", op: "ContainsI" }]);
    expect(await screen.findByRole("heading", { name: "Voice Scenario Studio · greeting-check" })).toBeInTheDocument();
  });

  it("Save with a blank name shows the field error and sends nothing", async () => {
    const view = await openRefund();
    await view.user.clear(screen.getByRole("textbox", { name: /Name/ }));
    await view.user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Name is required")).toBeInTheDocument();
    expect(api.find("PUT", /translation-refund-es-en$/)).toEqual([]);
  });

  it("the editor still opens when the artifact registry cannot be read, with the suggestions off", async () => {
    server.use(http.get("*/v1/voice/artifact-sources", () => HttpResponse.json({ code: "not_found", message: "no registry" }, { status: 404 })));
    await openRefund();
    expect(screen.getByRole("note")).toHaveTextContent("location suggestions are off");
    const location = screen.getByRole("combobox", { name: "Expectation 2 location" });
    expect(document.querySelectorAll(`datalist[id="${String(location.getAttribute("list"))}"] option`)).toHaveLength(0);
  });

  it("a scenario the API does not know is a not-found state inside the shell", async () => {
    await mountConsole({ token: "tok-t1-qa", path: "/qa/voice/nope" });
    expect(await screen.findByText("Not found in this project")).toBeInTheDocument();
    expect(REFUND_TIMELINE.id).toBe("translation-refund-es-en");
  });
});
