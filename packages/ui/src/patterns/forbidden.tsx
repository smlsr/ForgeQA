import { StateBlock, type StateBlockProps } from "./empty-state";

export type ForbiddenProps = StateBlockProps;

/** 403: your role cannot do this. */
export function Forbidden(props: ForbiddenProps) {
  return <StateBlock data-state="forbidden" {...props} />;
}
