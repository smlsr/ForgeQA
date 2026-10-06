import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { chaptersVtt, junitXml, logLines, transcriptTurns } from "../../src/fixtures/evidence";
import { junitTotals, parseJunitXml, parseWebVtt } from "../../src/patterns/evidence-parsers";
import { EvidenceViewer } from "../../src/patterns/evidence-viewer";

const suites = parseJunitXml(junitXml);
const chapters = parseWebVtt(chaptersVtt);

const junitLabels = {
  status: { passed: "passed", failed: "failed", error: "error", skipped: "skipped" },
  tree: "Test results",
  summary: (totals: { tests: number; failed: number }) => `${totals.failed} failed of ${totals.tests}`,
  duration: (seconds: number) => `${seconds.toFixed(2)} s`,
};

function viewer(without: readonly ("video" | "log" | "transcript")[] = []) {
  return (
    <EvidenceViewer
      tabsLabel="Evidence"
      tabLabels={{ tests: "Tests", video: "Video", log: "Log", transcript: "Transcript" }}
      junit={{ suites, labels: junitLabels }}
      {...(without.includes("video")
        ? {}
        : {
            video: {
              src: "/evidence.webm",
              captionsSrc: "/evidence.captions.vtt",
              chapters,
              label: "Run recording",
              chaptersLabel: "Chapters",
              formatTime: (seconds: number) => `0:${String(Math.floor(seconds)).padStart(2, "0")}`,
            },
          })}
      {...(without.includes("log")
        ? {}
        : { log: { lines: logLines, firstLine: 120, highlight: [123], label: "Log excerpt", highlightLabel: "match" } })}
      {...(without.includes("transcript")
        ? {}
        : { transcript: { turns: transcriptTurns, label: "Call transcript", leftHeading: "Caller", rightHeading: "Agent" } })}
    />
  );
}

describe("AC-4 EvidenceViewer with a junit fixture and a WebVTT chapters fixture", () => {
  it("AC-4 the junit fixture has nested suites and exactly one failure", () => {
    expect(suites).toHaveLength(1);
    expect(suites[0]?.suites.map((suite) => suite.name)).toEqual(["retention/unit", "retention/api"]);
    expect(junitTotals(suites)).toEqual({ tests: 5, passed: 3, failed: 1, skipped: 1 });
  });

  it("AC-4 the tree shows nested suites and a status for every case", () => {
    render(viewer());
    const tree = screen.getByRole("list", { name: "Test results" });
    expect(within(tree).getByRole("button", { name: /^retention$/ })).toBeInTheDocument();
    expect(within(tree).getByRole("button", { name: /retention\/unit/ })).toBeInTheDocument();
    expect(within(tree).getByRole("button", { name: /retention\/api/ })).toBeInTheDocument();

    const rows = tree.querySelectorAll<HTMLElement>("li[data-status]");
    const byName = Object.fromEntries(
      Array.from(rows).map((row) => [within(row).getByText(/^TestRetention_\w+$/).textContent, row.dataset["status"]]),
    );
    expect(byName).toEqual({
      TestRetention_AC1_trims31d: "passed",
      TestRetention_AC2_override: "passed",
      TestRetention_AC3_invalid: "failed",
      TestRetention_AC4_audit: "passed",
      TestRetention_AC5_voice_only: "skipped",
    });
    expect(within(tree).getAllByText("passed")).toHaveLength(3);
    expect(within(tree).getByText("failed")).toBeInTheDocument();
    expect(within(tree).getByText("skipped")).toBeInTheDocument();
  });

  it("AC-4 the failure is expandable: its message is hidden until the case is opened", async () => {
    const user = userEvent.setup();
    render(viewer());
    const failing = screen.getByRole("button", { name: "TestRetention_AC3_invalid" });
    expect(failing).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByText("expected status 422, got 200")).not.toBeVisible();

    await user.click(failing);
    expect(failing).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByText("expected status 422, got 200")).toBeVisible();
    expect(screen.getByText(/retention_api_test\.go:88/)).toBeVisible();

    await user.click(failing);
    expect(failing).toHaveAttribute("aria-expanded", "false");
  });

  it("AC-4 passing cases have no failure disclosure", () => {
    render(viewer());
    expect(screen.queryByRole("button", { name: "TestRetention_AC1_trims31d" })).toBeNull();
    expect(screen.getByText("TestRetention_AC1_trims31d")).toBeInTheDocument();
  });

  it("AC-4 the WebVTT chapters parse into start times", () => {
    expect(chapters.map((cue) => [cue.text, cue.startSeconds])).toEqual([
      ["Sign in", 0],
      ["Change retention to 31 days", 2],
      ["Saved banner", 4],
    ]);
  });

  it("AC-4 selecting a chapter seeks the video to its start time", async () => {
    const user = userEvent.setup();
    render(viewer());
    await user.click(screen.getByRole("tab", { name: "Video" }));
    const video = screen.getByLabelText("Run recording") as HTMLVideoElement;
    expect(video.currentTime).toBe(0);

    await user.click(screen.getByRole("button", { name: /Change retention to 31 days/ }));
    expect(video.currentTime).toBe(2);
    expect(screen.getByRole("button", { name: /Change retention to 31 days/ })).toHaveAttribute("aria-current", "true");

    await user.click(screen.getByRole("button", { name: /Saved banner/ }));
    expect(video.currentTime).toBe(4);
    await user.click(screen.getByRole("button", { name: /Sign in/ }));
    expect(video.currentTime).toBe(0);
  });

  it("AC-4 the video carries a captions track", async () => {
    const user = userEvent.setup();
    render(viewer());
    await user.click(screen.getByRole("tab", { name: "Video" }));
    const video = screen.getByLabelText("Run recording");
    expect(video.querySelector('track[kind="captions"]')).not.toBeNull();
  });

  it("AC-4 the log excerpt marks the highlighted line with text, not only a background", async () => {
    const user = userEvent.setup();
    render(viewer());
    await user.click(screen.getByRole("tab", { name: "Log" }));
    const region = screen.getByRole("region", { name: "Log excerpt" });
    const marked = region.querySelector('[data-highlight="true"]');
    expect(marked?.textContent).toContain("match");
    expect(marked?.textContent).toContain("ERROR");
  });

  it("AC-4 the transcript puts the caller and the agent in two columns", async () => {
    const user = userEvent.setup();
    render(viewer());
    await user.click(screen.getByRole("tab", { name: "Transcript" }));
    const group = screen.getByRole("group", { name: "Call transcript" });
    expect(within(group).getByText("Caller", { selector: "span" })).toBeInTheDocument();
    expect(within(group).getByText("Agent", { selector: "span" })).toBeInTheDocument();
    const turns = group.querySelectorAll<HTMLElement>("li[data-side]");
    expect(Array.from(turns).map((turn) => turn.dataset["side"])).toEqual(["left", "right", "left", "right"]);
  });

  it("AC-4 only the evidence that was provided gets a tab", () => {
    render(viewer(["video", "log", "transcript"]));
    expect(screen.getAllByRole("tab")).toHaveLength(1);
    expect(screen.getByRole("tab", { name: "Tests" })).toBeInTheDocument();
  });

  it("AC-4 malformed junit XML is rejected instead of rendering an empty tree", () => {
    expect(() => parseJunitXml("<testsuites><testsuite></testsuites>")).toThrow(/malformed/);
    expect(() => parseJunitXml("<html/>")).toThrow(/unexpected root/);
  });
});
