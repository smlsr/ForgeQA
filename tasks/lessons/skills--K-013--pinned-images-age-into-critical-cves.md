---
area: skills
ticket: K-013
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Decide what a vulnerability gate blocks on before you pin base images and tools

**Pattern.** The plan was "trivy fails on any Critical". The first real scan of images pinned to older bases and tool versions listed 2 to 119 Criticals per image, most inside third-party tools (Go stdlib of an end-of-life Go line, npm and pip packages) that the ticket itself pins. A gate that is red on day one is not a gate.

**Rule.** Scan the first build before writing the gate. Block on what the image owner can fix in the same change: Critical OS-package CVEs that have a fix (`--ignore-unfixed --pkg-types os`, with `apt-get upgrade` in each OS stage). Print the rest in a non-blocking pass and record the policy in the technical page. Put the lock widening for the scan target, the CI files and the resolver in the first plan, not after the alarm.

**Check.** `make images && make images-scan` exits 0 on a clean tree and exits 1 for `SCAN_REFS=alpine:3.7`.
