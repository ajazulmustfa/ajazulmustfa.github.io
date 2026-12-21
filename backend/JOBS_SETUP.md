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

## ID7M V1 career workspace

The original Ashby manual search and saved jobs still work with `JOB_BOARDS`.
The new Sources & schedule view is a separate PostgreSQL-backed workflow.
Migration 002 is applied on startup using the existing database role; it does not
modify or delete existing saved jobs. New career routes require the same admin JWT.

1. Merge/deploy only after review. Build the Go binary as before; restart the
   existing service. On a small EC2 instance use the documented low-memory build.
2. Open Sources & schedule. For each employer, confirm its official career page
   links to that board, select its provider and enter its slug. The server makes a
   bounded GET to the provider API and stores the source only when its response
   is valid. A successful API response is not proof of the employer's ownership.
   Existing manually verified Ashby candidates include Linear (linear), Ramp
   (ramp), Deel (deel), Render (render), Railway (railway), Supabase (supabase)
   and OpenAI (openai); reverify before adding. No 200-company seed is invented.
3. Choose years, date window, workplace and location. Queue discovery now or
   explicitly enable a schedule (minimum six-hour interval). The worker runs
   inside the Go process and continues independently of the browser. It does not search until queued or enabled. Manual requests wake it immediately;
   otherwise it checks every ten minutes to reduce idle database activity. Scheduled
   starts may be up to ten minutes late. Set CAREER_WORKER_ENABLED=false to disable manual/scheduled runs.
   Only one queued/running scan is allowed and four bounded HTTP workers operate
   within a six-minute overall deadline. A crashed run becomes failed after ten
   minutes; the next schedule or manual run can retry. The source cap is 250,
   not a claim that 250 companies are configured or have jobs. Up to 200 matches
   are stored per run; the UI shows exact checked-board counts and partial failures.
4. Latest completed/partial results act as the shortlist. Queue a discovered job
   for review, approve it locally, open its official link yourself and only then
   mark Applied. No provider application endpoint is called. Existing saved jobs
   remain separate. Application records retain their linked opportunities.
5. Resume: paste text and save, or explicitly enable PDF extraction by installing
   the distribution's maintained Poppler/pdftotext package and setting
   CAREER_PDF_ENABLED=true. Only PDFs up to 2 MB and the first ten pages are
   parsed with a five-second timeout. Text-only PDFs are supported; no OCR.
   Extracted text is returned for review, never automatically saved. Only text
   is stored, not the uploaded PDF. Empty text removes the current stored resume.
6. To use AI chat, privately set CAREER_AI_PROVIDER=groq or gemini,
   CAREER_AI_MODEL to a model that supports tool calling, and CAREER_AI_KEY to
   your own provider key. Verify your provider plan/quota before using it; no
   service is activated by this project, and free tiers are not guaranteed.
   Do not paste these values in GitHub, logs or frontend code. Without config,
   chat is unavailable and search/shortlist/tracker still work.
   The most recent conversation is stored in PostgreSQL (up to 200 messages,
   40 displayed, 12 context messages sent per turn). Each message sends recent
   history to the configured provider; the resume checkbox additionally lets
   the provider request up to 12 KB of stored resume text for that turn.
   Earlier chat messages may contain previously shared resume details; clear
   the conversation if you do not want earlier history included. Provider
   retention policies apply. Read-only tools list discovered jobs, read one job,
   and optionally read the resume. No tools can submit applications, execute
   commands, access arbitrary URLs or change stored preferences. Provider
   output is unverified text; review every draft and factual claim.
   Ask for evidence-based resume matching, truthful tailoring or recruiter
   message drafts, e.g. “Review opportunity ID 12 against my resume and draft
   a recruiter note.” No fabricated scores or made-up experience.

Official read-only API references:
- https://developers.ashbyhq.com/docs/public-job-posting-api
- https://developers.greenhouse.io/job-board.html
- https://github.com/lever/postings-api
- https://console.groq.com/docs/tool-use/overview
- https://ai.google.dev/gemini-api/docs/openai

Date and matching limitations: Ashby publication may be a republication.
Greenhouse update dates are not posting dates and are included only with the
explicit unknown/update-date option; Lever may omit creation date. Unknown
workplace does not match a specific workplace. Links must be returned official
ATS-hosted URLs belonging to the board; custom employer destinations are
skipped rather than fabricated. Rules use stated experience text and Go terms;
they are not definitive eligibility or visa-sponsorship checks. Exact canonical
URLs and identical normalized company/title/location/description matches are
deduplicated, not merely similarly named roles. Search history retains recent
run metadata and tracked jobs; untracked opportunities older than 30 days are
pruned on successful worker completion. No automatic application submission,
outreach sending, or paid-service activation.

### Discovery and chat troubleshooting (audit 2026-12-21)

The Opportunities page has two different search paths. Use **Find jobs across
employer boards** for the PostgreSQL-backed discovery worker; the legacy Ashby
search still depends separately on JOB_BOARDS. The primary button uses the
filters in Sources & schedule and stays disabled until at least one source is
verified and the worker is enabled. Use Sources & filters to review them.
No recurring schedule is enabled automatically.

The starter catalog lists eight researched employer boards from published ATS
pages: AiPrise, Kong, Parspec, Coder, Sensor Tower, Sezzle, DoiT and Canonical.
These are research targets, not eight current vacancies. Some historical
postings have since closed (Sezzle and DoiT); only their employer board is linked.
Direct JSON API retrieval from the research environment was unavailable, so
API verification is deliberately performed on the user's explicit request by
the existing server-side AddSource handler. Failed boards are reported and
not saved. Review board ownership first. Region labels are research context,
not evidence of visa sponsorship or cross-border remote eligibility.

Zero results is not necessarily a failure. The default 72-hour window requires
explicit dates and recognised experience phrases. Try 168 or 720 hours, then
optionally include unknown/update dates and jobs without stated years. The
latter are distinctly labelled for manual review, not confirmed 2–3 YOE
matches. Explicit incompatible experience is still rejected. Ashby secondary
locations are included in location matching. Actual posting dates/links still
come from the provider response; the agent does not fabricate openings.

AI chat is independent of discovery. If the status identifies a missing
CAREER_AI_PROVIDER, CAREER_AI_MODEL or CAREER_AI_KEY, configure the missing
variable privately in the existing server environment and restart only after
approval. The provider must support OpenAI-compatible tool calling. Check your
provider's current free quota and terms first. A provider-configured badge
does not prove the key/model works: actual chat reports credential, model/tool
or quota errors separately without returning provider response bodies or secrets.
If the provider is not configured, the chat is disabled; there is no simulated
AI reply. The model reads the latest stored discovery run, not live web search.

Regression tests cover official API fixtures, source verification -> queue ->
worker -> database persistence, and configured chat -> provider fixture ->
stored user/assistant turn. Browser tests cover starter source verification,
primary search and spoken AI reply using mocked API responses. Production
authenticated search and chat must be smoke-tested after an approved release
with the administrator's existing private configuration.
