# Backend CI/CD on the existing EC2 instance

For the new backend hostname, see [API domain migration](API_DOMAIN.md). Keep
DuckDNS active until the new HTTPS endpoint is verified. Set the optional
`PORTFOLIO_PUBLIC_API_ORIGIN` in the protected deployment environment to the
verified new origin after migration; the default remains DuckDNS.

GitHub builds and tests Linux x86-64 Go binaries. The existing EC2 instance pulls
approved release artifacts over outbound HTTPS. No inbound SSH rule changes,
AWS IAM keys, self-hosted runner, S3 bucket, extra EC2 instance or paid service is
required. Standard GitHub-hosted runners on this public repository are free
under GitHub's current billing terms; existing AWS/Neon usage and quotas still
apply. CI never receives the database URL, JWT or AI credentials.

This is deliberately opt-in. Merging this PR alone **does not deploy**. The
release workflow builds on PRs but PR artifacts cannot be deployed. After
the one-time server setup below, manually dispatch the workflow from master and
type DEPLOY. Later, opt into deployment on master pushes by setting the
repository variable BACKEND_AUTO_DEPLOY to true. Only a successful master release
with the exact run/attempt artifact name is eligible. GitHub users with
repository write access can authorize production code; protect master and
review workflow changes. The EC2 journal, not a green GitHub build, confirms
actual deployment.

## One-time server setup (only when ready to authorize deployment)

Run these on the **existing** Amazon Linux 2023 x86-64 EC2 instance
(ajazul-portfolio), after reviewing and merging the PR. Do not create another
instance. The existing service must be running as ec2-user, using the port 7860,
the environment file /etc/portfolio/portfolio.env and the existing public
HTTPS API. Stop if these differ; adapt and review before proceeding.

1. Check the active service and repo, disk space and architecture:

   ```sh
   cd ~/ajazulmustfa.github.io
   git status --short
   git pull --ff-only origin master
   git log -1 --oneline
   uname -m
   sudo systemctl show portfolio-api -p User -p ExecStart -p WorkingDirectory
   sudo systemctl is-active portfolio-api
   df -h /
   command -v python3 pg_dump pg_restore psql
   ```

   The expected old executable is ~/ajazulmustfa.github.io/backend/portfolio-api.
   Verify it is the current service binary before copying. Install a maintained
   PostgreSQL client matching or newer than the Neon server version, using
   Amazon Linux's official DNF packages if missing (for example
   `sudo dnf install postgresql16` for a PostgreSQL 16 server; check the major
   version in Neon first). This uses local disk only, not a new database service.

2. In GitHub, create a **fine-grained personal access token** limited to this
   repository, with repository permission **Actions: Read-only** (and the
   mandatory Metadata read). Set a sensible expiration. Do not grant write,
   admin, SSH or AWS permissions. The token is not needed in GitHub repository
   secrets. Store it only on the instance, in a root-owned private file.
   Use [GitHub token settings](https://github.com/settings/personal-access-tokens/new).
   GitHub's artifact API requires Actions read permissions for a fine-grained token.

   ```sh
   sudo install -d -m 0700 /var/lib/portfolio-deploy
   sudo install -d -m 0755 /opt/portfolio /opt/portfolio/bin /opt/portfolio/deploy
   sudo install -m 0755 deploy/deploy.py /opt/portfolio/deploy/deploy.py
   sudo install -m 0644 deploy/portfolio-deploy.service /etc/systemd/system/portfolio-deploy.service
   sudo install -m 0644 deploy/portfolio-deploy.timer /etc/systemd/system/portfolio-deploy.timer
   sudo touch /etc/portfolio/deploy.env
   sudo chmod 0600 /etc/portfolio/deploy.env
   sudo chown root:root /etc/portfolio/deploy.env
   sudoedit /etc/portfolio/deploy.env
   ```

   Enter locally (replace placeholders, never send actual values in chat):

   ```ini
   GITHUB_READ_TOKEN=YOUR_READ_ONLY_TOKEN
   # Only if DATABASE_URL uses the Neon pooler:
   # BACKUP_DATABASE_URL=YOUR_DIRECT_NEON_CONNECTION_URL
   ```

   The helper reads DATABASE_URL using systemd's existing EnvironmentFile,
   not shell sourcing. If it points to a Neon pooler, use the direct URL from
   the same Neon project, branch, endpoint and ajazul_db database for the
   logical backup; the helper checks the endpoint/database match. Both
   connections require TLS hostname verification via the Amazon Linux CA bundle.
   The role must be able to dump the entire application database and read
   schema_migrations. Never put these URLs in GitHub. No credential is passed
   as a shell command argument or printed by the helper.

3. Copy the current executable into a root-owned location **without restarting**.
   Do this only on first setup, not on later releases; if the target exists,
   stop and inspect it.

   ```sh
   sudo test ! -e /opt/portfolio/bin/portfolio-api &&
     sudo install -m 0755 backend/portfolio-api /opt/portfolio/bin/portfolio-api
   sudo mkdir -p /etc/systemd/system/portfolio-api.service.d
   sudoedit /etc/systemd/system/portfolio-api.service.d/90-deployment.conf
   ```

   Put only these lines in the new drop-in. Preserve existing User,
   WorkingDirectory, EnvironmentFile and other settings:

   ```ini
   [Service]
   ExecStart=
   ExecStart=/opt/portfolio/bin/portfolio-api
   ```

   If the original service has arguments, preserve them in the new ExecStart.
   Do not restart yet. Initialize the cutoff so that historical releases can't
   deploy; the state creation fails if it already exists.

   ```sh
   sudo python3 -c 'import os,json,datetime; os.umask(0o077); f=open("/var/lib/portfolio-deploy/state.json","x"); json.dump({"not_before":datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),"last_attempt":[0,0]},f); f.close()'
   sudo systemctl daemon-reload
   sudo systemctl show portfolio-api -p User -p ExecStart
   sudo systemd-analyze verify portfolio-deploy.service portfolio-deploy.timer
   ```

   Confirm User=ec2-user and the new ExecStart. The existing process is still
   running with its old executable. The copy is the first rollback baseline.

4. Enable polling only when you are ready for authorized releases:

   ```sh
   sudo systemctl enable --now portfolio-deploy.timer
   sudo systemctl list-timers portfolio-deploy.timer
   ```

   This does not compile Go on EC2. The fixed, locally installed deployment
   script is root-owned; it never executes downloaded scripts as root. The
   downloaded binary runs under the existing non-root portfolio service account.
   Re-run this helper installation manually from reviewed source when updating
   the deployment tooling itself. Avoid granting the EC2 read token write
   permissions. If the helper is disabled, existing service continues running.

## Deploy from mobile

Open [Backend release workflow](https://github.com/ajazulmustfa/ajazulmustfa.github.io/actions/workflows/backend-deploy.yml).
Select Run workflow, branch master, enter DEPLOY, and run. Wait for the
successful build. EC2 normally checks every five minutes (plus small jitter).
No public SSH port change is required. To opt into deployments on subsequent
master pushes affecting backend/deploy files, add a repository Actions
variable BACKEND_AUTO_DEPLOY=true under Settings → Secrets and variables →
Actions → Variables. Leave it unset for manual approval. Disable the timer
before changing the variable if you need to prevent a previously authorized,
pending release from deploying.

## Verification and failure paths

```sh
sudo systemctl status portfolio-api --no-pager
sudo journalctl -u portfolio-deploy.service -n 30 --no-pager
curl -fsS https://ajazul-api.duckdns.org/api/v1/health
curl -i https://ajazul-api.duckdns.org/api/v1/admin/career/state
```

Expected: health 200, career state 401 without an administrator JWT. The helper
also checks messages and resume routes, localhost and public HTTPS health,
migration 002 in PostgreSQL, and the new systemd invocation's database-ready
log. Verify your authenticated dashboard separately. This does not configure an
AI provider or upload credentials. The deployment helper reports only generic
errors, not credentials or backup contents.

Every deployment backs up the previous executable and writes a verified
custom-format PostgreSQL dump under /var/lib/portfolio-deploy/backup-RUN-ATTEMPT,
accessible only to root. Before switching, it records pending rollback state
on disk. Failures or interrupted changes restore the previous binary on the
next successful helper invocation. A failed backup never replaces the binary.
The old binary is restarted and localhost health is checked; database migration
tables are intentionally retained (migration 002 is additive). The helper does
not automatically restore database dumps, because that would discard writes
since the backup. For future destructive migrations, explicitly plan separate
rollback/maintenance before deployment.

If a failure is reported, fix the blocker and dispatch a new run (or re-run a
failed deployment's workflow; a new run attempt is recognized). A failed
attempt is not automatically repeated after binary rollback. If the old
binary cannot start, disable the timer and investigate the local journal.
The pending state is retained for recovery. Backups are **not automatically
deleted**; monitor free disk and remove old verified backup copies manually
only after deciding they are no longer needed. New deployments refuse to begin
if less than 512 MiB is available. The logical dump is capped at 256 MiB to
protect the small EC2 disk; larger databases require a reviewed backup plan. GitHub
artifacts expire after seven days; expired/missing releases are not deployed.

To pause production polling without interrupting an active deploy:

```sh
sudo systemctl disable --now portfolio-deploy.timer
sudo systemctl status portfolio-deploy.service --no-pager
```

Do not stop the active deployment service while swapping binaries; if it is
interrupted, restart the helper to recover the pending rollback. For a manual
rollback after a previously successful release, disable the timer, select the
specific verified backup executable, use an atomic replacement in
/opt/portfolio/bin, then restart and check the service. Do not restore a
database backup without deciding how to preserve subsequent writes.

## Tests and limitations

```sh
python3 -m unittest discover -s deploy -p 'test_*.py' -v
```

PR CI tests the helper using fixtures (no production secrets or access), Go
race and PostgreSQL integration tests, and the exact Linux amd64 build. A
preview artifact is not deployable. EC2 connectivity, systemd permissions,
actual Neon backup, and GitHub API delivery must be verified during the first
authorized installation. No free-tier guarantee is made.

## Optional short login URL

Keep the existing versioned API and add only an exact alias for POST /auth/login.
On EC2 inspect the active HTTPS server configuration with `sudo nginx -T` locally
(do not share configuration containing secrets). Back up the active configuration
outside the included conf.d directory. In the existing HTTPS server for
ajazul-api.duckdns.org, add this location alongside the existing /api/ location:

```nginx
location = /auth/login {
    rewrite ^ /api/v1/auth/login last;
}
```

The internal rewrite preserves the request method, body and query string and
uses the existing API proxy, authentication and rate limiter. Do not add a
second server block or replace the existing /api/ proxy. Check that no existing
exact location conflicts. Run `sudo nginx -t && sudo systemctl reload nginx`.
After configuring the API client Basic Auth settings described in
[Admin API authentication](../backend/AUTH_SETUP.md), test both HTTPS login
URLs in Postman using the same Basic Auth and admin login credentials.
Never publish passwords or tokens. Both should return the same response schema.
Check health and confirm an unauthenticated protected API still returns 401.
If validation fails, restore the backed-up configuration and validate before
reloading. This is a manual Nginx change, not applied by backend CI/CD or by
merging this documentation. No DNS, frontend or Go change is required.
