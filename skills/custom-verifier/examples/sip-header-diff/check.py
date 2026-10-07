#!/usr/bin/env python3
"""Compare the headers of two SIP messages.

Inputs (paths relative to this folder, from the runner):
  VERIFIER_INPUT_EXPECTED  the header set the acceptance criterion requires
  VERIFIER_INPUT_OBSERVED  the message the E2E run captured
Outputs (paths from the runner):
  VERIFIER_OUTPUT_JUNIT    one test case per expected header
  VERIFIER_OUTPUT_DIFF     {"missing": [], "changed": [], "unexpected": []}
Exit code: 0 when every expected header matches, 1 when something differs.
"""
import json
import os
import sys
from xml.sax.saxutils import escape, quoteattr


def headers(path):
    found = {}
    order = []
    with open(path, encoding="utf-8") as f:
        lines = f.read().splitlines()
    for line in lines[1:]:
        if not line.strip():
            break
        name, sep, value = line.partition(":")
        if not sep:
            continue
        key = name.strip().lower()
        if key not in found:
            found[key] = []
            order.append((key, name.strip()))
        found[key].append(value.strip())
    return found, order


def main():
    expected, expected_order = headers(os.environ["VERIFIER_INPUT_EXPECTED"])
    observed, _ = headers(os.environ["VERIFIER_INPUT_OBSERVED"])
    junit_path = os.environ.get("VERIFIER_OUTPUT_JUNIT", "out/results.xml")
    diff_path = os.environ.get("VERIFIER_OUTPUT_DIFF", "out/diff.json")

    diff = {"missing": [], "changed": [], "unexpected": []}
    cases = []
    for key, display in expected_order:
        want = expected[key]
        got = observed.get(key)
        if got is None:
            diff["missing"].append({"header": display, "expected": want})
            cases.append((display, "header is missing, expected %s" % json.dumps(want)))
        elif got != want:
            diff["changed"].append({"header": display, "expected": want, "observed": got})
            cases.append((display, "expected %s got %s" % (json.dumps(want), json.dumps(got))))
        else:
            cases.append((display, None))
    for key in sorted(observed):
        if key not in expected:
            diff["unexpected"].append({"header": key, "observed": observed[key]})

    for p in (junit_path, diff_path):
        os.makedirs(os.path.dirname(p) or ".", exist_ok=True)
    with open(diff_path, "w", encoding="utf-8") as f:
        json.dump(diff, f, indent=2, sort_keys=True)
        f.write("\n")

    failures = sum(1 for _, problem in cases if problem)
    with open(junit_path, "w", encoding="utf-8") as f:
        f.write('<?xml version="1.0" encoding="UTF-8"?>\n')
        f.write('<testsuite name="sip-header-diff" tests="%d" failures="%d">\n' % (len(cases), failures))
        for display, problem in cases:
            f.write('  <testcase classname="sip" name=%s time="0">' % quoteattr("header " + display))
            if problem:
                f.write("<failure message=%s/>" % quoteattr(problem))
            f.write("</testcase>\n")
        f.write("</testsuite>\n")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
