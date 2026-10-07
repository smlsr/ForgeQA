import os

DISCOUNTS = {"gold": 10, "silver": 5}


def price(tier: str, cents: int) -> int:
    """Price in cents after the tier discount. FIXTURE_BUG=1 simulates the bug/no-gold-discount branch."""
    if cents < 0:
        raise ValueError("cents must not be negative")
    percent = DISCOUNTS.get(tier, 0)
    if os.environ.get("FIXTURE_BUG") == "1" and tier == "gold":
        percent = 0
    return cents - cents * percent // 100
