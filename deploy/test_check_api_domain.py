import io
import json
import unittest
import urllib.error
from unittest.mock import patch

import check_api_domain as check


class Response(io.BytesIO):
    def __init__(self, status, payload, origin=check.FRONTEND):
        super().__init__(json.dumps(payload).encode())
        self.code = status
        self.headers = {"Access-Control-Allow-Origin": origin}


class CutoverTests(unittest.TestCase):
    def test_previous_and_local_settings_unchanged(self):
        with patch.object(check.urllib.request, "build_opener") as opener:
            for base in ("", "https://ajazul-api.duckdns.org/api/v1"):
                self.assertTrue(check.ready_for_cutover(base))
            opener.assert_not_called()

    def test_new_domain_requires_public_health_and_protected_route(self):
        with patch.object(check.urllib.request, "build_opener") as opener:
            open_request = opener.return_value.open
            open_request.side_effect = [
                Response(200, {"status": "success"}),
                urllib.error.HTTPError(check.NEW_API_BASE + "/admin/career/state", 401, "Unauthorized",
                                       {"Access-Control-Allow-Origin": check.FRONTEND},
                                       io.BytesIO(b'{"error":"Valid access token required"}')),
            ]
            self.assertTrue(check.ready_for_cutover(check.NEW_API_BASE + "/"))
            self.assertEqual([c.args[0].full_url for c in open_request.call_args_list],
                             [check.NEW_API_BASE + "/health", check.NEW_API_BASE + "/admin/career/state"])
            for call in open_request.call_args_list:
                self.assertEqual(call.args[0].get_header("Origin"), check.FRONTEND)

    def test_bad_tls_http_or_cors_blocks_cutover(self):
        for response in (OSError("TLS failed"), Response(302, {}),
                         Response(503, {"status": "success"}),
                         Response(200, {"status": "success"}, "https://wrong.example"),
                         Response(200, {"status": "wrong"})):
            with patch.object(check.urllib.request, "build_opener") as opener:
                opener.return_value.open.side_effect = [response]
                self.assertFalse(check.ready_for_cutover(check.NEW_API_BASE))

    def test_unprotected_admin_blocks_cutover(self):
        with patch.object(check.urllib.request, "build_opener") as opener:
            opener.return_value.open.side_effect = [
                Response(200, {"status": "success"}),
                Response(200, {"error": "Valid access token required"}),
            ]
            self.assertFalse(check.ready_for_cutover(check.NEW_API_BASE))


if __name__ == "__main__":
    unittest.main()
