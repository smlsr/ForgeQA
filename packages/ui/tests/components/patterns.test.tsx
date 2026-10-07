import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { jsonSample, markdownSample, runColumns, runRows } from "../../src/fixtures/misc";
import { navGroups, projects } from "../../src/fixtures/shell";
import { AcMatrix } from "../../src/patterns/ac-matrix";
import { AppShell, ShellHeader } from "../../src/patterns/app-shell";
import { Chart } from "../../src/patterns/chart";
import { CostBar } from "../../src/patterns/cost-bar";
import { Countdown, formatClock } from "../../src/patterns/countdown";
import { csvField, toCsv } from "../../src/patterns/csv";
import { DataTable } from "../../src/patterns/data-table";
import { EmptyState } from "../../src/patterns/empty-state";
import { ErrorState } from "../../src/patterns/error-state";
import { Forbidden } from "../../src/patterns/forbidden";
import { JsonView } from "../../src/patterns/json-view";
import { Loading } from "../../src/patterns/loading";
import { Markdown } from "../../src/patterns/markdown";
import { NotFoundInProject } from "../../src/patterns/not-found-in-project";
import { PageHeader } from "../../src/patterns/page-header";
import { ProjectSwitcher } from "../../src/patterns/project-switcher";
import { SideNav } from "../../src/patterns/side-nav";
import { StageTimeline } from "../../src/patterns/stage-timeline";
import { StatusChip } from "../../src/patterns/status-chip";
import { statuses } from "../../src/tokens/tokens";

afterEach(() => {
  vi.useRealTimers();
});

describe("StatusChip", () => {
  it("renders the six statuses with a text label and an icon, so meaning never rests on colour alone", () => {
    const { container } = render(
      <div>
        {statuses.map((status) => (
          <StatusChip key={status} status={status} label={status.replace("_", " ")} />
        ))}
      </div>,
    );
    const chips = container.querySelectorAll<HTMLElement>("[data-status]");
    expect(Array.from(chips).map((chip) => chip.dataset["status"])).toEqual(["pass", "fail", "risk", "kicked_back", "awaiting", "untested"]);
    for (const chip of chips) {
      expect(chip.textContent?.length).toBeGreaterThan(0);
      expect(chip.querySelector("svg[aria-hidden='true']")).not.toBeNull();
    }
    const icons = Array.from(chips).map((chip) => chip.querySelector("path")?.getAttribute("d"));
    expect(new Set(icons).size).toBe(6);
  });

  it("reads its colour from the status token, so changing the token changes the chip", () => {
    render(<StatusChip status="pass" label="pass" />);
    expect(screen.getByText("pass").className).toContain("text-pass");
    expect(screen.getByText("pass").className).toContain("border-pass");
  });
});

describe("page states", () => {
  it("EmptyState shows one sentence and the primary action", () => {
    render(<EmptyState title="No runs yet" description="Start a run from a ticket." action={<button>New ticket</button>} />);
    expect(screen.getByRole("heading", { name: "No runs yet" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "New ticket" })).toBeInTheDocument();
  });

  it("ErrorState announces the API message and Retry calls back", async () => {
    const onRetry = vi.fn();
    render(<ErrorState title="Could not load" message="Upstream timed out" code="upstream_timeout" retryLabel="Retry" onRetry={onRetry} />);
    const alert = screen.getByRole("alert");
    expect(within(alert).getByText("Upstream timed out")).toBeInTheDocument();
    expect(within(alert).getByText("upstream_timeout")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("Forbidden and NotFoundInProject render the text they are given", () => {
    render(
      <>
        <Forbidden title="Forbidden" description="Your role cannot do this." />
        <NotFoundInProject title="Not found in this project" />
      </>,
    );
    expect(screen.getByText("Your role cannot do this.")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Not found in this project" })).toBeInTheDocument();
  });

  it("Loading is a live status with a hidden label and a fixed number of skeleton rows", () => {
    const { container } = render(<Loading label="Loading runs" rows={3} />);
    const status = screen.getByRole("status");
    expect(status).toHaveAttribute("aria-live", "polite");
    expect(within(status).getByText("Loading runs")).toHaveClass("sr-only");
    expect(container.querySelectorAll("[aria-hidden='true']")).toHaveLength(3);
  });

  it("PageHeader renders title, description, breadcrumb and actions", () => {
    render(<PageHeader title="Runs" description="All runs" breadcrumb="FORGE-QA / Runs" actions={<button>Export</button>} />);
    expect(screen.getByRole("heading", { level: 1, name: "Runs" })).toBeInTheDocument();
    expect(screen.getByText("FORGE-QA / Runs")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Export" })).toBeInTheDocument();
  });
});

describe("shell", () => {
  it("SideNav groups links, marks the current page and reads badges aloud", () => {
    render(<SideNav ariaLabel="Main" brand="FORGE-QA" groups={navGroups} currentId="runs" />);
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(within(nav).getByRole("group", { name: "Work" })).toBeInTheDocument();
    expect(within(nav).getByRole("link", { name: "Runs" })).toHaveAttribute("aria-current", "page");
    expect(within(nav).getByRole("link", { name: "Dashboard" })).not.toHaveAttribute("aria-current");
    expect(within(nav).getByRole("link", { name: /Manual QA/ })).toHaveAccessibleName("Manual QA 2 pending");
  });

  it("SideNav lets the app render its own router link and does not show Voice unless the app lists it", () => {
    render(
      <SideNav
        ariaLabel="Main"
        brand="FORGE-QA"
        groups={navGroups}
        currentId="dashboard"
        renderLink={({ item, className, current, children }) => (
          <a data-router-link href={item.href} className={className} {...(current ? { "aria-current": "page" as const } : {})}>
            {children}
          </a>
        )}
      />,
    );
    expect(document.querySelectorAll("[data-router-link]").length).toBe(navGroups.flatMap((group) => group.items).length);
    expect(screen.queryByRole("link", { name: "Voice" })).toBeNull();
  });

  it("ProjectSwitcher shows the current key and reports the chosen project", async () => {
    const user = userEvent.setup();
    const onSelect = vi.fn();
    render(<ProjectSwitcher label="Project" projects={projects} currentId="p-hos" onSelect={onSelect} menuLabel="Projects" />);
    const trigger = screen.getByRole("button", { name: /Project HOS/ });
    expect(trigger).toHaveTextContent("HumanifyOS · tenant t1");
    await user.click(trigger);
    await user.click(await screen.findByRole("menuitemradio", { name: /Loom/ }));
    expect(onSelect).toHaveBeenCalledWith("p-loom");
  });

  it("AppShell has a skip link, one banner, one main landmark and the navigation", () => {
    render(
      <AppShell
        skipLinkLabel="Skip to content"
        sidebar={<SideNav ariaLabel="Main" brand="FORGE-QA" groups={navGroups} />}
        header={<ShellHeader>header</ShellHeader>}
      >
        <p>body</p>
      </AppShell>,
    );
    expect(screen.getByRole("link", { name: "Skip to content" })).toHaveAttribute("href", "#fqa-main");
    expect(screen.getAllByRole("banner")).toHaveLength(1);
    expect(screen.getByRole("main")).toHaveAttribute("id", "fqa-main");
    expect(screen.getByRole("navigation", { name: "Main" })).toBeInTheDocument();
  });
});

describe("StageTimeline and AcMatrix", () => {
  it("StageTimeline lists each stage with a visible state word", () => {
    render(
      <StageTimeline
        ariaLabel="Stages"
        stages={[
          { id: "a", label: "S00", state: "done", stateLabel: "done" },
          { id: "b", label: "S01", state: "kicked_back", stateLabel: "kicked back" },
        ]}
      />,
    );
    const items = within(screen.getByRole("list", { name: "Stages" })).getAllByRole("listitem");
    expect(items.map((item) => item.textContent)).toEqual(["S00done", "S01kicked back"]);
    expect(items[1]).toHaveAttribute("data-state", "kicked_back");
  });

  it("AcMatrix renders one row per AC with a status chip and the given columns", () => {
    render(
      <AcMatrix
        caption="ACs"
        acHeader="AC"
        statusHeader="Status"
        columns={[{ id: "tests", label: "Tests" }]}
        rows={[
          { id: "AC-1", status: "pass", statusLabel: "pass", cells: { tests: "TestA" } },
          { id: "AC-3", status: "risk", statusLabel: "risk", cells: { tests: "TestC" } },
        ]}
      />,
    );
    const table = screen.getByRole("table", { name: "ACs" });
    expect(within(table).getAllByRole("columnheader").map((cell) => cell.textContent)).toEqual(["AC", "Status", "Tests"]);
    const rows = within(table).getAllByRole("row").slice(1);
    expect(rows[1]).toHaveTextContent("AC-3");
    expect(rows[1]).toHaveTextContent("risk");
    expect(rows[1]).toHaveTextContent("TestC");
  });
});

describe("DataTable", () => {
  const labels = { sortBy: (header: string) => `Sort by ${header}`, exportCsv: "Export CSV", emptyTitle: "No runs" };

  it("sorts a column ascending then descending and exposes aria-sort", async () => {
    const user = userEvent.setup();
    render(<DataTable caption="Runs" columns={runColumns} rows={runRows} rowId={(row) => row.id} labels={labels} />);
    const ticketOrder = () => within(screen.getByRole("table")).getAllByRole("row").slice(1).map((row) => within(row).getAllByRole("cell")[0]?.textContent);
    expect(ticketOrder()).toEqual(["HOS-77", "HOS-75", "LOOM-12"]);

    await user.click(screen.getByRole("button", { name: "Sort by Ticket" }));
    expect(ticketOrder()).toEqual(["HOS-75", "HOS-77", "LOOM-12"]);
    expect(screen.getByRole("columnheader", { name: /Ticket/ })).toHaveAttribute("aria-sort", "ascending");

    await user.click(screen.getByRole("button", { name: "Sort by Ticket" }));
    expect(ticketOrder()).toEqual(["LOOM-12", "HOS-77", "HOS-75"]);
    expect(screen.getByRole("columnheader", { name: /Ticket/ })).toHaveAttribute("aria-sort", "descending");
  });

  it("sorts numbers numerically", async () => {
    const user = userEvent.setup();
    render(<DataTable caption="Runs" columns={runColumns} rows={runRows} rowId={(row) => row.id} labels={labels} />);
    await user.click(screen.getByRole("button", { name: "Sort by Minutes" }));
    const minutes = within(screen.getByRole("table")).getAllByRole("row").slice(1).map((row) => within(row).getAllByRole("cell")[2]?.textContent);
    expect(minutes).toEqual(["18", "31", "44"]);
  });

  it("hands the CSV of the visible order to the export callback", async () => {
    const user = userEvent.setup();
    const onExportCsv = vi.fn();
    render(<DataTable caption="Runs" columns={runColumns} rows={runRows} rowId={(row) => row.id} labels={labels} onExportCsv={onExportCsv} />);
    await user.click(screen.getByRole("button", { name: "Sort by Cost" }));
    await user.click(screen.getByRole("button", { name: "Export CSV" }));
    expect(onExportCsv).toHaveBeenCalledOnce();
    const [csv, rows] = onExportCsv.mock.calls[0] as [string, typeof runRows];
    expect(csv.split("\r\n")).toEqual(["Ticket,Verdict,Minutes,Cost", "HOS-75,pass,18,1.9", "HOS-77,risk,31,3.12", "LOOM-12,fail,44,4.4"]);
    expect(rows.map((row) => row.id)).toEqual(["run-2", "run-3", "run-1"]);
  });

  it("shows no export button without a callback and the empty state without rows", () => {
    render(<DataTable caption="Runs" columns={runColumns} rows={[]} rowId={(row) => row.id} labels={labels} emptyAction={<button>New run</button>} />);
    expect(screen.queryByRole("button", { name: "Export CSV" })).toBeNull();
    expect(screen.getByRole("heading", { name: "No runs" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "New run" })).toBeInTheDocument();
  });

  it("csv quotes separators and neutralises spreadsheet formulas", () => {
    expect(csvField('say "hi", ok')).toBe('"say ""hi"", ok"');
    expect(csvField("=HYPERLINK(1)")).toBe("'=HYPERLINK(1)");
    expect(csvField(-5)).toBe("-5");
    expect(csvField(null)).toBe("");
    expect(toCsv(["a", "b"], [[1, "x,y"]])).toBe('a,b\r\n1,"x,y"');
  });
});

describe("CostBar and Countdown", () => {
  const props = { formatValue: (value: number) => `$${value.toFixed(2)}`, budgetLabel: "budget", overBudgetLabel: "over budget" };

  it("CostBar is a meter whose value text names spend and budget, and lists every segment as text", () => {
    render(<CostBar label="Cost" segments={[{ id: "a", label: "plan", value: 2 }, { id: "b", label: "run", value: 3 }]} budget={25} {...props} />);
    const meter = screen.getByRole("meter", { name: "Cost" });
    expect(meter).toHaveAttribute("aria-valuenow", "5");
    expect(meter).toHaveAttribute("aria-valuetext", "$5.00 / $25.00");
    expect(screen.getByText("plan $2.00")).toBeInTheDocument();
    expect(screen.queryByText("over budget")).toBeNull();
  });

  it("CostBar says so in words when spend exceeds the budget", () => {
    render(<CostBar label="Cost" segments={[{ id: "a", label: "run", value: 31 }]} budget={25} {...props} />);
    expect(screen.getByRole("meter")).toHaveAttribute("aria-valuetext", "$31.00 / $25.00 (over budget)");
    expect(screen.getByText("over budget")).toBeInTheDocument();
  });

  it("Countdown ticks down each second and flips to the expired text", () => {
    vi.useFakeTimers();
    let clock = 1_000_000;
    render(<Countdown until={1_000_000 + 3000} now={() => clock} label="SLA" expiredLabel="SLA breached" />);
    const timer = screen.getByRole("timer", { name: "SLA" });
    expect(timer).toHaveTextContent("0:00:03");
    clock += 2000;
    act(() => vi.advanceTimersByTime(1000));
    expect(timer).toHaveTextContent("0:00:01");
    clock += 5000;
    act(() => vi.advanceTimersByTime(1000));
    expect(timer).toHaveTextContent("SLA breached");
    expect(timer).toHaveAttribute("data-expired", "true");
  });

  it("formatClock pads minutes and seconds and never goes negative", () => {
    expect(formatClock(3_725_000)).toBe("1:02:05");
    expect(formatClock(-50)).toBe("0:00:00");
  });
});

describe("JsonView and Markdown", () => {
  it("JsonView expands to the requested depth and masks listed keys", () => {
    const { container } = render(<JsonView label="Verdict" value={jsonSample} defaultDepth={1} maskKeys={["API_KEY"]} maskLabel="hidden" />);
    expect(screen.getByRole("list", { name: "Verdict" })).toBeInTheDocument();
    expect(screen.getByText("hidden")).toBeInTheDocument();
    expect(container.textContent).not.toContain("fqa_live_do_not_show");
    const details = container.querySelectorAll("details");
    expect(details[0]).toHaveAttribute("open");
    expect(Array.from(details).slice(1).every((node) => !node.hasAttribute("open"))).toBe(true);
  });

  it("Markdown renders formatting and drops scripts, raw HTML and javascript: links", () => {
    const { container } = render(<Markdown source={markdownSample} />);
    expect(screen.getByRole("heading", { level: 2, name: "Retention" })).toBeInTheDocument();
    expect(container.querySelector("strong")?.textContent).toBe("retention");
    expect(container.querySelector("script")).toBeNull();
    expect(container.innerHTML).not.toContain("alert(");
    const links = Array.from(container.querySelectorAll("a"));
    expect(links.some((link) => link.getAttribute("href")?.toLowerCase().startsWith("javascript:"))).toBe(false);
    const safe = screen.getByRole("link", { name: "the run" });
    expect(safe).toHaveAttribute("rel", "noopener noreferrer");
    expect(safe).toHaveAttribute("target", "_blank");
  });

  it("Markdown strips event-handler attributes from raw HTML", () => {
    const { container } = render(<Markdown source={'<img src="x" onerror="alert(1)"> text'} />);
    expect(container.innerHTML).not.toContain("onerror");
  });
});

describe("Chart", () => {
  it("draws for assistive technology as a table and hides the SVG from it", () => {
    const { container } = render(
      <Chart
        kind="bar"
        title="Verdicts"
        xKey="day"
        xLabel="Day"
        width={400}
        height={160}
        data={[{ day: "Mon", pass: 3 }, { day: "Tue", pass: 5 }]}
        series={[{ key: "pass", label: "pass" }]}
      />,
    );
    expect(container.querySelector("[aria-hidden='true'] svg")).not.toBeNull();
    const table = screen.getByRole("table", { name: "Verdicts" });
    expect(within(table).getAllByRole("columnheader").map((cell) => cell.textContent)).toEqual(["Day", "pass"]);
    expect(within(table).getByRole("rowheader", { name: "Tue" }).nextSibling?.textContent).toBe("5");
  });

  for (const kind of ["bar", "line", "area"] as const) {
    it(`renders the ${kind} kind`, () => {
      const { container } = render(
        <Chart kind={kind} title="T" xKey="x" xLabel="X" width={300} height={120} data={[{ x: "a", y: 1 }]} series={[{ key: "y", label: "y" }]} />,
      );
      expect(container.querySelector("svg")).not.toBeNull();
    });
  }
});
