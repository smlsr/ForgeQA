---
area: general
ticket: P-010
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Compose containers cannot reach each other on a runner whose iptables FORWARD policy is DROP

**Pattern.** On the cloud runner `docker compose up` reported every container healthy, yet the Dapr sidecars failed with `init timeout for component qa-bus (pubsub.redis/v1) exceeded after 5s`. `redis-cli -h redis ping` from a second container timed out. `iptables-legacy -S` showed `-P FORWARD DROP` with rules only for `docker0`, so traffic on user-defined bridges was dropped; published ports to the host still worked, which hid the problem.

**Rule.** Before debugging a component or a sidecar that cannot reach its backend, test container to container reachability with `docker run --rm --network <net> redis:7.4.1 redis-cli -h redis ping`. On a runner with a DROP policy add `sudo iptables-legacy -I FORWARD 1 -j ACCEPT` for the test and delete it afterwards; do not change compose files to work around it.

**Check.** The `redis-cli -h redis ping` command above prints `PONG` before any sidecar log is read.
