"""Keep the existing Pages site if the new backend is not ready for cutover."""
import json
import os
import urllib.error
import urllib.request

NEW_API_BASE = "https://api.ajazul.is-a.dev"
LEGACY_NEW_API_BASE = NEW_API_BASE + "/api/v1"
FRONTEND = "https://ajazul.is-a.dev"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def check_endpoint(opener, base, path, expected_status, expected_payload):
    url = base + path
    request = urllib.request.Request(url, headers={"Origin": FRONTEND, "Accept": "application/json"})
    try:
        try:
            response = opener.open(request, timeout=10)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            return (response.code == expected_status and
                    response.headers.get("Access-Control-Allow-Origin") == FRONTEND and
                    json.loads(response.read(4096)) == expected_payload)
    except (OSError, ValueError):
        return False


def ready_for_cutover(base):
    # Existing settings are unaffected. Validate the new domain before publishing
    # a Pages artifact that would direct browsers (and credentials) there.
    base = base.strip().rstrip("/")
    if base not in (NEW_API_BASE, LEGACY_NEW_API_BASE):
        return True
    opener = urllib.request.build_opener(NoRedirect())
    return (
        check_endpoint(opener, base, "/health", 200, {"status": "success"}) and
        check_endpoint(opener, base, "/admin/career/state", 401, {"error": "Valid access token required"})
    )


def main():
    if not ready_for_cutover(os.environ.get("API_BASE", "")):
        raise SystemExit("New backend failed HTTPS, API or CORS verification; existing Pages site retained.")
    print("API domain cutover check complete.")


if __name__ == "__main__":
    main()
