export type JunitStatus = "passed" | "failed" | "error" | "skipped";

export interface JunitFailure {
  message: string;
  type: string;
  /** Stack trace or assertion output. */
  text: string;
}

export interface JunitCase {
  id: string;
  name: string;
  classname: string;
  timeSeconds: number;
  status: JunitStatus;
  failure?: JunitFailure;
}

export interface JunitSuite {
  id: string;
  name: string;
  timeSeconds: number;
  suites: JunitSuite[];
  cases: JunitCase[];
}

export interface JunitTotals {
  tests: number;
  passed: number;
  failed: number;
  skipped: number;
}

function number(value: string | null): number {
  const parsed = Number.parseFloat(value ?? "");
  return Number.isFinite(parsed) ? parsed : 0;
}

function child(element: Element, tag: string): Element | undefined {
  return Array.from(element.children).find((node) => node.tagName === tag);
}

function parseCase(element: Element, id: string): JunitCase {
  const failureElement = child(element, "failure") ?? child(element, "error");
  const status: JunitStatus = child(element, "failure")
    ? "failed"
    : child(element, "error")
      ? "error"
      : child(element, "skipped")
        ? "skipped"
        : "passed";
  const result: JunitCase = {
    id,
    name: element.getAttribute("name") ?? "",
    classname: element.getAttribute("classname") ?? "",
    timeSeconds: number(element.getAttribute("time")),
    status,
  };
  if (failureElement) {
    result.failure = {
      message: failureElement.getAttribute("message") ?? "",
      type: failureElement.getAttribute("type") ?? "",
      text: failureElement.textContent?.trim() ?? "",
    };
  }
  return result;
}

function parseSuite(element: Element, id: string): JunitSuite {
  const suites: JunitSuite[] = [];
  const cases: JunitCase[] = [];
  Array.from(element.children).forEach((node, index) => {
    if (node.tagName === "testsuite") suites.push(parseSuite(node, `${id}.${index}`));
    if (node.tagName === "testcase") cases.push(parseCase(node, `${id}.${index}`));
  });
  return { id, name: element.getAttribute("name") ?? "", timeSeconds: number(element.getAttribute("time")), suites, cases };
}

/** Parses JUnit XML (`<testsuites>` or a single `<testsuite>`, suites nested to any depth). Throws on malformed XML. */
export function parseJunitXml(xml: string): JunitSuite[] {
  const document = new DOMParser().parseFromString(xml, "application/xml");
  if (document.getElementsByTagName("parsererror").length > 0) throw new Error("junit: malformed XML");
  const root = document.documentElement;
  if (root.tagName === "testsuite") return [parseSuite(root, "s0")];
  if (root.tagName !== "testsuites") throw new Error(`junit: unexpected root <${root.tagName}>`);
  return Array.from(root.children)
    .filter((node) => node.tagName === "testsuite")
    .map((node, index) => parseSuite(node, `s${index}`));
}

export function junitTotals(suites: readonly JunitSuite[]): JunitTotals {
  const totals: JunitTotals = { tests: 0, passed: 0, failed: 0, skipped: 0 };
  for (const suite of suites) {
    const inner = junitTotals(suite.suites);
    totals.tests += inner.tests;
    totals.passed += inner.passed;
    totals.failed += inner.failed;
    totals.skipped += inner.skipped;
    for (const testCase of suite.cases) {
      totals.tests += 1;
      if (testCase.status === "passed") totals.passed += 1;
      else if (testCase.status === "skipped") totals.skipped += 1;
      else totals.failed += 1;
    }
  }
  return totals;
}

export interface VttCue {
  id: string;
  startSeconds: number;
  endSeconds: number;
  text: string;
}

const TIMESTAMP = /^(?:(\d+):)?(\d{2}):(\d{2})[.,](\d{3})$/;

function timestamp(value: string): number | undefined {
  const match = TIMESTAMP.exec(value.trim());
  if (!match) return undefined;
  const [, hours, minutes, seconds, millis] = match;
  return Number(hours ?? 0) * 3600 + Number(minutes) * 60 + Number(seconds) + Number(millis) / 1000;
}

/** Parses WebVTT cues (chapters, captions). Cues with an unreadable timing line are skipped. */
export function parseWebVtt(source: string): VttCue[] {
  const blocks = source.replace(/\r\n?/g, "\n").split(/\n{2,}/);
  const cues: VttCue[] = [];
  for (const block of blocks) {
    const lines = block.split("\n").filter((line) => line.length > 0);
    const timingIndex = lines.findIndex((line) => line.includes("-->"));
    if (timingIndex < 0) continue;
    const [from, to] = (lines[timingIndex] ?? "").split("-->");
    const start = timestamp(from ?? "");
    const end = timestamp((to ?? "").trim().split(/\s+/)[0] ?? "");
    if (start === undefined || end === undefined) continue;
    cues.push({
      id: timingIndex > 0 ? (lines[0] ?? "") : String(cues.length + 1),
      startSeconds: start,
      endSeconds: end,
      text: lines.slice(timingIndex + 1).join("\n"),
    });
  }
  return cues;
}
