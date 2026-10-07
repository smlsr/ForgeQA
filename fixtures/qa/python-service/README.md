# python-service

Python API under test: pytest-unit and python-api-pytest runs.

- Stack: Python 3.12, FastAPI, pytest.
- Health: http://localhost:8000/docs.
- Intentional bug: FIXTURE_BUG=1 removes the gold-tier discount: the test tagged `@ac AC-1` fails.
- Flaky test: set `FIXTURE_FLAKY=1` and the flaky test fails its first attempt and passes the retry (marker file in the temp directory).
- Bug branch: `bug/*` branches of this fixture are simulated by `FIXTURE_BUG=1`, so one checkout covers the PASS and FAIL paths.

Run it: `make run` serves http://localhost:8000/docs; `docker compose up -d --wait`.
Test it: `make test` (pytest); one test: `PYTHONPATH=.deps python3 -m pytest -k ac4`.

`make selftest-pass` runs the tests without the bug and must succeed; `make selftest-bug` runs them with `FIXTURE_BUG=1` and must fail.
Project configuration for FORGE-QA lives in `.forge/qa/`. Everything here is synthetic; there are no secrets.
