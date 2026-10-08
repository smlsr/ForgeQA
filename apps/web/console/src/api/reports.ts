import {
  getReportsChangelogResponse,
  getReportsLedgerResponse,
  getReportsMonthlyResponse,
} from "@forge-qa/contracts/reports";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Query,
  type Scope,
  seg,
  useScope,
  withCursor,
} from "./dashboard";

export const reportsKeys = {
  all: (project: string) => [project, "reports"] as const,
  ledger: (project: string, filter: Query = {}) => [project, "reports", "ledger", filter] as const,
  monthly: (project: string, filter: Query = {}) => [project, "reports", "monthly", filter] as const,
  changelog: (project: string, filter: Query = {}) => [project, "reports", "changelog", filter] as const,
};

const ReportLedgerPage = withCursor(getReportsLedgerResponse);

/** URL path of a report export (`table` names the table). The answer is a file, so pages link to it. */
export const reportExportPath = (table: string) => `/v1/reports/export?table=${seg(table)}`;

export const reportsQueries = {
  ledger: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, reportsKeys.ledger(scope.project, filter), {
      path: "/v1/reports/ledger",
      schema: ReportLedgerPage,
      query: { ...filter },
    }),
  monthly: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, reportsKeys.monthly(scope.project, filter), {
      path: "/v1/reports/monthly",
      schema: getReportsMonthlyResponse,
      query: { ...filter },
    }),
  changelog: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, reportsKeys.changelog(scope.project, filter), {
      path: "/v1/reports/changelog",
      schema: getReportsChangelogResponse,
      query: { ...filter },
    }),
};

/** Cost ledger rows. Also feeds the trends chart. */
export const useReportLedger = (filter?: Query) => useQuery(reportsQueries.ledger(useScope(), filter));
/** Monthly roll-up. Filter: month (YYYY-MM). */
export const useMonthlyReport = (filter?: Query) => useQuery(reportsQueries.monthly(useScope(), filter));
/** Weekly changelog. Filters: week, audience. */
export const useChangelog = (filter?: Query) => useQuery(reportsQueries.changelog(useScope(), filter));
