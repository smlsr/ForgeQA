import { useEffect, useRef, useState } from "react";
import { cn } from "../lib/cn";
import { Skeleton } from "../primitives/skeleton";
import { loadMonaco, type Monaco, type MonacoLoader } from "./monaco-runtime";

export interface MonacoHandle<O> {
  /** Brings the editor in line with the latest options. Runs after every render, so it must be cheap when nothing changed. */
  update: (monaco: Monaco, options: O) => void;
  dispose: () => void;
}

/** Module-level object: how one kind of editor is built. Must be stable across renders. */
export interface MonacoAdapter<O> {
  create: (monaco: Monaco, element: HTMLElement, getOptions: () => O) => MonacoHandle<O>;
}

export interface MonacoHostProps<O> {
  adapter: MonacoAdapter<O>;
  options: O;
  /** Accessible name of the editor region. */
  label: string;
  loadingLabel: string;
  errorLabel: string;
  height: number;
  loader?: MonacoLoader | undefined;
  className?: string | undefined;
}

/** Shared lazy host for the code and diff editors: loading and error states around a Monaco instance. */
export function MonacoHost<O>({
  adapter,
  options,
  label,
  loadingLabel,
  errorLabel,
  height,
  loader = loadMonaco,
  className,
}: MonacoHostProps<O>) {
  const elementRef = useRef<HTMLDivElement>(null);
  const optionsRef = useRef(options);
  const monacoRef = useRef<Monaco | null>(null);
  const handleRef = useRef<MonacoHandle<O> | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "error">("loading");

  useEffect(() => {
    optionsRef.current = options;
    if (monacoRef.current) handleRef.current?.update(monacoRef.current, options);
  });

  useEffect(() => {
    let disposed = false;
    const element = elementRef.current;
    if (!element) return;
    loader()
      .then((monaco) => {
        if (disposed) return;
        monacoRef.current = monaco;
        handleRef.current = adapter.create(monaco, element, () => optionsRef.current);
        setState("ready");
      })
      .catch(() => {
        if (!disposed) setState("error");
      });
    return () => {
      disposed = true;
      handleRef.current?.dispose();
      handleRef.current = null;
      monacoRef.current = null;
    };
  }, [adapter, loader]);

  return (
    <div
      role="group"
      aria-label={label}
      className={cn("relative overflow-hidden rounded-md border border-border", className)}
      style={{ height }}
    >
      <div ref={elementRef} className={cn("size-full", state !== "ready" && "invisible")} />
      {state === "loading" ? (
        <div role="status" aria-live="polite" className="absolute inset-0 p-2">
          <span className="sr-only">{loadingLabel}</span>
          <Skeleton className="size-full" />
        </div>
      ) : null}
      {state === "error" ? (
        <p role="alert" className="absolute inset-0 flex items-center justify-center bg-fail-soft p-4 text-center text-[13px] text-fail">
          {errorLabel}
        </p>
      ) : null}
    </div>
  );
}
