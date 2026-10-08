import { loadSeed } from "@forge-qa/testing/seed";
import { createApp } from "../src/app";

export const seed = loadSeed();

export function newApp() {
  return createApp();
}

export function headers(token: string, project?: string): Record<string, string> {
  return { Authorization: `Bearer ${token}`, ...(project === undefined ? {} : { "X-Forge-Project": project }) };
}
