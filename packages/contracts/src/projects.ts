import { type z } from "zod";
import { createProjectResponse } from "./generated/projects";

export * from "./generated/projects";

export const ProjectSchema = createProjectResponse;

export type Project = z.infer<typeof ProjectSchema>;
