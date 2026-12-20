# ID7M Phase 2 — Job Finder

The existing private dashboard searches employer-published job listings using the
[Ashby Job Postings API](https://developers.ashbyhq.com/docs/public-job-posting-api).
No LinkedIn scraping, external AI service, paid API key, login to job sites or
application submission is used.

## Configure the backend

Choose employer boards whose public postings API you are permitted to use.
Find the board slug in the employer's official `jobs.ashbyhq.com/<slug>` link.
Search is deliberately disabled until you supply a list.

Set the following server environment variables (example placeholders; replace them
with the names and board slugs you have permission to use):

```sh
JOB_BOARDS=Company One=company-one,Company Two=company-two
DATABASE_URL=postgresql://USER:PASSWORD@HOST/ajazul_db?sslmode=verify-full
```

The first value is a comma-separated list of up to eight `Company Name=board-slug`
entries. A slug is not a URL. Duplicate slugs are ignored. The job search makes
read-only requests to the fixed Ashby API hostname and rejects redirects. It has
a three-second per-request timeout, a ten-second total deadline and a six-searches
per minute process-wide limit. Failed boards are reported separately from no matches.

For the EC2 systemd service, use `sudo systemctl edit portfolio-api` and add:

```ini
[Service]
Environment="JOB_BOARDS=Company One=company-one,Company Two=company-two"
EnvironmentFile=/etc/portfolio/portfolio.env
```

Keep the existing JWT and API configuration. Keep DATABASE_URL in the existing private environment file (root-owned, mode 0600); do not paste credentials in the terminal output, source code, or GitHub. Restart the
service after deploying the updated binary and configuration. The frontend
continues to use the existing HTTPS API base URL.

## Search behavior

- A job must be publicly listed and last published within the preceding 72 hours.
  Ashby's timestamp is **last published**, so an older job may have been republished.
- A backend/software engineering or developer title and an explicit Go/Golang
  mention are required. Senior, lead, staff, architect and similar titles are excluded.
- Explicit experience wording must overlap two to three years. Requirements above
  three years cause exclusion, and unspecified experience is excluded rather than
  guessed. This is conservative text matching, not a definitive eligibility assessment.
- Optional location text and workplace filters (Remote, Hybrid, OnSite) run in Go.
  Europe matches common European country names in the source location. A remote
  listing does not necessarily allow applications from India or offer visa sponsorship.
- Only HTTPS application URLs returned by the configured employer board on the
  Ashby-hosted application path are accepted. URLs outside that format are skipped.
  Duplicate posting links are removed, including tracking parameters, and results
  are ordered by last publication time.
- The search covers only configured Ashby employers, not the entire internet.
  A zero-result search does not mean no jobs exist elsewhere. Verify the actual
  job requirements and availability on the official application page.

## PostgreSQL persistence

Saved bookmarks now use Neon PostgreSQL via pgx/v5. Set DATABASE_URL on the
backend only, using the Neon connection URL for ajazul_db. The pool supports
transaction pooling and always verifies the server TLS certificate and hostname.
It allows at most three connections, with an eight-second connection timeout
and an eight-second deadline for each saved-job operation.

On backend startup, the embedded migration in database/migrations creates
saved_jobs and schema_migrations transactionally. The database role needs
permission to create these tables. Startup migrations are serialized and
already-applied versions are skipped. No database is contacted during static
site export. If the connection or migration fails, saved-job endpoints return
503 while the public portfolio and job search continue to work. After fixing
the configuration, restart the service. Connection errors in startup logs
are intentionally generic.

The 200-bookmark limit and duplicate apply-link handling remain in place.
SQL parameters carry job data; bookmarks persist across server restarts.
The old JSON file is not read, deleted or automatically imported. If it contains
existing bookmarks, retain a private backup and arrange a separate import before
switching storage. Bookmarks may become stale; verify the application page.

## Test

Run `go test -race ./...` from backend and `node --test tests/api.test.mjs` from
the repository root. PostgreSQL integration tests use TEST_DATABASE_URL with a
disposable test database (never the real Neon database); they use a uniquely
named schema and remove it afterward. Without the variable, these tests skip.
CI starts a temporary PostgreSQL service and runs them automatically alongside
JWT, search, and frontend tests. Never use production credentials in CI.

No applications are sent automatically. Opening an application link requires a
manual user action; the only write endpoints manage private bookmarks.
