"""Offline checks for the Gmail setup helper. No credentials or network needed."""

import contextlib
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock, patch

import id7m_gmail_setup as setup


class SetupTest(unittest.TestCase):
    def test_scope_and_loopback(self):
        flow_type = Mock()
        run = flow_type.from_client_config.return_value.run_local_server
        run.return_value.granted_scopes = [setup.SCOPE]
        run.return_value.refresh_token = "test-token"
        self.assertEqual(setup.request_grant({}, flow_type), "test-token")
        flow_type.from_client_config.assert_called_once_with(
            {}, [setup.SCOPE], autogenerate_code_verifier=True
        )
        self.assertEqual(run.call_args.kwargs["host"], "127.0.0.1")
        self.assertEqual(run.call_args.kwargs["port"], 0)
        run.return_value.granted_scopes = [setup.SCOPE, "unexpected"]
        with self.assertRaises(ValueError):
            setup.request_grant({}, flow_type)
        run.return_value.granted_scopes = [setup.SCOPE]
        run.return_value.refresh_token = None
        with self.assertRaises(ValueError):
            setup.request_grant({}, flow_type)

    def test_private_file_without_stdout_or_overwrite(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "client.json"
            path.write_text(json.dumps({"installed": {
                "client_id": "fixture.apps.googleusercontent.com",
                "client_secret": "fake-secret",
                "token_uri": "https://example.invalid/",
            }}), encoding="utf-8")
            config = setup.desktop_client(path)
            self.assertEqual(config["installed"]["token_uri"], "https://oauth2.googleapis.com/token")
            dest = Path(tmp) / "test.env"
            output = io.StringIO()
            with patch.object(setup, "OUTPUT", dest), patch.object(setup, "authorize", return_value="fixture/token"), patch("sys.argv", ["setup", str(path)]), patch("logging.disable"), contextlib.redirect_stdout(output):
                self.assertEqual(setup.main(), 0)
                self.assertEqual(setup.main(), 1)
            self.assertNotIn("fake-secret", output.getvalue())
            self.assertNotIn("fixture/token", output.getvalue())
            self.assertEqual(len(dest.read_text(encoding="utf-8").splitlines()), 3)
            if os.name == "posix":
                self.assertEqual(dest.stat().st_mode & 0o777, 0o600)
            with self.assertRaises(FileExistsError):
                setup.save_config(dest, config, "another")
            dest.unlink()
            with self.assertRaises(ValueError):
                setup.save_config(dest, config, "unsafe\nOTHER_VAR=bad")
            self.assertFalse(dest.exists())


if __name__ == "__main__":
    unittest.main()
