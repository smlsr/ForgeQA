import { useForm } from "@tanstack/react-form";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { MultiField } from "../../src/forms/multi-field";
import { SecretField } from "../../src/forms/secret-field";
import { SelectField } from "../../src/forms/select-field";
import { TextField } from "../../src/forms/text-field";
import { oneOfMany, requiredText, yamlText } from "../../src/forms/validators";
import { YamlField } from "../../src/forms/yaml-field";

const schema = z.object({
  name: requiredText("Name is required"),
  env: z.string().min(1, "Choose an environment"),
  scopes: oneOfMany(["runs", "evidence"], "Pick at least one scope"),
  config: yamlText(({ reason, line }) => `Invalid YAML at line ${line ?? "?"}: ${reason}`),
  token: z.string(),
});

type Values = z.infer<typeof schema>;

function Fixture({ onSubmit, tokenIsSet = false, initial }: { onSubmit: (values: Values) => void; tokenIsSet?: boolean; initial?: Partial<Values> }) {
  const form = useForm({
    defaultValues: { name: "", env: "", scopes: [] as string[], config: "a: 1\n", token: "", ...initial } satisfies Values,
    validators: { onChange: schema, onBlur: schema },
    onSubmit: ({ value }) => onSubmit(value),
  });
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        void form.handleSubmit();
      }}
    >
      <form.Field name="name">{(field) => <TextField field={field} label="Name" required requiredLabel="(required)" description="Shown in lists." />}</form.Field>
      <form.Field name="env">
        {(field) => (
          <SelectField
            field={field}
            label="Environment"
            placeholder="Choose"
            options={[
              { value: "local", label: "local-compose" },
              { value: "stage", label: "stage" },
            ]}
          />
        )}
      </form.Field>
      <form.Field name="scopes">
        {(field) => (
          <MultiField
            field={field}
            label="Scopes"
            options={[
              { value: "runs", label: "Runs" },
              { value: "evidence", label: "Evidence" },
            ]}
          />
        )}
      </form.Field>
      <form.Field name="config">{(field) => <YamlField field={field} label="Thresholds" rows={3} />}</form.Field>
      <form.Field name="token">
        {(field) => (
          <SecretField field={field} label="Token" isSet={tokenIsSet} storedLabel="Stored" replaceLabel="Replace" cancelLabel="Cancel" />
        )}
      </form.Field>
      <button type="submit">Save</button>
    </form>
  );
}

describe("validators", () => {
  it("requiredText trims and returns the supplied message", () => {
    const result = requiredText("needed").safeParse("   ");
    expect(result.success).toBe(false);
    expect(result.error?.issues[0]?.message).toBe("needed");
    expect(requiredText("needed").parse("  x ")).toBe("x");
  });

  it("yamlText accepts valid YAML and reports the line of a syntax error through the message factory", () => {
    const schemaYaml = yamlText(({ reason, line }) => `line ${line}: ${reason}`);
    expect(schemaYaml.safeParse("a: 1\nb: [1, 2]\n").success).toBe(true);
    const bad = schemaYaml.safeParse("a: 1\nb: [1, 2\nc: 3\n");
    expect(bad.success).toBe(false);
    expect(bad.error?.issues[0]?.message).toMatch(/^line \d+: /);
  });

  it("oneOfMany needs at least one known value", () => {
    const pick = oneOfMany(["a", "b"], "pick");
    expect(pick.safeParse([]).success).toBe(false);
    expect(pick.safeParse(["c"]).success).toBe(false);
    expect(pick.safeParse(["a"]).success).toBe(true);
  });
});

describe("form fields", () => {
  it("binds every field to a label, description and no error until touched", () => {
    render(<Fixture onSubmit={vi.fn()} />);
    const name = screen.getByRole("textbox", { name: /Name/ });
    expect(name).toHaveAccessibleDescription("Shown in lists.");
    expect(name).toHaveAttribute("aria-required", "true");
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("combobox", { name: "Environment" })).toBeInTheDocument();
    expect(screen.getByRole("group", { name: "Scopes" })).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "Thresholds" })).toBeInTheDocument();
  });

  it("shows the Zod message under a field after blur and links it with aria-describedby", async () => {
    const user = userEvent.setup();
    render(<Fixture onSubmit={vi.fn()} />);
    const name = screen.getByRole("textbox", { name: /Name/ });
    await user.click(name);
    await user.tab();
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Name is required");
    expect(name).toHaveAttribute("aria-invalid", "true");
    expect(name.getAttribute("aria-describedby")).toContain(alert.id);
  });

  it("blocks submit and shows every error when the form is invalid", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<Fixture onSubmit={onSubmit} />);
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(screen.getAllByRole("alert").length).toBeGreaterThanOrEqual(3));
    const messages = screen.getAllByRole("alert").map((alert) => alert.textContent);
    expect(messages).toEqual(expect.arrayContaining(["Name is required", "Choose an environment", "Pick at least one scope"]));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("submits the typed, selected and checked values", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<Fixture onSubmit={onSubmit} />);
    await user.type(screen.getByRole("textbox", { name: /Name/ }), "Retention");
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(await screen.findByRole("option", { name: "stage" }));
    await user.click(screen.getByRole("checkbox", { name: "Evidence" }));
    await user.click(screen.getByRole("checkbox", { name: "Runs" }));
    await user.type(screen.getByLabelText("Token"), "s3cret");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(onSubmit).toHaveBeenCalledOnce());
    expect(onSubmit.mock.calls[0]?.[0]).toEqual({
      name: "Retention",
      env: "stage",
      scopes: ["runs", "evidence"],
      config: "a: 1\n",
      token: "s3cret",
    });
  });

  it("the YAML field reports a syntax error with its line", async () => {
    const user = userEvent.setup();
    render(<Fixture onSubmit={vi.fn()} initial={{ config: "a: 1\nb: [1, 2\n" }} />);
    const field = screen.getByRole("textbox", { name: "Thresholds" });
    await user.click(field);
    await user.tab();
    expect(await screen.findByText(/Invalid YAML at line \d+/)).toBeInTheDocument();
    expect(field).toHaveAttribute("aria-invalid", "true");
  });

  it("the select field shows the option label, not its value", async () => {
    const user = userEvent.setup();
    render(<Fixture onSubmit={vi.fn()} />);
    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(await screen.findByRole("option", { name: "local-compose" }));
    await waitFor(() => expect(screen.getByRole("combobox", { name: "Environment" })).toHaveTextContent("local-compose"));
  });
});

describe("SecretField is write-only", () => {
  it("a stored secret shows a label and no input, and the value is nowhere in the DOM", () => {
    const { container } = render(<Fixture onSubmit={vi.fn()} tokenIsSet initial={{ token: "" }} />);
    expect(screen.getByText("Stored")).toBeInTheDocument();
    expect(screen.queryByLabelText("Token")).toBeNull();
    expect(container.querySelector("input[type='password']")).toBeNull();
    expect(screen.getByRole("button", { name: "Replace" })).toBeInTheDocument();
  });

  it("Replace opens a password input that never autocompletes, and Cancel clears what was typed", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<Fixture onSubmit={onSubmit} tokenIsSet initial={{ name: "n", env: "local", scopes: ["runs"] }} />);
    await user.click(screen.getByRole("button", { name: "Replace" }));
    const input = screen.getByLabelText("Token");
    expect(input).toHaveAttribute("type", "password");
    expect(input).toHaveAttribute("autocomplete", "new-password");
    await user.type(input, "typed-secret");
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByText("Stored")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(onSubmit).toHaveBeenCalledOnce());
    expect(onSubmit.mock.calls[0]?.[0].token).toBe("");
  });

  it("an unset secret shows the input straight away", () => {
    render(<Fixture onSubmit={vi.fn()} />);
    expect(screen.getByLabelText("Token")).toHaveAttribute("type", "password");
    expect(screen.queryByRole("button", { name: "Replace" })).toBeNull();
  });
});
