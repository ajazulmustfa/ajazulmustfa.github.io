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
login returns HTTP 503. Invalid credentials return 401. Login has a separate
process-wide rate limit of eight requests per minute.

## Test in Postman

1. POST `http://localhost:8080/api/v1/auth/login` with Content-Type
   application/json and a JSON body containing your configured email and password.
2. Copy the returned `access_token`. Set Postman Authorization → Bearer Token.
3. GET `http://localhost:8080/api/v1/auth/me` to view the authenticated email
   and role.
4. GET `http://localhost:8080/api/v1/admin/overview` to view the protected
   operational summary, or GET `http://localhost:8080/api/v1/admin/agent`
   to view the private agent dashboard status.
5. POST `http://localhost:8080/api/v1/auth/logout` with the same bearer token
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
and per-IP proxy rate limits. Standard JWT login remains unchanged, with no refresh token. The separate\ntab session endpoints below support the dashboard.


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
- Tab login and legacy login share the existing login rate limiter. Refresh
  and tab logout have independent per-process request limits.
- Deploy the updated backend separately to enable renewal. Without it the
  frontend falls back to the legacy 15-minute session. Do not disable expiry
  or store passwords to work around an outdated backend.
