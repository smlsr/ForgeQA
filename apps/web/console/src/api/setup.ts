import {
  getSetupStateResponse,
  postSetupScanResponse,
  postSetupVerifyResponse,
} from "@forge-qa/contracts/setup";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Json,
  type Scope,
  useApiMutation,
  useScope,
} from "./dashboard";

export const setupKeys = {
  all: (project: string) => [project, "setup"] as const,
  state: (project: string) => [project, "setup", "state"] as const,
};

export const setupQueries = {
  state: (scope: Scope) =>
    getQuery(scope, setupKeys.state(scope.project), { path: "/v1/setup/state", schema: getSetupStateResponse }),
};

/** Which setup steps are done. */
export const useSetupState = () => useQuery(setupQueries.state(useScope()));

/** Checks one setup step against the real system. */
export const useVerifySetup = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/setup/verify",
    body: (vars: Json) => vars,
    response: postSetupVerifyResponse,
    invalidate: (project) => [setupKeys.all(project)],
  });

/** Scans the repository for what setup can fill in. */
export const useScanSetup = () =>
  useApiMutation<void, typeof postSetupScanResponse>({
    method: "POST",
    path: () => "/v1/setup/scan",
    response: postSetupScanResponse,
    idempotent: true,
    invalidate: (project) => [setupKeys.all(project)],
  });
