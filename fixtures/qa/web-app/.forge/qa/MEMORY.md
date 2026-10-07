# MEMORY

## purpose
Browser UI under test: playwright-ui, axe, lostpixel and screen recording runs.

## services
- web-app: React 18 + Vite 5, three routes (`/`, `/settings`, `/orders`), one shared `Panel` component. Port 5173.

## build_run
- Build: `make build`. Run: `make run` serves http://localhost:5173; `docker compose up -d --wait`.

## test_commands
- `make test` (vitest run); one test: `npx vitest run -t "AC-5"`.

## environments
- local-compose: `http://localhost:5173`, healthcheck `http://localhost:5173/`.

## known_flakes
- The flaky test fails its first attempt when `FIXTURE_FLAKY=1` and passes the retry.

## do_not
- Never edit files outside the writeScope in qa.yaml.
