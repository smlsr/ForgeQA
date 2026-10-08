import { createFileRoute } from "@tanstack/react-router";
import { LoginPage } from "../app/login";
import { loginSearchSchema } from "../app/login-search";

export const Route = createFileRoute("/qa_/login")({
  validateSearch: loginSearchSchema,
  component: LoginPage,
});
