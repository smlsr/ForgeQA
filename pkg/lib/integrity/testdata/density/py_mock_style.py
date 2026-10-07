from unittest import mock


def test_calls(service):
    handler = mock.Mock()
    service.run(handler)
    handler.assert_called_once()
    handler.assert_called_with(1)


def test_helper_style(service):
    assert_delivered(service)
    value = service.value  # assert inside a comment is ignored
