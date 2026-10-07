import { base } from "@forge-qa/eslint-config/base";
import { boundaries } from "@forge-qa/eslint-config/boundaries";

export default [...base, ...boundaries(), { ignores: ["test/fixtures/**"] }];
