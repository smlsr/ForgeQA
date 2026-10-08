import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { VOICE_SKILL_KEY } from "./nav";
import { mountConsole, stubDashboard } from "./test/harness";

const { server, state } = setupMsw();

beforeEach(() => stubDashboard(server));

describe("routes without a page yet", () => {
  it("AC-4 clicking Voice opens the studio page inside the shell, not 'Coming soon · /qa/voice'", async () => {
    const voice = state.store.skills.find((skill) => skill.projectId === "p-hos" && skill.skillKey === VOICE_SKILL_KEY);
    if (voice === undefined) throw new Error("the seed has no voice skill row");
    voice.enabled = true;
    const view = await mountConsole({ token: "tok-t1-qa" });

    const nav = await screen.findByRole("navigation", { name: "Main" });
    await view.user.click(await within(nav).findByRole("link", { name: "Voice" }));

    const heading = await screen.findByRole("heading", { name: "Voice Scenario Studio" });
    expect(screen.queryByText("Coming soon · /qa/voice")).toBeNull();
    expect(view.router.state.location.pathname).toBe("/qa/voice");
    expect(screen.getByRole("navigation", { name: "Main" })).toBeInTheDocument();
    expect(screen.getByRole("main")).toContainElement(heading);
    expect(screen.getByRole("button", { name: /Project\s+HOS/ })).toBeInTheDocument();
  });

  it("every nav screen without a page lands on Coming soon with the shell around it", async () => {
    const view = await mountConsole({ token: "tok-t1-qa" });
    const nav = await screen.findByRole("navigation", { name: "Main" });
    await view.user.click(await within(nav).findByRole("link", { name: "Work queue" }));
    expect(await screen.findByText("Coming soon · /qa/queue")).toBeInTheDocument();
    await view.user.click(within(nav).getByRole("link", { name: "Config" }));
    expect(await screen.findByText("Coming soon · /qa/config")).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Main" })).toBeInTheDocument();
  });

  it("/qa itself shows Coming soon until the dashboard page exists", async () => {
    await mountConsole({ token: "tok-t1-qa", path: "/qa" });
    expect(await screen.findByText("Coming soon · /qa")).toBeInTheDocument();
  });

  it("a path outside /qa shows Coming soon without the shell", async () => {
    await mountConsole({ token: "tok-t1-qa", path: "/elsewhere" });
    expect(await screen.findByText("Coming soon · /elsewhere")).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Main" })).toBeNull();
  });

  it("/ goes to /qa", async () => {
    const view = await mountConsole({ token: "tok-t1-qa", path: "/" });
    await screen.findByRole("navigation", { name: "Main" });
    await waitFor(() => expect(view.router.state.location.pathname).toBe("/qa"));
  });
});
