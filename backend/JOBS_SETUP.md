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
JOB_SAVED_FILE=/home/ec2-user/.local/share/id7m/saved-jobs.json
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
Environment="JOB_SAVED_FILE=/home/ec2-user/.local/share/id7m/saved-jobs.json"
```

Keep the existing JWT and API configuration. The service account must be able to
write to the private saved-job directory. Do not place the data file under the
web root, a public repository, a public symlink or GitHub Pages. Restart the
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

## Persistence decision

SQLite is a good next step for a richer application tracker, indexed status
queries or multiple concurrent writers. This phase only saves at most 200 bookmarks
for one admin on one EC2 process. A private JSON file with a mutex, restricted
permissions and atomic replacement avoids another dependency and the extra build
pressure observed on the 913 MiB EC2 instance. Saved jobs survive restart when the
file is configured. They are bookmarks, not a real-time availability guarantee,
and may become stale. Back up the data file separately. For multiple processes
or a more complex tracker, migrate to SQLite or a shared database.

## Test

Run `go test -race ./...` from backend and `node --test tests/api.test.mjs` from
the repository root. Tests use mock HTTP responses and temporary files, not live
job boards, and exercise the admin route protection. Manual verification requires
a deployed backend with permitted boards configured and a signed-in admin.

No applications are sent automatically. Opening an application link requires a
manual user action; the only write endpoints manage private bookmarks.
