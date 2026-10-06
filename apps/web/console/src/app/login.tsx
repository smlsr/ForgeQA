import type { ApiError } from "@forge-qa/platform/http";
import type { Result } from "@forge-qa/platform/result";
import { useSession } from "@forge-qa/platform/react";
import { FieldShell } from "@forge-qa/ui/forms/field";
import { Button } from "@forge-qa/ui/primitives/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@forge-qa/ui/primitives/card";
import { Input } from "@forge-qa/ui/primitives/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@forge-qa/ui/primitives/tabs";
import { NavBrandMark } from "@forge-qa/ui/patterns/side-nav";
import { useForm } from "@tanstack/react-form";
import { getRouteApi, useRouter } from "@tanstack/react-router";
import { useEffect, useId, useState } from "react";
import { z } from "zod";
import { FIXTURE_TOKENS } from "../lib/dev-tokens";
import { safeRedirect } from "./login-search";
import { useConsoleEnvironment } from "./session-context";

const route = getRouteApi("/qa_/login");

/** The vendored tab styles key off `data-selected`, which this Base UI release does not set; aria-selected is always there. */
const SELECTED_TAB =
  "aria-selected:font-semibold aria-selected:text-foreground aria-selected:shadow-[inset_0_-2px_0_var(--fqa-primary)]";

const credentialSchema = z.object({ credential: z.string().trim().min(1, "Enter a value to continue.") });
const fixtureSchema = z.object({ credential: z.string().min(1, "Choose a token to continue.") });

type SignIn = (credential: string) => Promise<Result<void, ApiError>>;

function describeFailure(error: ApiError): string {
  if (error.kind === "Unauthorized") return "That credential was not accepted. Check it and try again.";
  if (error.kind === "Forbidden") return "That credential cannot open the console.";
  if (error.kind === "Network") return "The API could not be reached. Check the connection and try again.";
  return error.message;
}

export function LoginPage() {
  const session = useSession();
  const router = useRouter();
  const search = route.useSearch();
  const { session: consoleSession, config } = useConsoleEnvironment();
  const target = safeRedirect(search.redirect);

  useEffect(() => {
    if (session.status === "signed-in") router.history.replace(target);
  }, [session.status, router, target]);

  const finish: SignIn = async (credential) => {
    const result = await consoleSession.signInWithBearer(credential);
    if (result.ok) router.history.push(target);
    return result;
  };
  const finishWithKey: SignIn = async (apiKey) => {
    const result = await consoleSession.auth.signInWithApiKey(apiKey);
    if (result.ok) router.history.push(target);
    return result;
  };

  return (
    <div className="flex min-h-full flex-col items-center gap-6 bg-background px-4 py-12 text-foreground">
      <div className="flex items-center gap-2.5 text-[13px] font-semibold tracking-[.06em]">
        <NavBrandMark />
        FORGE-QA
      </div>
      <main className="flex w-full max-w-md flex-col gap-4">
        <Card>
          <CardHeader className="flex-col items-start">
            <CardTitle>Sign in</CardTitle>
            <CardDescription>Paste a Bearer token or an API key.</CardDescription>
          </CardHeader>
          <CardContent>
            <Tabs defaultValue="bearer">
              <TabsList aria-label="Credential type">
                <TabsTrigger value="bearer" className={SELECTED_TAB}>Bearer token</TabsTrigger>
                <TabsTrigger value="api-key" className={SELECTED_TAB}>API key</TabsTrigger>
              </TabsList>
              <TabsContent value="bearer" className="pt-3">
                <CredentialForm label="Bearer token" submitLabel="Sign in" onSubmit={finish} />
              </TabsContent>
              <TabsContent value="api-key" className="pt-3">
                <CredentialForm label="API key" submitLabel="Sign in with API key" onSubmit={finishWithKey} />
              </TabsContent>
            </Tabs>
          </CardContent>
        </Card>
        {config.fixtureTokens ? (
          <Card>
            <CardHeader className="flex-col items-start">
              <CardTitle>Fixture tokens</CardTitle>
              <CardDescription>Development only. Signs in with a seeded token from the local API.</CardDescription>
            </CardHeader>
            <CardContent>
              <FixtureForm onSubmit={finish} />
            </CardContent>
          </Card>
        ) : null}
      </main>
    </div>
  );
}

function useSignInForm(onSubmit: SignIn, schema: typeof credentialSchema, defaultValue: string) {
  const [failure, setFailure] = useState<string | null>(null);
  const form = useForm({
    defaultValues: { credential: defaultValue },
    validators: { onSubmit: schema },
    onSubmit: async ({ value }) => {
      setFailure(null);
      const result = await onSubmit(schema.parse(value).credential);
      if (!result.ok) setFailure(describeFailure(result.error));
    },
  });
  return { form, failure };
}

function FailureMessage({ message }: { message: string | null }) {
  return message === null ? null : (
    <p role="alert" className="border-l-2 border-fail bg-fail-soft px-2 py-1 text-xs text-fail">
      {message}
    </p>
  );
}

function CredentialForm({ label, submitLabel, onSubmit }: { label: string; submitLabel: string; onSubmit: SignIn }) {
  const { form, failure } = useSignInForm(onSubmit, credentialSchema, "");
  return (
    <form
      className="flex flex-col gap-3"
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        void form.handleSubmit();
      }}
    >
      <form.Field name="credential">
        {(field) => (
          <FieldShell field={field} label={label} required requiredLabel="required">
            {({ id, describedBy, invalid }) => (
              <Input
                id={id}
                name={field.name}
                type="password"
                autoComplete="off"
                spellCheck={false}
                value={field.state.value}
                onChange={(event) => field.handleChange(event.target.value)}
                onBlur={field.handleBlur}
                aria-invalid={invalid || undefined}
                aria-required
                {...(describedBy === undefined ? {} : { "aria-describedby": describedBy })}
              />
            )}
          </FieldShell>
        )}
      </form.Field>
      <FailureMessage message={failure} />
      <SubmitButton form={form} label={submitLabel} />
    </form>
  );
}

function FixtureForm({ onSubmit }: { onSubmit: SignIn }) {
  const { form, failure } = useSignInForm(onSubmit, fixtureSchema, FIXTURE_TOKENS[1]?.token ?? "");
  const hint = useId();
  return (
    <form
      className="flex flex-col gap-3"
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        void form.handleSubmit();
      }}
    >
      <form.Field name="credential">
        {(field) => (
          <FieldShell field={field} label="Fixture token">
            {({ id, describedBy, invalid }) => (
              <select
                id={id}
                name={field.name}
                value={field.state.value}
                onChange={(event) => field.handleChange(event.target.value)}
                onBlur={field.handleBlur}
                aria-invalid={invalid || undefined}
                aria-describedby={[describedBy, hint].filter(Boolean).join(" ")}
                className="h-8 w-full rounded-md border border-control bg-card px-2 text-[13px] text-foreground"
              >
                {FIXTURE_TOKENS.map((fixture) => (
                  <option key={fixture.token} value={fixture.token}>
                    {fixture.label}
                  </option>
                ))}
              </select>
            )}
          </FieldShell>
        )}
      </form.Field>
      <p id={hint} className="text-xs text-muted-foreground">
        Fixture tokens open the local mock API only.
      </p>
      <FailureMessage message={failure} />
      <SubmitButton form={form} label="Sign in with fixture token" />
    </form>
  );
}

function SubmitButton({ form, label }: { form: ReturnType<typeof useSignInForm>["form"]; label: string }) {
  return (
    <form.Subscribe selector={(state) => state.isSubmitting}>
      {(submitting: boolean) => (
        <Button type="submit" disabled={submitting} className="self-start">
          {submitting ? "Signing in…" : label}
        </Button>
      )}
    </form.Subscribe>
  );
}
