/**
 * The documented fixture bearer tokens (fixtures/data/tokens.json). They only open the local mock API
 * and qa-api in local compose, and the sign-in page lists them only in dev.
 */
export interface FixtureToken {
  token: string;
  label: string;
}

export const FIXTURE_TOKENS: readonly FixtureToken[] = [
  { token: "tok-t1-admin", label: "tok-t1-admin · t1 · tenant_admin · all projects" },
  { token: "tok-t1-qa", label: "tok-t1-qa · t1 · qa · p-hos" },
  { token: "tok-t1-approver", label: "tok-t1-approver · t1 · approver · p-hos" },
  { token: "tok-t1-viewer", label: "tok-t1-viewer · t1 · viewer · p-hos" },
  { token: "tok-t1-loom", label: "tok-t1-loom · t1 · qa · p-loom" },
  { token: "tok-t2-qa", label: "tok-t2-qa · t2 · qa · p-other" },
  { token: "tok-expired", label: "tok-expired · expired token (expect a 401)" },
];
