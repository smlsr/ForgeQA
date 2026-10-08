import { Panel } from "./panel";
import util from "../util";

export interface Order {
  id: string;
}

export type Id = string;

export class OrderService {
  total(cents: number): number {
    return applyTax(cents);
  }
}

export function applyTax(c: number): number {
  return c + 1;
}

export const fmt = (c: number) => applyTax(c);
