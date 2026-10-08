import { Button } from "@forge-qa/ui/primitives/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@forge-qa/ui/primitives/dialog";
import { TextField } from "@forge-qa/ui/forms/text-field";
import { useForm } from "@tanstack/react-form";
import { useState } from "react";
import { z } from "zod";
import { useRequestVoiceRoute } from "../../../api/voice";
import { findingsFromError } from "../model/lint";
import { splitList } from "../model/wire";

export interface RouteRequestDefaults {
  dest: string;
  features: string[];
  languages: string[];
}

export interface RouteRequestDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  defaults: RouteRequestDefaults;
}

const schema = z
  .object({
    dest: z.string().trim().min(1, "Name the route user the dev team should add"),
    features: z.string(),
    flags: z.string(),
    languages: z.string(),
    reason: z.string(),
  })
  .refine((value) => splitList(value.features).length + splitList(value.flags).length + splitList(value.languages).length > 0, {
    message: "List at least one feature, flag or language",
    path: ["features"],
  });

/** Asks the dev team for a route nobody has (`POST /v1/voice/route-requests`), pre-filled from the scenario. */
export function RouteRequestDialog({ open, onOpenChange, defaults }: RouteRequestDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel="Close route request" aria-label="Route request">
        <RouteRequestForm defaults={defaults} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  );
}

function RouteRequestForm({ defaults, onDone }: { defaults: RouteRequestDefaults; onDone: () => void }) {
  const request = useRequestVoiceRoute();
  const [sent, setSent] = useState<string | undefined>(undefined);
  const [problem, setProblem] = useState<string | undefined>(undefined);
  const form = useForm({
    defaultValues: { dest: defaults.dest, features: defaults.features.join(", "), flags: "", languages: defaults.languages.join(", "), reason: "" },
    validators: { onChange: schema, onSubmit: schema },
    onSubmit: async ({ value }) => {
      setProblem(undefined);
      try {
        const answer = (await request.mutateAsync({
          dest: value.dest.trim(),
          features: splitList(value.features),
          flags: splitList(value.flags),
          languages: splitList(value.languages),
          reason: value.reason.trim(),
        })) as { id?: unknown } | undefined;
        setSent(typeof answer?.id === "string" ? answer.id : "");
      } catch (failure) {
        const details = (failure as { details?: unknown; message?: string }).details;
        setProblem(findingsFromError(details)[0]?.message ?? (failure as { message?: string }).message ?? "The request was not sent.");
      }
    },
  });
  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        void form.handleSubmit();
      }}
    >
      <DialogHeader>
        <DialogTitle>Route request</DialogTitle>
        <DialogDescription>Ask the dev team to add a test route. The request lists what the scenario needs and goes to the approvals inbox.</DialogDescription>
      </DialogHeader>
      {sent === undefined ? (
        <div className="flex flex-col gap-3">
          <form.Field name="dest">{(field) => <TextField field={field} label="Route user" required requiredLabel="(required)" description="The dest the dev team should add, for example 12345-ja." />}</form.Field>
          <form.Field name="features">{(field) => <TextField field={field} label="Features" description="Comma-separated, for example translation, dlp." />}</form.Field>
          <form.Field name="flags">{(field) => <TextField field={field} label="Flags" description="Server flags the route needs, comma-separated." />}</form.Field>
          <form.Field name="languages">{(field) => <TextField field={field} label="Languages" description="Comma-separated language subtags." />}</form.Field>
          <form.Field name="reason">{(field) => <TextField field={field} label="Reason" />}</form.Field>
          {problem === undefined ? null : (
            <p role="alert" className="border-l-2 border-fail bg-fail-soft px-2 py-1 text-xs text-fail">
              {problem}
            </p>
          )}
        </div>
      ) : (
        <p role="status" className="text-[13px]">
          Route request sent{sent === "" ? "" : ` (${sent})`}. It is in the approvals inbox.
        </p>
      )}
      <DialogFooter>
        {sent === undefined ? (
          <>
            <Button type="button" variant="outline" onClick={onDone}>
              Cancel
            </Button>
            <Button type="submit" disabled={request.isPending}>
              Send request
            </Button>
          </>
        ) : (
          <Button type="button" onClick={onDone}>
            Done
          </Button>
        )}
      </DialogFooter>
    </form>
  );
}
