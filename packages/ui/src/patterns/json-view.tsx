import { cn } from "../lib/cn";

export interface JsonViewProps {
  value: unknown;
  /** Accessible name of the tree. */
  label: string;
  /** Depth that starts expanded. 0 collapses everything below the root. */
  defaultDepth?: number;
  /** Keys whose values are shown as a mask, for example secrets and tokens. Compared case-insensitively. */
  maskKeys?: readonly string[];
  /** Text shown in place of a masked value. */
  maskLabel?: string;
  className?: string;
}

interface NodeProps {
  name: string | undefined;
  value: unknown;
  depth: number;
  defaultDepth: number;
  maskKeys: ReadonlySet<string>;
  maskLabel: string;
}

function Primitive({ value }: { value: unknown }) {
  if (value === null) return <span className="text-muted-foreground">null</span>;
  if (typeof value === "string") return <span className="text-pass">&quot;{value}&quot;</span>;
  if (typeof value === "number") return <span className="text-info">{String(value)}</span>;
  if (typeof value === "boolean") return <span className="text-awaiting">{String(value)}</span>;
  return <span className="text-muted-foreground">{String(value)}</span>;
}

function JsonNode({ name, value, depth, defaultDepth, maskKeys, maskLabel }: NodeProps) {
  const key = name === undefined ? null : <span className="text-foreground">{name}: </span>;
  if (name !== undefined && maskKeys.has(name.toLowerCase())) {
    return (
      <li>
        {key}
        <span className="rounded-sm bg-muted px-1">{maskLabel}</span>
      </li>
    );
  }
  if (typeof value !== "object" || value === null) {
    return (
      <li>
        {key}
        <Primitive value={value} />
      </li>
    );
  }
  const isArray = Array.isArray(value);
  const entries: [string, unknown][] = isArray
    ? value.map((item, index) => [String(index), item])
    : Object.entries(value as Record<string, unknown>);
  const [open, close] = isArray ? ["[", "]"] : ["{", "}"];
  return (
    <li>
      <details open={depth < defaultDepth}>
        <summary className="cursor-pointer rounded-sm hover:bg-muted">
          {key}
          <span className="text-muted-foreground">
            {open}
            {entries.length}
            {close}
          </span>
        </summary>
        <ul className="ml-4 list-none border-l border-border pl-3">
          {entries.map(([childName, child]) => (
            <JsonNode
              key={childName}
              name={childName}
              value={child}
              depth={depth + 1}
              defaultDepth={defaultDepth}
              maskKeys={maskKeys}
              maskLabel={maskLabel}
            />
          ))}
        </ul>
      </details>
    </li>
  );
}

export function JsonView({ value, label, defaultDepth = 1, maskKeys = [], maskLabel = "••••", className }: JsonViewProps) {
  const masked = new Set(maskKeys.map((key) => key.toLowerCase()));
  return (
    <ul
      aria-label={label}
      className={cn("list-none rounded-md bg-muted p-2.5 font-mono text-xs leading-relaxed text-foreground", className)}
    >
      <JsonNode name={undefined} value={value} depth={0} defaultDepth={defaultDepth} maskKeys={masked} maskLabel={maskLabel} />
    </ul>
  );
}
