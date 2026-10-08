import { StateBlock, type StateBlockProps } from "./empty-state";

export type NotFoundInProjectProps = StateBlockProps;

/** Cross-project 404: the object exists elsewhere or not at all, and the page says only "not found in this project". */
export function NotFoundInProject(props: NotFoundInProjectProps) {
  return <StateBlock data-state="not-found" {...props} />;
}
