const util = require("./util");
import { Panel } from "./panel.js";

class OrderService {
  total(cents) {
    return applyTax(cents);
  }
}

function applyTax(c) {
  return c + 1;
}

const fmt = (c) => applyTax(c);

module.exports = { OrderService, applyTax, fmt };
