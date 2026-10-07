import { useEffect, useRef, useState, type ReactNode } from "react";
import { cn } from "../lib/cn";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../primitives/tabs";
import type { Status } from "../tokens/tokens";
import {
  junitTotals,
  type JunitCase,
  type JunitStatus,
  type JunitSuite,
  type VttCue,
} from "./evidence-parsers";
import { StatusChip } from "./status-chip";

const junitToStatus: Record<JunitStatus, Status> = {
  passed: "pass",
  failed: "fail",
  error: "fail",
  skipped: "untested",
};

export interface JunitTreeLabels {
  /** Visible name of each result, for example { passed: "passed", failed: "failed", error: "error", skipped: "skipped" }. */
  status: Record<JunitStatus, string>;
  /** Accessible name of the whole tree. */
  tree: string;
  /** Summary line, for example (totals) => `${totals.failed} failed of ${totals.tests}`. */
  summary: (totals: { tests: number; passed: number; failed: number; skipped: number }) => string;
  /** Formats a duration in seconds. */
  duration: (seconds: number) => string;
}

function CaseRow({ testCase, labels }: { testCase: JunitCase; labels: JunitTreeLabels }) {
  const [open, setOpen] = useState(false);
  const detailId = `fqa-junit-${testCase.id}-detail`;
  const status = (
    <StatusChip status={junitToStatus[testCase.status]} label={labels.status[testCase.status]} variant="solid" />
  );
  return (
    <li data-status={testCase.status} className="py-0.5">
      <div className="flex items-center gap-2">
        {status}
        {testCase.failure ? (
          <button
            type="button"
            aria-expanded={open}
            aria-controls={detailId}
            onClick={() => setOpen((value) => !value)}
            className="rounded-sm text-left text-[13px] underline decoration-dotted underline-offset-2"
          >
            {testCase.name}
          </button>
        ) : (
          <span className="text-[13px]">{testCase.name}</span>
        )}
        <span className="ml-auto font-mono text-[11px] text-muted-foreground">{labels.duration(testCase.timeSeconds)}</span>
      </div>
      {testCase.failure ? (
        <div id={detailId} hidden={!open} className="ml-2 mt-1 border-l-2 border-fail bg-fail-soft px-2.5 py-1.5">
          <p className="text-xs font-semibold text-fail">{testCase.failure.message}</p>
          <pre className="mt-1 overflow-auto font-mono text-[11.5px] whitespace-pre-wrap">{testCase.failure.text}</pre>
        </div>
      ) : null}
    </li>
  );
}

function SuiteNode({ suite, labels }: { suite: JunitSuite; labels: JunitTreeLabels }) {
  const [open, setOpen] = useState(true);
  const groupId = `fqa-junit-${suite.id}-group`;
  const totals = junitTotals([suite]);
  return (
    <li data-suite={suite.name}>
      <div className="flex items-center gap-2 py-0.5">
        <button
          type="button"
          aria-expanded={open}
          aria-controls={groupId}
          onClick={() => setOpen((value) => !value)}
          className="flex items-center gap-1.5 rounded-sm text-[13px] font-semibold"
        >
          <svg
            aria-hidden="true"
            viewBox="0 0 12 12"
            className={cn("size-3 transition-transform", open && "rotate-90")}
            fill="none"
            stroke="currentColor"
            strokeWidth="1.5"
          >
            <path d="M4.5 2.5L8 6l-3.5 3.5" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
          {suite.name}
        </button>
        <span className="text-xs text-muted-foreground">{labels.summary(totals)}</span>
        <span className="ml-auto font-mono text-[11px] text-muted-foreground">{labels.duration(suite.timeSeconds)}</span>
      </div>
      <ul id={groupId} hidden={!open} className="ml-4 list-none border-l border-border pl-3">
        {suite.suites.map((inner) => (
          <SuiteNode key={inner.id} suite={inner} labels={labels} />
        ))}
        {suite.cases.map((testCase) => (
          <CaseRow key={testCase.id} testCase={testCase} labels={labels} />
        ))}
      </ul>
    </li>
  );
}

export interface JunitTreeProps {
  suites: JunitSuite[];
  labels: JunitTreeLabels;
}

/** JUnit results as nested suites. A failing case is a disclosure: its message and output open on demand. */
export function JunitTree({ suites, labels }: JunitTreeProps) {
  return (
    <ul aria-label={labels.tree} className="list-none">
      {suites.map((suite) => (
        <SuiteNode key={suite.id} suite={suite} labels={labels} />
      ))}
    </ul>
  );
}

export interface VideoChaptersProps {
  src: string;
  /** Captions track. Provide one for every recording that has speech or on-screen narration. */
  captionsSrc?: string;
  captionsLang?: string;
  captionsLabel?: string;
  chapters: VttCue[];
  /** Accessible name of the video. */
  label: string;
  /** Accessible name of the chapter list. */
  chaptersLabel: string;
  formatTime: (seconds: number) => string;
}

/** A video with a chapter list: choosing a chapter seeks the video to its start time. */
export function VideoChapters({
  src,
  captionsSrc,
  captionsLang = "en",
  captionsLabel = "Captions",
  chapters,
  label,
  chaptersLabel,
  formatTime,
}: VideoChaptersProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [activeId, setActiveId] = useState<string | null>(null);

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    const onTime = () => {
      const active = chapters.findLast((cue) => video.currentTime >= cue.startSeconds && video.currentTime < cue.endSeconds);
      setActiveId(active?.id ?? null);
    };
    video.addEventListener("timeupdate", onTime);
    video.addEventListener("seeked", onTime);
    return () => {
      video.removeEventListener("timeupdate", onTime);
      video.removeEventListener("seeked", onTime);
    };
  }, [chapters]);

  const seek = (cue: VttCue) => {
    const video = videoRef.current;
    if (!video) return;
    video.currentTime = cue.startSeconds;
    setActiveId(cue.id);
  };

  return (
    <div className="flex flex-col gap-2 md:flex-row">
      <video ref={videoRef} controls preload="metadata" aria-label={label} src={src} className="min-w-0 flex-1 rounded-md bg-ground">
        {captionsSrc ? <track kind="captions" src={captionsSrc} srcLang={captionsLang} label={captionsLabel} default /> : null}
      </video>
      <ol aria-label={chaptersLabel} className="flex w-56 shrink-0 list-none flex-col gap-0.5">
        {chapters.map((cue) => (
          <li key={cue.id}>
            <button
              type="button"
              data-chapter={cue.id}
              aria-current={activeId === cue.id ? "true" : undefined}
              onClick={() => seek(cue)}
              className="flex w-full items-baseline gap-2 rounded-md px-2 py-1 text-left text-[13px] hover:bg-muted aria-[current=true]:bg-muted aria-[current=true]:font-semibold"
            >
              <span className="font-mono text-[11px] text-muted-foreground">{formatTime(cue.startSeconds)}</span>
              <span>{cue.text}</span>
            </button>
          </li>
        ))}
      </ol>
    </div>
  );
}

export interface LogExcerptProps {
  lines: string[];
  /** Number of the first line in the original log. */
  firstLine?: number;
  /** Original line numbers to emphasise. They also carry a marker, not only a background. */
  highlight?: readonly number[];
  label: string;
  /** Text read out before an emphasised line, for example "match". */
  highlightLabel: string;
}

export function LogExcerpt({ lines, firstLine = 1, highlight = [], label, highlightLabel }: LogExcerptProps) {
  return (
    <pre
      tabIndex={0}
      role="region"
      aria-label={label}
      className="max-h-72 overflow-auto rounded-md bg-muted p-2.5 font-mono text-xs leading-normal text-foreground"
    >
      {lines.map((line, index) => {
        const number = firstLine + index;
        const marked = highlight.includes(number);
        return (
          <div key={number} data-highlight={marked} className={cn("flex gap-3", marked && "bg-fail-soft")}>
            <span aria-hidden="true" className="w-8 shrink-0 select-none text-right text-muted-foreground">
              {number}
            </span>
            {marked ? <span className="sr-only">{highlightLabel}</span> : null}
            <code className="whitespace-pre-wrap">{line}</code>
          </div>
        );
      })}
    </pre>
  );
}

export interface TranscriptTurn {
  id: string;
  speaker: string;
  /** Which column the turn is in. */
  side: "left" | "right";
  text: string;
  /** Pre-formatted offset, for example 0:12. */
  at?: string;
}

export interface TranscriptViewProps {
  turns: TranscriptTurn[];
  label: string;
  leftHeading: string;
  rightHeading: string;
}

/** Two-column transcript, for example the caller on the left and the agent under test on the right. */
export function TranscriptView({ turns, label, leftHeading, rightHeading }: TranscriptViewProps) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1.5 text-[13px]">
      <div className="grid grid-cols-2 gap-3 border-b border-border pb-1 text-[10.5px] font-semibold uppercase tracking-[.07em] text-muted-foreground">
        <span>{leftHeading}</span>
        <span>{rightHeading}</span>
      </div>
      <ol className="flex list-none flex-col gap-1.5">
        {turns.map((turn) => (
          <li key={turn.id} data-side={turn.side} className="grid grid-cols-2 gap-3">
            <div className={cn("rounded-md bg-muted px-2.5 py-1.5", turn.side === "left" ? "col-start-1" : "col-start-2")}>
              <p className="text-[11px] font-semibold text-muted-foreground">
                {turn.speaker}
                {turn.at ? <span className="ml-1.5 font-mono font-normal">{turn.at}</span> : null}
              </p>
              <p>{turn.text}</p>
            </div>
          </li>
        ))}
      </ol>
    </div>
  );
}

export interface EvidenceViewerProps {
  /** Tab names. Only the tabs whose evidence is provided are shown. */
  tabLabels: { tests: string; video: string; log: string; transcript: string };
  tabsLabel: string;
  junit?: { suites: JunitSuite[]; labels: JunitTreeLabels };
  video?: VideoChaptersProps;
  log?: LogExcerptProps;
  transcript?: TranscriptViewProps;
  className?: string;
}

/** Inline evidence: junit tree, video with chapters, log excerpt, transcript. */
export function EvidenceViewer({ tabLabels, tabsLabel, junit, video, log, transcript, className }: EvidenceViewerProps) {
  const tabs: { id: keyof EvidenceViewerProps["tabLabels"]; node: ReactNode }[] = [];
  if (junit) tabs.push({ id: "tests", node: <JunitTree suites={junit.suites} labels={junit.labels} /> });
  if (video) tabs.push({ id: "video", node: <VideoChapters {...video} /> });
  if (log) tabs.push({ id: "log", node: <LogExcerpt {...log} /> });
  if (transcript) tabs.push({ id: "transcript", node: <TranscriptView {...transcript} /> });
  const first = tabs[0];
  if (!first) return null;
  return (
    <Tabs defaultValue={first.id} {...(className ? { className } : {})}>
      <TabsList aria-label={tabsLabel}>
        {tabs.map((tab) => (
          <TabsTrigger key={tab.id} value={tab.id}>
            {tabLabels[tab.id]}
          </TabsTrigger>
        ))}
      </TabsList>
      {tabs.map((tab) => (
        <TabsContent key={tab.id} value={tab.id}>
          {tab.node}
        </TabsContent>
      ))}
    </Tabs>
  );
}
