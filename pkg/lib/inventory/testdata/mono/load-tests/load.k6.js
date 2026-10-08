import http from "k6/http";
import { check } from "k6";

export default function () {
  check(http.get("http://localhost/orders"), { ok: (r) => r.status === 200 });
}
