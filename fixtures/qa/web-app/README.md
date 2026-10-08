# web-app

Browser UI under test: playwright-ui, axe, lostpixel and screen recording runs.

- Stack: React 18 + Vite 5, three routes (`/`, `/settings`, `/orders`), one shared `Panel` component.
- Health: http://localhost:5173/.
- Intentional bug: FIXTURE_BUG=1 ships an `<img>` without alt text on `/settings` (one axe `image-alt` violation).
- Flaky test: set `FIXTURE_FLAKY=1` and the flaky test fails its first attempt and passes the retry (marker file in the temp directory).
- Bug branch: `bug/*` branches of this fixture are simulated by `FIXTURE_BUG=1`, so one checkout covers the PASS and FAIL paths.

Run it: `make run` serves http://localhost:5173; `docker compose up -d --wait`.
Test it: `make test` (vitest run); one test: `npx vitest run -t "AC-5"`.

`make selftest-pass` runs the tests without the bug and must succeed; `make selftest-bug` runs them with `FIXTURE_BUG=1` and must fail.
Project configuration for FORGE-QA lives in `.forge/qa/`. Everything here is synthetic; there are no secrets.
