import { base } from "@forge-qa/eslint-config/base";
import { boundaries } from "@forge-qa/eslint-config/boundaries";
import { react } from "@forge-qa/eslint-config/react";

export default [...base, ...react, ...boundaries()];
