# Ajazul Mustfa portfolio

Personal developer portfolio using a Go (Gin) REST API and plain HTML, CSS and JavaScript. The frontend renders the API responses; it does not contain duplicate portfolio data.

## Project structure

```
backend/
  main.go          Entry point
  application.go   HTTP server
  routes.go        Public, authentication and admin route groups
  auth.go          Login, JWT verification, admin authorization and logout
  handlers/        HTTP request and response handling
  services/        Project filtering, contact validation and email delivery
  repository/      Portfolio content (no database needed)
  models/          Request and response structs
  middleware/      CORS and rate limits
  utils/           JSON responses
  export.go        Read-only API snapshots for GitHub Pages
frontend/
  index.html       Page markup and templates
  css/style.css    Responsive design
  js/config.js     Public API URL
  js/api.js        HTTP requests
  js/app.js        Render data and handle UI events
  js/animations.js
  assets/          3D cat model and browser rendering
  images/          Portfolio images
  Ajazul.pdf       Downloadable resume
```

## Run locally

Install Go 1.25 or newer. From the repository root:

```sh
cd backend
go mod download
go run .
```

Open http://localhost:8080. Go serves both the API and frontend; no npm installation is needed. The default port is 8080. Set PORT or FRONTEND_DIR in the environment if needed.

Try http://localhost:8080/profile or use Postman.

## API routes

Use the HTTPS API origin with the short paths below. Previous versioned paths remain supported for migration and rollback, without separate authorization or rate limits.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | /health | Server health |
| GET | /profile | Profile and career highlights |
| GET | /experience | Work experience |
| GET | /skills | Skills and categories |
| GET | /social-links | Social profiles |
| GET | /expertise | Engineering expertise |
| GET | /projects | Project list and category options |
| GET | /projects?type=backend | Filter projects on the server |
| GET | /projects/stats | Single project details |
| GET | /contact-types | Accepted inquiry types |
| POST | /contact | Validate and send an inquiry |
| POST | /auth/login | Basic Auth client credentials + admin login JSON → JWT |
| GET | /auth/me | Authenticated identity |
| POST | /auth/logout | Revoke the current access token in this process |
| GET | /admin/overview | Admin-only summary |
| GET | /admin/agent | Admin-only ID7M dashboard status |
| GET | /admin/jobs | Search configured public employer job boards |
| GET | /admin/jobs/saved | List private saved jobs |
| POST | /admin/jobs/saved | Save a job bookmark |
| POST | /admin/jobs/saved/remove | Remove a bookmark |

## Authentication

Public portfolio APIs remain accessible to visitors. Admin APIs use short-lived JWT bearer tokens and a separate role authorization middleware. The backend uses bcrypt hashes and a randomly generated signing secret. Private client login additionally requires server-configured Basic Auth. Browser tab login continues to use admin credentials without the client secret. See [admin setup](backend/AUTH_SETUP.md) for local configuration, Postman requests, and limitations.

## Test

```sh
cd backend
go mod download
go test -race ./...
go vet ./...
```

Contact tests use a mock sender or a local test HTTP server; they do not send real emails. With Node.js 22+ installed, run `node --test tests/api.test.mjs` from the repository root to check the frontend API client.

## Deployment

GitHub Pages hosts static files and cannot run a Go server. The Pages workflow runs Go to export the actual read-only API responses into `frontend/api-data/` before publishing. Without a live API URL, the website uses these generated files; contact submission is disabled. The generated folder is ignored by Git.

For the registered backend hostname `api.ajazul.is-a.dev`, follow the [API domain migration](deploy/API_DOMAIN.md) before switching the live website. For live API calls, deploy the backend separately over HTTPS (such as on EC2) and set the public repository Actions variable `PORTFOLIO_API_BASE` to the deployed HTTPS origin, for example `https://api.ajazul.is-a.dev`, after the short API paths pass validation. Older versioned clients remain compatible during migration. The browser then calls the real Go endpoints directly; it does not silently fall back to snapshots on API failures. See [contact setup](backend/CONTACT_SETUP.md) for Resend and CORS.

Backend hosting and email credentials are not provisioned by the frontend deployment. The custom domain and existing portfolio assets are unchanged.

## ID7M AI Agent — Phase 2

The portfolio navigation and footer link to `/agent/`. The public homepage remains the portfolio.
The static agent page contains only a login form and empty dashboard shell. The
dashboard is shown after successful login, identity verification and a successful
admin-only API response. The Go server decides which modules are available.
Job discovery is implemented; configure authorized job boards to enable live searches. Resume matching, application automation and tracking remain planned. See [Job Finder setup](backend/JOBS_SETUP.md).

For local development, configure admin credentials using [admin setup](backend/AUTH_SETUP.md),
run the Go server and open http://localhost:8080/agent/. For Pages, deploy the
updated Go backend behind HTTPS and set `PORTFOLIO_API_BASE` to its public
HTTPS API URL. Allow `https://ajazul.is-a.dev` (and the GitHub Pages origin
if needed) in the backend's `CONTACT_ALLOWED_ORIGIN` environment variable.
When the API URL is absent or insecure the sign-in button stays disabled.

Only the public API URL belongs in frontend configuration. The admin dashboard
stores a short-lived access JWT, a server-verified tab renewal secret (when the
new backend supports it), original expiry, and selected navigation section in
tab-scoped session storage. Reload revalidates the admin identity before
rendering the same available section. The new tab session automatically renews
15-minute access JWTs for at most 24 hours; older backends fall back to their
existing 15-minute login. Logout revokes the entire server-side tab session.
Tab closure normally discards browser session storage; browser session restore
or tab duplication may preserve/copy it, and closure is not server-side logout.
The server stores only renewal-secret hashes in memory, invalidating tab sessions
on restart. Session storage is accessible to same-origin scripts; a compromised
origin can steal the renewal credential. Use a trusted device and explicitly
log out when finished. Passwords and tokens are not saved in local storage or
URLs. A network failure hides private data without clearing a still-valid
session; reload to retry. No credentials or private API responses are included
in Pages snapshots. The login page is public; access is enforced by Go.

### Chat-triggered job discovery

In the private AI Agent, select **Allow a fresh Go job search for this message** and ask ID7M to find Go roles. The chat tool uses the current discovery filters (including dates and experience), optionally overriding one literal location or workplace from the request. It queues the same background worker as Opportunities, returns a server-generated receipt, and never submits applications or changes a schedule. Authorization resets after each message. Ask for the latest discovered jobs once the run finishes; the read tool reports latest run status and up to ten stored results. Opportunities shows the fuller result set. No matching jobs is a valid outcome; no new boards or paid services are added.


### Authorized email auto-apply (optional, off by default)

This worker is for candidate-side email applications only. Public ATS job boards are read-only for discovery; employer-issued write keys are needed for their application APIs. It will not automate hosted application forms, bypass challenges, guess screening answers, or send unsolicited recruiter messages.

One-time setup on the existing backend: set `CAREER_APPLY_GMAIL` to your Gmail address and `CAREER_APPLY_GMAIL_APP_PASSWORD` to a revocable 16-character Gmail app password in the server's private environment (never GitHub, the site, logs or chat). Google requires two-step verification and some accounts do not offer app passwords. The connection is direct TLS to Gmail SMTP port 465; confirm EC2 outbound connectivity during the combined release. No new paid service. Enable PDF parsing with the existing `CAREER_PDF_ENABLED` option.

After deployment, open Applications: save your profile with that exact Gmail address, upload the original PDF, enable recurring discovery/background preparation, and enter employer-confirmed board=mailbox lines (for example `ashby:example=careers@example.com`, a fictional example only). Confirm opt-in and choose 1–3 attempts per rolling 24 hours. The worker checks live official posting text for an explicit "To apply, email/send your CV to..." invitation matching the allowlist; ambiguous, stale, portal-only or additional screening requirements stay manual. It sends a short factual message with the unchanged PDF, not an unreviewed AI cover letter. It never retries reserved, skipped or uncertain attempts automatically. Gmail SMTP acceptance marks an email submission, not confirmed employer receipt. Check Sent mail before resending manually. Stop or delete the saved PDF from the dashboard; an already-started delivery cannot be recalled. Replacing the PDF disables sending until you opt in again.

Official docs: https://github.com/Lever/postings-api ; https://developers.ashbyhq.com/reference/applicationformsubmit ; https://support.google.com/accounts/answer/185833 .

### Authorized Greenhouse submissions (optional, disabled by default)

Only employers who explicitly provide a Greenhouse Job Board API key may be connected for submission. Set `CAREER_GREENHOUSE_APPLICATION_KEYS` privately on EC2 to a JSON object mapping exact lowercase board slugs to employer-provided keys. Never put keys in GitHub or the frontend. Public job discovery does not grant submission access. EU-specific boards, additional mandatory screening, consent, demographic and location questions are not supported by this connector. Use manual submission for those jobs.

Save the original CV and applicant profile, enable recurring discovery and preparation, then explicitly enable the authorized board(s) in Applications. The email and portal settings share the attempt ledger and count towards each enabled channel's configured 24-hour cap. Only the original CV and verified basic profile fields are submitted; private AI drafts are not submitted. An ambiguous response is never retried automatically. No employer receipt is claimed merely from a successful API response. Replacing or deleting the CV stops both channels. No live submission is performed by CI.

### Recruiter replies and daily application reporting

The private Applications page shows today's and yesterday's IST report using persisted runs, draft tasks, submission attempts and matched reply metadata. Acceptance counts mean provider acceptance, not employer receipt; match counts can include repeats. Reports do not send email or require an external paid service.

#### Optional Gmail setup

The report is available without Gmail. Tracking is off by default. Use a dedicated Google OAuth desktop client. The **gmail.readonly** scope grants read access across the mailbox. The API worker uses it for the Gmail profile, a search by sent Message-ID and selected headers of matching threads. It never requests attachment or body data, marks messages read, or uses AI to process mail.

1. In your own Google Cloud project, enable the Gmail API and configure OAuth consent. If the app is in Testing, add the sending Gmail account as a test user. Create a **Desktop app** OAuth client and download its JSON outside the project. Use the same account as `CAREER_APPLY_GMAIL`. Google may expire external Testing-mode refresh tokens after seven days. Follow the applicable Google personal-use and verification rules.
2. On a trusted personal computer with an active browser, run the helper once. Windows PowerShell example from the repository root

   ```powershell
   py -m pip install --user "google-auth-oauthlib>=1.2,<2"
   py tools/id7m_gmail_setup.py "$HOME\Downloads\client_secret.json"
   ```

   Use the actual downloaded file name. The helper starts a temporary loopback listener on your computer and opens Google's consent screen. It writes `.id7m-gmail.env` in your home folder without printing the OAuth credentials. Keep this file and the client JSON in a private, unshared folder. On Windows the file inherits folder permissions. The helper never contacts the portfolio server and does not activate tracking.
3. At the approved combined release, transfer the three settings from that file securely into the protected backend environment file alongside `CAREER_APPLY_GMAIL`. The names are `CAREER_GMAIL_CLIENT_ID`, `CAREER_GMAIL_CLIENT_SECRET`, and `CAREER_GMAIL_REFRESH_TOKEN`. Keep the values out of Git, chat, screenshots, CLI arguments and the frontend. Remove temporary credential copies after transfer. Reload the service as part of the planned deployment.
4. In **Applications → Recruiter reply tracking**, opt in and enable. The background worker checks batches of up to five recent ID7M email submissions with at least ten minutes between scans. No local process, browser extension or active tab is needed. The account must match the sending address. The default worker checks only email applications from the last 90 days with recorded Message-IDs. Portal applications, manual applications and replies from another mailbox are excluded.
5. Review suggested interviews and rejections in Gmail. The subject can give a hint, so application status stays under your control. The server stores matched IDs, subject, date and category, and displays up to 100 recent replies. Use **Stop tracking** or **Delete reply history and stop** in Applications. Clearing history preserves the original submission log and Gmail messages. If you re-enable, earlier matches can return. Revoke the OAuth grant with Google when finished.

Offline setup checks run with `python -m unittest discover -s tools -p 'test_id7m_gmail_setup.py'`. GitHub CI uses synthetic Gmail and application fixtures.

[Google desktop client quickstart](https://developers.google.com/workspace/gmail/api/quickstart/python) · [Gmail message search](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/list) · [Thread metadata](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.threads/get) · [Token expiry](https://developers.google.com/identity/protocols/oauth2#expiration)
