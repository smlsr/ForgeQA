import { render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { Monaco } from "../../src/internal/monaco-runtime";
import { CodeEditor } from "../../src/patterns/code-editor";
import { DiffEditor } from "../../src/patterns/diff-editor";

interface FakeModel {
  value: string;
  language: string;
  disposed: boolean;
  getValue: () => string;
  setValue: (value: string) => void;
  getLanguageId: () => string;
  dispose: () => void;
}

function fakeMonaco() {
  const log: string[] = [];
  const models: FakeModel[] = [];
  let onChange: (() => void) | undefined;
  const createModel = (value: string, language: string): FakeModel => {
    const model: FakeModel = {
      value,
      language,
      disposed: false,
      getValue: () => model.value,
      setValue: (next) => {
        model.value = next;
      },
      getLanguageId: () => model.language,
      dispose: () => {
        model.disposed = true;
      },
    };
    models.push(model);
    return model;
  };
  const monaco = {
    editor: {
      create: (_element: HTMLElement, options: Record<string, unknown>) => {
        log.push(`create ${JSON.stringify(options)}`);
        const model = createModel(String(options["value"]), String(options["language"]));
        return {
          getValue: () => model.value,
          setValue: (value: string) => {
            model.value = value;
            log.push(`setValue ${value}`);
          },
          getModel: () => model,
          updateOptions: (options: Record<string, unknown>) => log.push(`updateOptions ${JSON.stringify(options)}`),
          onDidChangeModelContent: (listener: () => void) => {
            onChange = listener;
            return { dispose: () => log.push("unsubscribe") };
          },
          dispose: () => log.push("dispose editor"),
        };
      },
      createDiffEditor: (_element: HTMLElement, options: Record<string, unknown>) => {
        log.push(`createDiff ${JSON.stringify(options)}`);
        return {
          setModel: () => log.push("setModel"),
          updateOptions: (next: Record<string, unknown>) => log.push(`updateDiff ${JSON.stringify(next)}`),
          dispose: () => log.push("dispose diff"),
        };
      },
      createModel,
      setModelLanguage: (model: FakeModel, language: string) => {
        model.language = language;
        log.push(`language ${language}`);
      },
      setTheme: (name: string) => log.push(`theme ${name}`),
    },
  } as unknown as Monaco;
  return { monaco, log, models, change: () => onChange?.() };
}

const text = { loadingLabel: "Loading editor", errorLabel: "Editor failed" };

describe("CodeEditor", () => {
  it("shows a loading status until Monaco arrives, then creates the editor with the label and language", async () => {
    const fake = fakeMonaco();
    let resolve: (value: Monaco) => void = () => undefined;
    const loader = () => new Promise<Monaco>((done) => (resolve = done));
    render(<CodeEditor value="a: 1" language="yaml" label="Thresholds" readOnly {...text} loader={loader} />);
    expect(screen.getByRole("status")).toHaveTextContent("Loading editor");
    expect(screen.getByRole("group", { name: "Thresholds" })).toBeInTheDocument();
    resolve(fake.monaco);
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
    const created = JSON.parse(fake.log.find((line) => line.startsWith("create "))!.slice(7)) as Record<string, unknown>;
    expect(created).toMatchObject({ value: "a: 1", language: "yaml", readOnly: true, ariaLabel: "Thresholds", theme: "forge-qa-light" });
  });

  it("reports typed changes and pushes a new value prop into the editor", async () => {
    const fake = fakeMonaco();
    const onChange = vi.fn();
    const loader = () => Promise.resolve(fake.monaco);
    const { rerender } = render(<CodeEditor value="a" label="Editor" onChange={onChange} {...text} loader={loader} />);
    await waitFor(() => expect(fake.log.some((line) => line.startsWith("create "))).toBe(true));
    fake.models[0]!.value = "typed";
    fake.change();
    expect(onChange).toHaveBeenCalledWith("typed");

    rerender(<CodeEditor value="from props" label="Editor" onChange={onChange} theme="dark" language="json" {...text} loader={loader} />);
    await waitFor(() => expect(fake.log).toContain("setValue from props"));
    expect(fake.log).toContain("language json");
    expect(fake.log).toContain("theme forge-qa-dark");
  });

  it("disposes the editor and its model on unmount", async () => {
    const fake = fakeMonaco();
    const { unmount } = render(<CodeEditor value="a" label="Editor" {...text} loader={() => Promise.resolve(fake.monaco)} />);
    await waitFor(() => expect(fake.log.some((line) => line.startsWith("create "))).toBe(true));
    unmount();
    expect(fake.log).toContain("dispose editor");
    expect(fake.models[0]?.disposed).toBe(true);
  });

  it("shows an alert, not a blank box, when Monaco fails to load", async () => {
    render(<CodeEditor value="a" label="Editor" {...text} loader={() => Promise.reject(new Error("chunk failed"))} />);
    expect(await screen.findByRole("alert")).toHaveTextContent("Editor failed");
  });

  it("does not create an editor when it unmounts before Monaco arrives", async () => {
    const fake = fakeMonaco();
    let resolve: (value: Monaco) => void = () => undefined;
    const { unmount } = render(<CodeEditor value="a" label="Editor" {...text} loader={() => new Promise<Monaco>((done) => (resolve = done))} />);
    unmount();
    resolve(fake.monaco);
    await Promise.resolve();
    expect(fake.log).toEqual([]);
  });
});

describe("DiffEditor", () => {
  it("builds two models and a read-only diff, and cleans them up", async () => {
    const fake = fakeMonaco();
    const { unmount } = render(
      <DiffEditor original="days: 30" modified="days: 31" language="yaml" label="Revision diff" {...text} loader={() => Promise.resolve(fake.monaco)} />,
    );
    await waitFor(() => expect(fake.log).toContain("setModel"));
    expect(fake.models.map((model) => model.value)).toEqual(["days: 30", "days: 31"]);
    expect(fake.log.find((line) => line.startsWith("createDiff"))).toContain('"readOnly":true');
    unmount();
    expect(fake.log).toContain("dispose diff");
    expect(fake.models.every((model) => model.disposed)).toBe(true);
  });
});
