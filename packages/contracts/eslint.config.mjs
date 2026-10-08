import { base } from "@forge-qa/eslint-config/base";
import { boundaries } from "@forge-qa/eslint-config/boundaries";
import { contractsImportRestrictions } from "./eslint.restrictions.mjs";

export default [...base, ...boundaries(), ...contractsImportRestrictions];
