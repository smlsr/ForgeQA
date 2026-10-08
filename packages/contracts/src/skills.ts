import { type z } from "zod";
import { patchSkillsBySkillKeyResponse } from "./generated/skills";

export * from "./generated/skills";

export const ProjectSkillSchema = patchSkillsBySkillKeyResponse;

export type ProjectSkill = z.infer<typeof ProjectSkillSchema>;
