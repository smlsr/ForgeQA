import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { mountConsole, stubDashboard } from "./test/harness";

const { server } = setupMsw();

beforeEach(() => stubDashboard(server));

describe("project switcher", () => {
  it("AC-1 switching to LOOM sends X-Forge-Project=p-loom, invalidates every query and survives a reload", async () => {
    const view = await mountConsole({ token: "tok-t1-admin" });

    const trigger = await screen.findByRole("button", { name: /Project\s+HOS/ });
    await waitFor(() => expect(view.requests.some((r) => r.path === "/v1/skills" && r.project === "p-hos")).toBe(true));
    expect(view.session.queryClient.getQueryCache().find({ queryKey: ["p-hos", "skills", "list"] })).toBeDefined();
    const projectListFetches = () => view.requests.filter((r) => r.path === "/v1/projects").length;
    const before = projectListFetches();
    const mark = view.requests.length;

    await view.user.click(trigger);
    await view.user.click(await screen.findByRole("menuitemradio", { name: /Loom/ }));

    await screen.findByRole("button", { name: /Project\s+LOOM/ });
    await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
    await waitFor(() =>
      expect(view.requests.slice(mark).some((r) => r.path === "/v1/skills" && r.project === "p-loom")).toBe(true),
    );
    expect(view.requests.slice(mark).every((r) => r.project === "p-loom")).toBe(true);
    expect(view.session.queryClient.getQueryCache().find({ queryKey: ["p-hos", "skills", "list"] })).toBeUndefined();
    await waitFor(() => expect(projectListFetches()).toBeGreaterThan(before));

    const stored = await view.storage.read();
    expect(stored?.projectId).toBe("p-loom");
    view.unmount();

    const reloaded = await mountConsole({ storage: view.storage });
    await screen.findByRole("button", { name: /Project\s+LOOM/ });
    await waitFor(() => expect(reloaded.requests.some((r) => r.path === "/v1/skills")).toBe(true));
    expect(reloaded.requests.filter((r) => r.path === "/v1/skills").every((r) => r.project === "p-loom")).toBe(true);
  });

  it("lists only the projects the token reaches and picks the first one when none was stored", async () => {
    const view = await mountConsole({ token: "tok-t1-loom" });
    await screen.findByRole("button", { name: /Project\s+LOOM/ });
    await view.user.click(screen.getByRole("button", { name: /Project\s+LOOM/ }));
    const menu = await screen.findByRole("menu");
    expect(within(menu).getAllByRole("menuitemradio")).toHaveLength(1);
    expect(view.requests.filter((r) => r.path === "/v1/skills").every((r) => r.project === "p-loom")).toBe(true);
  });

  it("replaces a stored project the token no longer reaches", async () => {
    const view = await mountConsole({ token: "tok-t1-qa", projectId: "p-gone" });
    await screen.findByRole("button", { name: /Project\s+HOS/ });
    expect((await view.storage.read())?.projectId).toBe("p-hos");
  });
});
