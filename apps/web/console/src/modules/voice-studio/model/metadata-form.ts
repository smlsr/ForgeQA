import { useForm } from "@tanstack/react-form";
import { z } from "zod";
import type { Metadata } from "./wire";

const LANGUAGE_TAG = /^([A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*)?$/;

export const metadataSchema = z.object({
  name: z.string().trim().min(1, "Name is required"),
  acIds: z.string(),
  callerLanguage: z.string().regex(LANGUAGE_TAG, "Use a language tag such as en-US"),
  agentLanguage: z.string().regex(LANGUAGE_TAG, "Use a language tag such as en-US"),
  route: z.string().min(1, "Pick a route"),
});

/** The metadata form of one editor: name, ACs, languages and route, validated as the user types. */
export function useMetadataForm(defaultValues: Metadata, onSubmit: (values: Metadata) => Promise<void> | void) {
  return useForm({
    defaultValues,
    validators: { onChange: metadataSchema, onSubmit: metadataSchema },
    onSubmit: ({ value }) => onSubmit(value),
  });
}

export type MetadataForm = ReturnType<typeof useMetadataForm>;
