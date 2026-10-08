import { createFileRoute } from "@tanstack/react-router";
import { RoutesScreen } from "../modules/voice-studio/components/routes-screen";
import { routesSearchSchema } from "../modules/voice-studio/model/search";

export const Route = createFileRoute("/qa/voice/routes")({
  validateSearch: routesSearchSchema,
  component: RoutesScreen,
});
