import { server } from "@forge-qa/testing/msw";
import { main } from "./main";

export const suite = [server, main];
