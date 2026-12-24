"""One-time desktop setup for ID7M. This does not enable tracking or read Gmail."""

import argparse
import json
import logging
import os
from pathlib import Path
import re
import sys

SCOPE = "https://www.googleapis.com/auth/gmail.readonly"
OUTPUT = Path.home() / ".id7m-gmail.env"


def desktop_client(source):
    raw = json.loads(source.read_text(encoding="utf-8"))
    client = raw["installed"]
    if not client["client_id"].endswith(".apps.googleusercontent.com"):
        raise ValueError("Invalid Google desktop client")
    return {
        "installed": {
            "client_id": client["client_id"],
            "client_secret": client["client_secret"],
            "auth_uri": "https://accounts.google.com/o/oauth2/v2/auth",
            "token_uri": "https://oauth2.googleapis.com/token",
        }
    }


def request_grant(config, flow_type):
    flow = flow_type.from_client_config(
        config, [SCOPE], autogenerate_code_verifier=True
    )
    credentials = flow.run_local_server(
        host="127.0.0.1",
        port=0,
        prompt="consent",
        timeout_seconds=180,
        authorization_prompt_message="Complete Google consent in the browser.",
        success_message="Return to the terminal to check the result. You can close this tab.",
    )
    scopes = getattr(credentials, 'granted_scopes', None) or credentials.scopes
    if not scopes or set(scopes) != {SCOPE} or not credentials.refresh_token:
        raise ValueError("Expected an offline Gmail read-only grant")
    return credentials.refresh_token


def authorize(config):
    from google_auth_oauthlib.flow import InstalledAppFlow

    return request_grant(config, InstalledAppFlow)


def save_config(destination, config, token):
    fields = {
        "CAREER_GMAIL_CLIENT_ID": config["installed"]["client_id"],
        "CAREER_GMAIL_CLIENT_SECRET": config["installed"]["client_secret"],
        "CAREER_GMAIL_REFRESH_TOKEN": token,
    }
    for value in fields.values():
        if not re.fullmatch(r"[A-Za-z0-9._~+/=-]+", value):
            raise ValueError("Invalid credential format")
    descriptor = os.open(destination, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    try:
        with os.fdopen(descriptor, "w", encoding="utf-8", newline="\n") as stream:
            for name, value in fields.items():
                stream.write(f"{name}={value}\n")
    except BaseException:
        destination.unlink(missing_ok=True)
        raise


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("client_json", type=Path, help="Desktop OAuth client JSON from Google")
    args = parser.parse_args()
    if OUTPUT.exists():
        print("A setup file already exists in your home folder. Move it securely first.")
        return 1
    # Authorization codes and tokens must never appear in HTTP debug logs.
    logging.disable(logging.CRITICAL)
    try:
        config = desktop_client(args.client_json)
        token = authorize(config)
        save_config(OUTPUT, config, token)
    except ImportError:
        print("Install google-auth-oauthlib using the README instructions.")
        return 1
    except (Exception, KeyboardInterrupt):
        print("Setup failed or was cancelled. Check your desktop OAuth client and consent.")
        return 1
    print("Created .id7m-gmail.env in your home folder. Keep it private.")
    print("Transfer the settings securely during release. Tracking remains off until enabled.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
