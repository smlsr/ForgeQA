import { createFileRoute } from "@tanstack/react-router";
import { ScenarioListScreen } from "../modules/voice-studio/components/scenario-list";
import { listSearchSchema } from "../modules/voice-studio/model/search";

export const Route = createFileRoute("/qa/voice/")({
  validateSearch: listSearchSchema,
  component: ScenarioListScreen,
});
