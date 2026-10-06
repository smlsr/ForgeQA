import { setupMsw } from "@forge-qa/testing/msw";
import { screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { safeRedirect } from "./login-search";
import { mountConsole, stubDashboard } from "./test/harness";

const { server } = setupMsw();

beforeEach(() => stubDashboard(server));

describe("sign in", () => {
  it("sends a signed-out visitor from /qa to the login route and back after a bearer token is accepted", async () => {
    const view = await mountConsole({ path: "/qa/queue" });
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    expect(view.router.state.location.search).toEqual({ redirect: "/qa/queue" });

    await view.user.type(screen.getByLabelText(/Bearer token/, { selector: "input" }), "tok-t1-qa");
    await view.user.click(screen.getByRole("button", { name: "Sign in" }));

    expect(await screen.findByText("Coming soon · /qa/queue")).toBeInTheDocument();
    expect(view.router.state.location.pathname).toBe("/qa/queue");
    expect((await view.storage.read())?.token).toBe("tok-t1-qa");
  });

  it("rejects a token the API does not know, with a message and no session", async () => {
    const view = await mountConsole({ path: "/qa/login" });
    await view.user.type(await screen.findByLabelText(/Bearer token/, { selector: "input" }), "tok-nope");
    await view.user.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("That credential was not accepted.");
    expect(view.session.auth.getState().status).toBe("signed-out");
    expect(await view.storage.read()).toBeNull();
  });

  it("asks for a value before it calls the API", async () => {
    const view = await mountConsole({ path: "/qa/login" });
    await view.user.click(await screen.findByRole("button", { name: "Sign in" }));
    expect(await screen.findByText("Enter a value to continue.")).toBeInTheDocument();
    expect(view.requests).toHaveLength(0);
  });

  it("signs in with an API key", async () => {
    const view = await mountConsole({ path: "/qa/login" });
    await view.user.click(await screen.findByRole("tab", { name: "API key" }));
    await view.user.type(screen.getByLabelText(/API key/, { selector: "input" }), "tok-t1-admin");
    await view.user.click(screen.getByRole("button", { name: "Sign in with API key" }));
    await screen.findByRole("button", { name: /Project\s+HOS/ });
    expect(view.session.auth.getState().status).toBe("signed-in");
  });

  it("lists fixture tokens only when the config allows it", async () => {
    const off = await mountConsole({ path: "/qa/login" });
    await screen.findByRole("heading", { name: "Sign in" });
    expect(screen.queryByLabelText("Fixture token")).toBeNull();
    off.unmount();

    const on = await mountConsole({ path: "/qa/login", fixtureTokens: true });
    await on.user.selectOptions(await screen.findByLabelText("Fixture token"), "tok-t1-loom");
    await on.user.click(screen.getByRole("button", { name: "Sign in with fixture token" }));
    await screen.findByRole("button", { name: /Project\s+LOOM/ });
  });

  it("an expired fixture token is refused", async () => {
    const view = await mountConsole({ path: "/qa/login", fixtureTokens: true });
    await view.user.selectOptions(await screen.findByLabelText("Fixture token"), "tok-expired");
    await view.user.click(screen.getByRole("button", { name: "Sign in with fixture token" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("not accepted");
  });

  it("signing out returns to the login route and empties the cache and the stored session", async () => {
    const view = await mountConsole({ token: "tok-t1-qa" });
    await view.user.click(await screen.findByRole("button", { name: "Account" }));
    await view.user.click(await screen.findByRole("menuitem", { name: "Sign out" }));
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    await waitFor(() => expect(view.session.queryClient.getQueryCache().getAll()).toHaveLength(0));
    expect(await view.storage.read()).toBeNull();
  });

  it("an already signed-in visitor of the login route goes on to the console", async () => {
    const view = await mountConsole({ token: "tok-t1-qa", path: "/qa/login" });
    await screen.findByRole("navigation", { name: "Main" });
    expect(view.router.state.location.pathname).toBe("/qa");
  });
});

describe("safeRedirect", () => {
  it("keeps same-origin paths and refuses anything else", () => {
    expect(safeRedirect("/qa/runs/1?tab=ac")).toBe("/qa/runs/1?tab=ac");
    expect(safeRedirect(undefined)).toBe("/qa");
    expect(safeRedirect("//evil.example")).toBe("/qa");
    expect(safeRedirect("/\\evil.example")).toBe("/qa");
    expect(safeRedirect("https://evil.example")).toBe("/qa");
  });
});
