import { createFileRoute } from "@tanstack/react-router";
import { ArtifactSourcesScreen } from "../modules/voice-studio/components/artifact-sources-screen";
import { sourcesSearchSchema } from "../modules/voice-studio/model/search";

export const Route = createFileRoute("/qa/voice/artifact-sources")({
  validateSearch: sourcesSearchSchema,
  component: ArtifactSourcesScreen,
});
