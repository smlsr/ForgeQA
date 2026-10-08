import { loadSeed } from "@forge-qa/testing/seed";

/** How docs:shots reaches one screen: a concrete URL on the fixture data, and who is signed in. */
export interface ShotRoute {
  url: string;
  /** Fixture bearer token the page starts signed in with; null shoots the signed-out page. */
  token: string | null;
  /** Skills turned on in the fixture project before the shot, for screens a skill gates. */
  enableSkills?: string[];
}

const TOKEN = "tok-t1-admin";

/**
 * One URL per screen id of FORGEQA/ui/screens/screens.json, built from the fixture ids of
 * @forge-qa/testing (run-pass.json, the manual queue, the seeded tickets). A route no ticket has built yet
 * is skipped by docs:shots with a notice, so a page ticket only has to land its route to be shot.
 */
export function shotRoutes(): Record<string, ShotRoute> {
  const run = String(loadSeed().runPass["id"]);
  const signedIn = (url: string, extra: Partial<ShotRoute> = {}): ShotRoute => ({ url, token: TOKEN, ...extra });
  return {
    "00": { url: "/qa/login", token: null },
    "01": signedIn("/qa"),
    "02": signedIn("/qa/queue"),
    "02b": signedIn("/qa/queue/manual"),
    "02c": signedIn("/qa/queue/manual/mq-1"),
    "03a": signedIn("/qa/tickets/new"),
    "03": signedIn("/qa/tickets/HOS-4"),
    "04": signedIn(`/qa/runs/${run}`),
    "05": signedIn(`/qa/runs/${run}/plan`),
    "06": signedIn("/qa/inventory"),
    "07": signedIn("/qa/voice", { enableSkills: ["twoway-voice-e2e"] }),
    "08": signedIn("/qa/repo"),
    "09": signedIn("/qa/reports"),
    "09b": signedIn("/qa/reports/monthly"),
    "09c": signedIn("/qa/reports/changelog"),
    "10": signedIn("/qa/setup"),
    "11": signedIn("/qa/config"),
    "12": signedIn(`/qa/runs/${run}/outputs/jira`),
    "13": signedIn(`/qa/runs/${run}/outputs/pr`),
    "14": signedIn(`/qa/runs/${run}/outputs/bundle`),
    "16": signedIn("/qa/strategies"),
    "17": signedIn("/qa/library"),
    "18": signedIn("/qa/skills"),
    "19": signedIn("/qa/memory"),
    "20": signedIn("/qa/scout"),
    "21": signedIn("/qa/areas"),
    "22": signedIn("/qa/approvals"),
    "23": signedIn("/qa/steps"),
    "24": signedIn("/qa/datasets"),
    "25": signedIn("/qa/audit"),
    "26": signedIn("/qa/clarifications"),
    "27": signedIn("/qa/admin/tenants"),
  };
}
