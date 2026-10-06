import { parseRun } from "@forge-qa/contracts/run";
import { Button } from "@forge-qa/ui/button";
import { http } from "@forge-qa/platform/http";
import { describeRun } from "./describe";

export const main = [parseRun, Button, http, describeRun];
