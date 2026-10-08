import { Area, AreaChart, Bar, BarChart, CartesianGrid, Legend, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { cn } from "../lib/cn";

export type ChartTone = "primary" | "info" | "risk" | "fail" | "awaiting" | "untested";

export interface ChartSeries {
  key: string;
  /** Name in the legend and in the data table. */
  label: string;
  tone?: ChartTone;
}

export interface ChartProps {
  kind: "bar" | "line" | "area";
  data: Record<string, string | number>[];
  /** Key of the category (x) value. */
  xKey: string;
  /** Heading of the category column in the data table. */
  xLabel: string;
  series: ChartSeries[];
  /** Visible caption and accessible name. */
  title: string;
  height?: number;
  /** Fixed width in pixels. Without it the chart fills its container. */
  width?: number;
  formatValue?: (value: number) => string;
  className?: string;
}

const toneVar: Record<ChartTone, string> = {
  primary: "var(--fqa-primary)",
  info: "var(--fqa-info)",
  risk: "var(--fqa-risk)",
  fail: "var(--fqa-fail)",
  awaiting: "var(--fqa-awaiting)",
  untested: "var(--fqa-untested)",
};

const toneOrder: ChartTone[] = ["primary", "info", "risk", "awaiting", "fail", "untested"];
const dashes = [undefined, "6 3", "2 3", "8 3 2 3"];

const axisProps = {
  tick: { fill: "var(--fqa-muted-foreground)", fontSize: 11 },
  stroke: "var(--fqa-border)",
} as const;

/**
 * Recharts behind one prop shape. The drawing is hidden from assistive technology; the same numbers are
 * available as a visually hidden table, and each series also differs by dash pattern, not by colour alone.
 */
export function Chart({ kind, data, xKey, xLabel, series, title, height = 220, width, formatValue = String, className }: ChartProps) {
  const colored = series.map((entry, index) => ({
    ...entry,
    stroke: toneVar[entry.tone ?? toneOrder[index % toneOrder.length] ?? "primary"],
    dash: dashes[index % dashes.length],
  }));

  const common = { data, ...(width ? { width } : {}), height, accessibilityLayer: false } as const;
  const grid = <CartesianGrid stroke="var(--fqa-border)" strokeDasharray="3 3" vertical={false} />;
  const axes = (
    <>
      <XAxis dataKey={xKey} {...axisProps} />
      <YAxis {...axisProps} tickFormatter={(value: number) => formatValue(value)} />
      <Tooltip formatter={(value) => (typeof value === "number" ? formatValue(value) : String(value))} />
      <Legend />
    </>
  );

  const drawing =
    kind === "bar" ? (
      <BarChart {...common}>
        {grid}
        {axes}
        {colored.map((entry) => (
          <Bar key={entry.key} dataKey={entry.key} name={entry.label} fill={entry.stroke} isAnimationActive={false} />
        ))}
      </BarChart>
    ) : kind === "line" ? (
      <LineChart {...common}>
        {grid}
        {axes}
        {colored.map((entry) => (
          <Line
            key={entry.key}
            dataKey={entry.key}
            name={entry.label}
            stroke={entry.stroke}
            strokeWidth={2}
            {...(entry.dash ? { strokeDasharray: entry.dash } : {})}
            dot={{ r: 3 }}
            isAnimationActive={false}
          />
        ))}
      </LineChart>
    ) : (
      <AreaChart {...common}>
        {grid}
        {axes}
        {colored.map((entry) => (
          <Area
            key={entry.key}
            dataKey={entry.key}
            name={entry.label}
            stroke={entry.stroke}
            fill={entry.stroke}
            fillOpacity={0.15}
            strokeWidth={2}
            {...(entry.dash ? { strokeDasharray: entry.dash } : {})}
            isAnimationActive={false}
          />
        ))}
      </AreaChart>
    );

  return (
    <figure className={cn("flex flex-col gap-2", className)}>
      <figcaption className="text-sm font-semibold">{title}</figcaption>
      <div aria-hidden="true" style={{ height, ...(width ? { width } : {}) }}>
        {width ? drawing : <ResponsiveContainer width="100%" height={height}>{drawing}</ResponsiveContainer>}
      </div>
      <table className="sr-only">
        <caption>{title}</caption>
        <thead>
          <tr>
            <th scope="col">{xLabel}</th>
            {series.map((entry) => (
              <th key={entry.key} scope="col">
                {entry.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {data.map((row, index) => (
            <tr key={index}>
              <th scope="row">{String(row[xKey] ?? "")}</th>
              {series.map((entry) => {
                const value = row[entry.key];
                return <td key={entry.key}>{typeof value === "number" ? formatValue(value) : String(value ?? "")}</td>;
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
