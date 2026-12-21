import unittest
from server import validate

class ValidationTests(unittest.TestCase):
    def test_valid(self):
        self.assertEqual(validate({"text":" hello ","language":"en-IN"}),("hello","en-IN"))
    def test_invalid(self):
        for payload in [{},{"text":"x","language":"bad"},{"text":"a"*1201,"language":"hi-IN"},{"text":"x","language":"en-IN","url":"bad"}]:
            with self.assertRaises(ValueError):
                validate(payload)

if __name__ == "__main__":
    unittest.main()
