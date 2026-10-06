import { base } from "@forge-qa/eslint-config/base";
import { boundaries } from "@forge-qa/eslint-config/boundaries";
import { react } from "@forge-qa/eslint-config/react";
import { platformImportRestrictions } from "./eslint.restrictions.mjs";

export default [...base, ...react, ...boundaries(), ...platformImportRestrictions];
