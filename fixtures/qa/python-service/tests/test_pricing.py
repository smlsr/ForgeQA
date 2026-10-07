import os
import tempfile
from pathlib import Path

import pytest
from fastapi.testclient import TestClient

from app.main import app
from app.pricing import price

client = TestClient(app)


def test_ac1_gold_tier_gets_ten_percent_off():  # @ac AC-1
    assert price("gold", 100) == 90


def test_ac2_unknown_tier_pays_full_price():  # @ac AC-2
    assert price("bronze", 100) == 100


def test_ac3_negative_amount_is_rejected():  # @ac AC-3
    with pytest.raises(ValueError):
        price("gold", -1)
    assert client.get("/price/gold", params={"cents": -1}).status_code == 422


def test_ac4_price_endpoint_returns_the_discounted_price():  # @ac AC-4
    body = client.get("/price/silver", params={"cents": 200}).json()
    assert body == {"tier": "silver", "cents": 200, "price": 190}


def test_ac5_docs_and_healthz_respond():  # @ac AC-5
    assert client.get("/docs").status_code == 200
    assert client.get("/healthz").json() == {"status": "ok"}


def test_flaky_fails_first_attempt_when_enabled():
    if os.environ.get("FIXTURE_FLAKY") != "1":
        pytest.skip("set FIXTURE_FLAKY=1 to enable the flaky test")
    marker = Path(tempfile.gettempdir()) / "python-service-flaky.marker"
    if not marker.exists():
        marker.touch()
        pytest.fail("first attempt fails by design; the retry passes")
    marker.unlink()
