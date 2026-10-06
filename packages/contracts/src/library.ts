import { type z } from "zod";
import { getLibraryResponse } from "./generated/library";

export * from "./generated/library";

export const TestAssetSchema = getLibraryResponse.shape.items.element;

export type TestAsset = z.infer<typeof TestAssetSchema>;
