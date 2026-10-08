# MEMORY

## purpose
Python API under test: pytest-unit and python-api-pytest runs.

## services
- python-service: Python 3.12, FastAPI, pytest. Port 8000.

## build_run
- Build: `make build`. Run: `make run` serves http://localhost:8000/docs; `docker compose up -d --wait`.

## test_commands
- `make test` (pytest); one test: `PYTHONPATH=.deps python3 -m pytest -k ac4`.

## environments
- local-compose: `http://localhost:8000`, healthcheck `http://localhost:8000/docs`.

## known_flakes
- The flaky test fails its first attempt when `FIXTURE_FLAKY=1` and passes the retry.

## do_not
- Never edit files outside the writeScope in qa.yaml.
