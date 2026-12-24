# Admin API authentication

Public portfolio endpoints remain public. Only admin APIs require a JWT with the
`admin` role. No user registration or default credentials are provided. The portfolio footer
links to a public login shell; its dashboard API remains admin-only.

All authentication and authorization code lives in `backend/auth.go`. The Gin
routes in `routes.go` use the named `Authenticate` and `Authorize` methods.

## Configure locally (PowerShell)

Install Go 1.25 or newer. From the repository directory:

```powershell
cd backend
go mod download
go run ./cmd/adminsetup
```

Enter the admin password twice when prompted. The utility generates a bcrypt
password hash and a random 256-bit signing secret. Keep both values private.

Set your environment values in the same PowerShell window:

```powershell
$env:ADMIN_EMAIL = 'your-admin-email@example.com'
$env:ADMIN_PASSWORD_HASH = '<generated bcrypt hash>'
$env:JWT_SECRET = '<generated base64 secret>'
go run .
```

Replace the placeholders with the actual generated values. Single quotes keep
the dollar signs in the bcrypt hash intact. The Go server reads environment
variables; it does not automatically load .env files. Never commit credentials.

If auth configuration is missing or invalid, public APIs continue to work and
login returns HTTP 503. Invalid credentials return 401. Client login also requires
the separate Basic Auth configuration below. Both login routes share a separate
process-wide rate limit of eight requests per minute.

## Configure Basic Auth for Postman and private clients

`POST /api/v1/auth/login` now requires a dedicated API client username and
password in addition to the existing admin email and password in the JSON body.
No static client credentials belong in frontend JavaScript. The browser uses
`POST /api/v1/auth/tab/login` with the existing admin email and password and
keeps its normal tab renewal and Bearer/role checks.

Create a separate random 32-byte client password on a trusted machine with
`openssl rand -hex 32` (or `py -c "import secrets; print(secrets.token_hex(32))"`
in Windows PowerShell). Save it privately in Postman's local variables or a
password manager. Do not reuse the admin password. Configure these settings in
the backend process environment (production: the protected
`/etc/portfolio/portfolio.env` file, edit with `sudoedit`):

```ini
API_BASIC_USERNAME=postman
API_BASIC_PASSWORD=<your generated 64-character hex secret>
```

For local testing, set the same two environment variables with PowerShell's
`$env:API_BASIC_USERNAME` and `$env:API_BASIC_PASSWORD` before launching Go.
Values are read on process start. Configure them before your approved combined
backend release. Restart only as part of that release or an authorized config
change. Missing or invalid settings disable only the client login (HTTP 503).
Missing, malformed or incorrect Basic credentials return HTTP 401 with a Basic
challenge and `Cache-Control: no-store`. Failed attempts count toward the same
8-per-minute process-wide login limit as browser logins. Use HTTPS in production.

This is an extra gate on the client login, not an additional requirement for
browser-issued JWTs or a restriction to a particular client application. Anyone
with valid admin credentials may still use the browser tab-login API from an
HTTP client. Public portfolio endpoints remain public. Requests to protected
APIs must still use Bearer JWTs, and admin routes require the admin role.

## Test in Postman

Use the new backend hostname after completing [API domain migration](../deploy/API_DOMAIN.md).
Until its HTTPS and frontend cutover checks pass, continue using
`https://ajazul-api.duckdns.org/api/v1` with the same endpoint paths.

1. POST `https://api.ajazul.is-a.dev/api/v1/auth/login` (or
   `http://localhost:8080/api/v1/auth/login` for local development). Choose
   Authorization → Basic Auth and use the API client username and generated
   API password. Set Content-Type to application/json and enter the existing
   admin email and password in the raw JSON body.
   A request using No Auth should return 401 once configured.
   If the optional Nginx `/auth/login` alias has been installed, it has the
   same requirements.
2. Copy the returned `access_token` in a private local variable. Set Postman
   Authorization → Bearer Token for subsequent protected API requests.
3. GET `https://api.ajazul.is-a.dev/api/v1/auth/me` to view the authenticated email
   and role.
4. GET `https://api.ajazul.is-a.dev/api/v1/admin/overview` to view the protected
   operational summary, or GET `https://api.ajazul.is-a.dev/api/v1/admin/agent`
   to view the private agent dashboard status.
5. POST `https://api.ajazul.is-a.dev/api/v1/auth/logout` with the same bearer token
   to revoke it. The next authenticated request with that token returns 401.

Do not include a role in the login body. The server assigns the role.
Authentication verifies HS256, issuer, audience, subject, expiration and JWT ID.
Authorization independently checks the role. Missing, invalid or expired tokens
return 401; a valid token without the required role returns 403.

## Deployment

Use HTTPS for every authenticated production request. Configure the environment
variables on the EC2 backend, not in the GitHub Pages repository or frontend.
Never store the JWT in a URL, commit a token or share it in chat.
For testing, use Postman's private/local variables rather than public collections.

Tokens expire after 15 minutes. Logout revocation and rate limits are in memory
for a single process; restart clears them. A previously revoked token may remain
valid until expiry after a restart, so rotate the signing secret if necessary.
For multi-instance production sessions, use a shared durable revocation store
and per-IP proxy rate limits. Client JWT login requires Basic Auth and still has
no refresh token. The separate tab session endpoints below support the dashboard.


## Renewable dashboard tab sessions

- POST /api/v1/auth/tab/login with the same login JSON to obtain a 15-minute
  access JWT and a renewal credential with a fixed 24-hour absolute expiry.
- POST /api/v1/auth/tab/refresh using the renewal credential (Bearer) to obtain
  a new access JWT, never extending the original session deadline.
- POST /api/v1/auth/tab/logout with the renewal credential revokes all access
  JWTs issued to that session. Ordinary JWT logout also revokes that family.
- Session records (maximum 32 active) and hashes of renewal credentials are
  held in server memory; restarting the server invalidates them. Closing the
  browser tab normally discards session storage, but does not notify the
  server reliably. Explicit logout is recommended. The credential is reusable
  until logout/expiry; keep it private. It cannot directly access admin APIs.
- Tab login and Basic Auth client login share the existing login rate limiter. Refresh
  and tab logout have independent per-process request limits.
- Deploy the updated backend separately to enable renewal. Without it the
  frontend falls back to the legacy 15-minute session. Do not disable expiry
  or store passwords to work around an outdated backend.
