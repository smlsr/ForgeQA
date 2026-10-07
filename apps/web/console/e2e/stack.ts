import { spawn, type ChildProcess } from "node:child_process";

export const CONSOLE_PORT = 3100;
export const API_PORT = 8787;
export const CONSOLE_URL = `http://127.0.0.1:${CONSOLE_PORT}`;
export const API_URL = `http://127.0.0.1:${API_PORT}`;

/** The two commands that make the console reachable: the local API and the Vite dev server. */
export const MOCK_API_COMMAND = ["pnpm", "--filter", "@forge-qa/mock-api", "start"] as const;
export const CONSOLE_COMMAND = ["pnpm", "exec", "vite", "--host", "127.0.0.1", "--port", String(CONSOLE_PORT), "--strictPort"] as const;
export const CONSOLE_ENV = { VITE_API_BASE_URL: API_URL } as const;

async function reachable(url: string): Promise<boolean> {
  try {
    return (await fetch(url)).ok;
  } catch {
    return false;
  }
}

async function waitFor(url: string, child: ChildProcess, timeoutMs: number): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error(`${url}: the server exited with code ${child.exitCode}`);
    if (await reachable(url)) return;
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(`${url} did not answer within ${timeoutMs} ms`);
}

export interface Stack {
  stop(): void;
}

/**
 * Starts whatever of mock-api and the console is not already running and waits until both answer.
 * A server that was already up is left running when `stop()` is called.
 */
export async function startStack(): Promise<Stack> {
  const started: ChildProcess[] = [];
  const launch = async (url: string, command: readonly string[], cwd: string, env: Record<string, string>) => {
    if (await reachable(url)) return;
    const [bin, ...args] = command;
    const child = spawn(bin ?? "pnpm", args, { cwd, env: { ...process.env, ...env }, stdio: "ignore" });
    started.push(child);
    await waitFor(url, child, 120_000);
  };
  const root = new URL("../", import.meta.url).pathname;
  const repoRoot = new URL("../../../../", import.meta.url).pathname;
  try {
    await launch(`${API_URL}/healthz`, MOCK_API_COMMAND, repoRoot, {});
    await launch(CONSOLE_URL, CONSOLE_COMMAND, root, CONSOLE_ENV);
  } catch (thrown) {
    for (const child of started) child.kill();
    throw thrown;
  }
  return {
    stop() {
      for (const child of started) child.kill();
    },
  };
}

export async function resetMockApi(): Promise<void> {
  const response = await fetch(`${API_URL}/__reset`, { method: "POST" });
  if (!response.ok) throw new Error(`mock-api reset failed: HTTP ${response.status}`);
}
