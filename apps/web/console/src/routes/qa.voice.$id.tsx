import { createFileRoute } from "@tanstack/react-router";
import { ScenarioEditorScreen } from "../modules/voice-studio/components/scenario-editor";
import { editorSearchSchema } from "../modules/voice-studio/model/search";

export const Route = createFileRoute("/qa/voice/$id")({
  validateSearch: editorSearchSchema,
  component: ScenarioEditorScreen,
});
