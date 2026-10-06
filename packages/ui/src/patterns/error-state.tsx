import type { ReactNode } from "react";
import { Button } from "../primitives/button";
import { StateBlock, type StateBlockProps } from "./empty-state";

export interface ErrorStateProps extends Omit<StateBlockProps, "action" | "title"> {
  title: string;
  /** The message from the API error, {code,message}. */
  message: string;
  code?: string;
  retryLabel: string;
  onRetry: () => void;
  extra?: ReactNode;
}

/** Message from the API plus Retry. role="alert" announces it to assistive technology. */
export function ErrorState({ title, message, code, retryLabel, onRetry, extra, ...props }: ErrorStateProps) {
  return (
    <StateBlock
      data-state="error"
      role="alert"
      title={title}
      description={message}
      action={
        <Button variant="outline" onClick={onRetry}>
          {retryLabel}
        </Button>
      }
      {...props}
    >
      {code ? <code className="rounded-sm bg-muted px-1.5 py-px font-mono text-[11px]">{code}</code> : null}
      {extra}
    </StateBlock>
  );
}
