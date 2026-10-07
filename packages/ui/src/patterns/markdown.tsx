import { createElement, type ComponentProps } from "react";
import ReactMarkdown, { type Components } from "react-markdown";
import rehypeSanitize from "rehype-sanitize";
import { cn } from "../lib/cn";

export interface MarkdownProps extends Omit<ComponentProps<"div">, "children"> {
  source: string;
}

const REHYPE_PLUGINS = [rehypeSanitize];

/** react-markdown passes the hast node to every component; it must not reach the DOM. */
function withoutNode<P extends { node?: unknown }>(props: P): Omit<P, "node"> {
  const { node, ...rest } = props;
  void node;
  return rest;
}

function styled<T extends "h1" | "h2" | "h3" | "p" | "ul" | "ol" | "blockquote" | "code" | "pre">(Tag: T, base: string) {
  return function Styled(raw: ComponentProps<T> & { node?: unknown }) {
    const { className, ...props } = withoutNode(raw) as { className?: string };
    return createElement(Tag, { ...props, className: cn(base, className) });
  };
}

function MarkdownLink(raw: ComponentProps<"a"> & { node?: unknown }) {
  const { className, href, ...props } = withoutNode(raw);
  const external = typeof href === "string" && /^https?:/i.test(href);
  return (
    <a
      className={cn("text-primary underline underline-offset-2", className)}
      {...(href === undefined ? {} : { href })}
      {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
      {...props}
    />
  );
}

const components: Components = {
  h1: styled("h1", "mb-2 mt-3 text-lg font-semibold"),
  h2: styled("h2", "mb-1.5 mt-3 text-base font-semibold"),
  h3: styled("h3", "mb-1 mt-2 text-sm font-semibold"),
  p: styled("p", "my-2"),
  ul: styled("ul", "my-2 list-disc pl-5"),
  ol: styled("ol", "my-2 list-decimal pl-5"),
  blockquote: styled("blockquote", "my-2 border-l-2 border-border pl-3 text-muted-foreground"),
  code: styled("code", "rounded-sm bg-muted px-1 py-px font-mono text-xs"),
  pre: styled("pre", "my-2 overflow-auto rounded-md bg-muted p-2.5 font-mono text-xs"),
  a: MarkdownLink,
};

/** Renders Markdown with raw HTML dropped and URLs filtered: scripts, handlers and javascript: links never reach the DOM. */
export function Markdown({ source, className, ...props }: MarkdownProps) {
  return (
    <div className={cn("text-[13px] text-foreground", className)} {...props}>
      <ReactMarkdown rehypePlugins={REHYPE_PLUGINS} components={components}>
        {source}
      </ReactMarkdown>
    </div>
  );
}
