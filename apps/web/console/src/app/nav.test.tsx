import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { skillKeys } from "../api/skills";
import { buildNavGroups, currentNavId, VOICE_SKILL_KEY } from "./nav";
import { mountConsole, stubDashboard } from "./test/harness";

const { server, state } = setupMsw();

beforeEach(() => stubDashboard(server));

function voiceRow(projectId: string) {
  const row = state.store.skills.find((skill) => skill.projectId === projectId && skill.skillKey === VOICE_SKILL_KEY);
  if (row === undefined) throw new Error("the seed has no voice skill row");
  return row;
}

describe("navigation", () => {
  it("AC-3 hides Voice while twoway-voice-e2e is off and shows it after the skill query is invalidated", async () => {
    expect(voiceRow("p-hos").enabled).toBe(false);
    const view = await mountConsole({ token: "tok-t1-qa" });

    const nav = await screen.findByRole("navigation", { name: "Main" });
    await waitFor(() => expect(view.requests.some((r) => r.path === "/v1/skills")).toBe(true));
    await screen.findByRole("link", { name: "Library" });
    expect(within(nav).queryByRole("link", { name: "Voice" })).toBeNull();

    voiceRow("p-hos").enabled = true;
    await view.session.queryClient.invalidateQueries({ queryKey: skillKeys.all("p-hos") });

    expect(await within(nav).findByRole("link", { name: "Voice" })).toHaveAttribute("href", "/qa/voice");
    expect(view.requests.filter((r) => r.path === "/v1/skills").length).toBeGreaterThanOrEqual(2);
  });

  it("lists every screen of SCREENS.md under Work, Proof and System", async () => {
    await mountConsole({ token: "tok-t1-qa" });
    const nav = await screen.findByRole("navigation", { name: "Main" });
    for (const group of ["Work", "Proof", "System"]) {
      expect(within(nav).getByRole("group", { name: group })).toBeInTheDocument();
    }
    const labels = within(nav).getAllByRole("link").map((link) => link.textContent?.replace(/\d+ pending$/, "").trim());
    expect(labels).toEqual(
      expect.arrayContaining([
        "Dashboard", "Work queue", "Manual QA", "Tickets", "Runs", "Approvals", "Steps", "Inventory", "Library",
        "Strategies", "Skills", "Datasets", "Repo", "Memory", "Scout", "Areas & regression", "Reports", "Config",
        "Setup", "Audit",
      ]),
    );
  });

  it("shows pending counters on Approvals and Manual QA and in the header", async () => {
    await mountConsole({ token: "tok-t1-qa" });
    const nav = await screen.findByRole("navigation", { name: "Main" });
    await waitFor(() => expect(within(nav).getByRole("link", { name: /Approvals/ })).toHaveTextContent("3 pending"));
    expect(within(nav).getByRole("link", { name: /Manual QA/ })).toHaveTextContent("2 pending");
    expect(screen.getAllByRole("link", { name: /Approvals/ })).toHaveLength(2);
  });

  it("shows no badge when the counters cannot be read", async () => {
    server.resetHandlers();
    stubDashboard(server, { somethingElse: true });
    await mountConsole({ token: "tok-t1-qa" });
    const nav = await screen.findByRole("navigation", { name: "Main" });
    await screen.findByRole("button", { name: /Project\s+HOS/ });
    expect(within(nav).getByRole("link", { name: "Approvals" })).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: /Approvals/ })).toHaveLength(1);
  });

  it("marks the current screen with aria-current", async () => {
    const view = await mountConsole({ token: "tok-t1-qa", path: "/qa/queue/manual" });
    const nav = await screen.findByRole("navigation", { name: "Main" });
    expect(await within(nav).findByRole("link", { name: /Manual QA/ })).toHaveAttribute("aria-current", "page");
    expect(within(nav).getByRole("link", { name: "Work queue" })).not.toHaveAttribute("aria-current");
    expect(view.router.state.location.pathname).toBe("/qa/queue/manual");
  });
});

describe("nav model", () => {
  it("currentNavId picks the longest matching prefix and /qa only matches itself", () => {
    expect(currentNavId("/qa")).toBe("dashboard");
    expect(currentNavId("/qa/queue")).toBe("queue");
    expect(currentNavId("/qa/queue/manual/m-1")).toBe("manual");
    expect(currentNavId("/qa/runs/run-1/plan")).toBe("runs");
    expect(currentNavId("/qa/reports/")).toBe("reports");
    expect(currentNavId("/qa/nope")).toBeUndefined();
  });

  it("buildNavGroups keeps a gated item only when its skill is enabled", () => {
    const ids = (skills: string[]) =>
      buildNavGroups(new Set(skills)).flatMap((group) => group.items.map((item) => item.id));
    expect(ids([])).not.toContain("voice");
    expect(ids([VOICE_SKILL_KEY])).toContain("voice");
    expect(buildNavGroups(new Set(), { approvals: 0 }).flatMap((g) => g.items).some((i) => i.badge !== undefined)).toBe(false);
  });
});
