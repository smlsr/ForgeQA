import { useSession } from "@forge-qa/platform/react";
import { buttonVariants } from "@forge-qa/ui/primitives/button";
import { EmptyState } from "@forge-qa/ui/patterns/empty-state";
import { Loading } from "@forge-qa/ui/patterns/loading";
import { useRouter } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { isSkillEnabled, useSkills } from "../../../api/skills";
import { VOICE_SKILL_KEY } from "../../../app/nav";
import { ErrorView } from "../../../app/error-view";

/**
 * Every voice screen renders inside this gate. Until the project's skills are known it shows a loading
 * state; with `twoway-voice-e2e` off it shows the disabled page and never mounts the screen, so no voice
 * request is sent. The nav item is hidden by the shell for the same skill.
 */
export function VoiceGate({ children }: { children: ReactNode }) {
  const { projectId } = useSession();
  const skills = useSkills(projectId);
  if (skills.isPending) return <Loading label="Checking the Voice skill" rows={3} />;
  if (skills.isError) return <ErrorView error={skills.error} onRetry={() => void skills.refetch()} />;
  if (!isSkillEnabled(skills.data, VOICE_SKILL_KEY)) return <SkillDisabled />;
  return <>{children}</>;
}

export function SkillDisabled() {
  const router = useRouter();
  return (
    <EmptyState
      data-state="skill-disabled"
      title="Voice testing is off for this project"
      description="The twoway-voice-e2e skill is not enabled, so the Voice Scenario Studio is hidden. Enable the skill to author and run voice scenarios."
      action={
        <a
          href="/qa/skills"
          className={buttonVariants()}
          onClick={(event) => {
            event.preventDefault();
            router.history.push("/qa/skills");
          }}
        >
          Enable the Voice skill
        </a>
      }
    />
  );
}
