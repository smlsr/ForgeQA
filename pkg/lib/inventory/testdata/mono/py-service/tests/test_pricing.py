import pytest

from app.pricing import price


def test_gold_tier_gets_ten_percent_off():  # @ac AC-1
    assert price("gold", 100) == 90


# @ac AC-2
@pytest.mark.slow
def test_unknown_tier_pays_full_price():
    assert price("bronze", 100) == 100


class TestRefunds:
    def test_refund_is_negative(self):
        """AC-3: refunds are negative."""
        assert price("gold", -1) < 0
