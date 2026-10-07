import pytest


def test_total(client):
    """assert this docstring is ignored"""
    total = client.total()
    assert total == 3
    assert client.count() > 0, "count"


def test_multiline(
    client,
    other,
):
    with pytest.raises(KeyError):
        client.get("x")


class TestGroup:
    def test_nested(self):
        # assert in a comment
        assert 1 == 1
