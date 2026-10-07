import unittest


class OrderTests(unittest.TestCase):
    def test_places(self):
        order = place(1)
        self.assertEqual(order.id, 1)
        self.assertTrue(order.ok)

    def test_rejects(self):
        with self.assertRaises(ValueError):
            place(-1)
