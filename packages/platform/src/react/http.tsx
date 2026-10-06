import { createContext, use, type ReactNode } from "react";
import type { HttpClient } from "../http";

const HttpContext = createContext<HttpClient | null>(null);

export function HttpClientProvider({ client, children }: { client: HttpClient; children: ReactNode }) {
  return <HttpContext value={client}>{children}</HttpContext>;
}

/** The HTTP client for API hooks. Throws outside `HttpClientProvider`. */
export function useHttp(): HttpClient {
  const client = use(HttpContext);
  if (client === null) throw new Error("useHttp must be used inside HttpClientProvider");
  return client;
}
