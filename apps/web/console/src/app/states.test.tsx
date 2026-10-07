import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ErrorView } from "./error-view";
import { failWith, mountConsole, stubDashboard } from "./test/harness";

const { server } = setupMsw();

beforeEach(() => stubDashboard(server));

afterEach(() => {
  vi.restoreAllMocks();
});

describe("page states", () => {
  it("AC-2 a 401 renders the login route with no uncaught exception", async () => {
    const errors: unknown[] = [];
    const onError = (event: ErrorEvent) => errors.push(event.error);
    window.addEventListener("error", onError);
    const consoleError = vi.spyOn(console, "error").mockImplementation(() => undefined);
    failWith(server, "/v1/projects", 401, "unauthorized", "token expired");

    const view = await mountConsole({ token: "tok-t1-qa", projectId: "p-hos" });

    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    await waitFor(() => expect(view.router.state.location.pathname).toBe("/qa/login"));
    expect(view.router.state.location.search).toEqual({ redirect: "/qa" });
    expect(view.session.auth.getState().status).toBe("signed-out");
    window.removeEventListener("error", onError);
    expect(errors).toEqual([]);
    expect(consoleError).not.toHaveBeenCalled();
  });

  it("AC-2 a 403 renders the Forbidden state inside the console", async () => {
    failWith(server, "/v1/projects", 403, "forbidden", "viewers cannot open this");
    await mountConsole({ token: "tok-t1-qa", projectId: "p-hos" });
    const state = await screen.findByText("Forbidden");
    expect(state.closest("[data-state='forbidden']")).not.toBeNull();
    expect(screen.getByText("Your role cannot do this.")).toBeInTheDocument();
  });

  it("AC-2 a cross-project 404 renders the not-found-in-project state", async () => {
    failWith(server, "/v1/projects", 404, "not_found", "project not found");
    await mountConsole({ token: "tok-t1-qa", projectId: "p-hos" });
    const state = await screen.findByText("Not found in this project");
    expect(state.closest("[data-state='not-found']")).not.toBeNull();
  });

  it("shows a loading skeleton before the project list arrives", async () => {
    await mountConsole({ token: "tok-t1-qa" });
    expect(await screen.findByText("Loading projects")).toBeInTheDocument();
    await screen.findByRole("button", { name: /Project\s+HOS/ });
  });

  it("shows the no-project state when the account has no project", async () => {
    server.use(http.get("*/v1/projects", () => HttpResponse.json({ items: [] })));
    await mountConsole({ token: "tok-t1-qa" });
    const state = await screen.findByText("No project yet");
    expect(state.closest("[data-state='no-project']")).not.toBeNull();
  });

  it("a server error shows the API message with Retry, and Retry asks again", async () => {
    failWith(server, "/v1/projects", 500, "internal", "database is down");
    const view = await mountConsole({ token: "tok-t1-qa", projectId: "p-hos" });
    expect(await screen.findByText("database is down", {}, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByText("internal")).toBeInTheDocument();
    const before = view.requests.filter((r) => r.path === "/v1/projects").length;
    server.resetHandlers();
    stubDashboard(server);
    await view.user.click(screen.getByRole("button", { name: "Retry" }));
    await screen.findByRole("button", { name: /Project\s+HOS/ });
    expect(view.requests.filter((r) => r.path === "/v1/projects").length).toBeGreaterThan(before);
  });
});

describe("ErrorView", () => {
  const api = (kind: string, status: number, message = "x") => ({ kind, status, message, method: "GET", path: "/v1/x" });

  it("maps 401 to a sign-in prompt, 403 to Forbidden, 404 to not-found-in-project", () => {
    const retry = vi.fn();
    const { rerender } = render(<ErrorView error={api("Unauthorized", 401)} onRetry={retry} />);
    expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute("href", "/qa/login");
    rerender(<ErrorView error={api("Forbidden", 403)} onRetry={retry} />);
    expect(screen.getByText("Forbidden")).toBeInTheDocument();
    rerender(<ErrorView error={api("NotFound", 404)} onRetry={retry} />);
    expect(screen.getByText("Not found in this project")).toBeInTheDocument();
  });

  it("keeps non-API error text out of the page and offers Retry", async () => {
    const retry = vi.fn();
    render(<ErrorView error={new Error("secret internals bearer abc")} onRetry={retry} />);
    expect(screen.queryByText(/secret internals/)).toBeNull();
    expect(screen.getByText("The page could not be shown.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(retry).toHaveBeenCalledOnce();
  });
});
