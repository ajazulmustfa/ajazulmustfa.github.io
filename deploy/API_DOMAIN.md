# API domain migration

The registered domain is `api.ajazul.is-a.dev`. Its DNS A record must point to
the existing EC2 public IPv4 address. The public portfolio remains
`https://ajazul.is-a.dev`, and both backend hosts will serve the same Go service
on port 7860. DNS approval alone does not enable HTTPS or change the Pages API URL.

Do these steps in order on the existing instance. Use its current certificate
and proxy setup as the baseline. No new EC2 instance, database, paid service,
or change to the JWT/admin configuration is required.

## Already using HTTPS on the new domain?

If both existing HTTPS health endpoints are working and the new hostname has
its own valid certificate, **do not request a new certificate**. Pull the
approved revision, inspect the active server block, and back up the existing
`/etc/nginx/conf.d/portfolio-api-is-a-dev.conf` outside the included directory.
Review the new HTTPS template, preserving any additional local access controls.

```sh
cd ~/ajazulmustfa.github.io
git pull --ff-only origin master
sudo install -d -m 0700 /root/portfolio-nginx-backup
sudo cp -a /etc/nginx/conf.d/portfolio-api-is-a-dev.conf /root/portfolio-nginx-backup/portfolio-api-is-a-dev.$(date +%Y%m%d-%H%M%S).conf
sudo install -m 0644 deploy/nginx/api-domain-https.conf /etc/nginx/conf.d/portfolio-api-is-a-dev.conf
sudo nginx -t && sudo systemctl reload nginx
```

If validation fails, restore the timestamped backup and validate before
reloading. Leave the older DuckDNS server untouched. The new template accepts
short paths and internally rewrites them to legacy routes so an older
approved backend binary can still serve them after rollback. The actual Go
router also exposes short paths and retains legacy compatibility. Proceed to
section 3, then section 4 only after verifying all checks.

## 1. Verify the current service and inspect Nginx

The new A record and the existing DuckDNS record should resolve to the current
EC2 IP. This migration assumes the existing HTTPS API works and Nginx loads
`/etc/nginx/conf.d/*.conf` inside its HTTP configuration. Inspect locally:

```sh
curl -fsS https://ajazul-api.duckdns.org/api/v1/health
sudo systemctl is-active nginx portfolio-api
sudo nginx -t
command -v certbot
sudo nginx -T
sudo certbot certificates
```

Do not share full configuration or credentials in chat. Verify the new hostname
has no existing server block, the conf.d include is loaded, and both TCP 80
and 443 already reach Nginx. Confirm that the existing backend binds to
`127.0.0.1:7860` and that the current proxy does not have other required
site-specific authentication or rate limits. If it does, carry those controls
over. Keep the existing DuckDNS server blocks and SSL certificate unchanged.

## 2. Issue and activate the new HTTPS certificate

Review the two server configurations in `deploy/nginx/` after the PR is merged.
From the updated repository on EC2, install the HTTP-only configuration
under a new file name. It only serves the HTTP-01 certificate challenge.

```sh
cd ~/ajazulmustfa.github.io
git pull --ff-only origin master
sudo install -d -m 0755 /var/www/portfolio-api-acme
sudo test ! -e /etc/nginx/conf.d/portfolio-api-is-a-dev.conf && sudo install -m 0644 deploy/nginx/api-domain-http.conf /etc/nginx/conf.d/portfolio-api-is-a-dev.conf
sudo nginx -t && sudo systemctl reload nginx
```

If the new config file already exists, inspect it rather than overwriting it.
Use the existing Certbot installation. Issue a separate certificate for the
new domain with HTTP-01 webroot validation; the existing certificate is not
replaced. If Certbot is missing, verify how the existing certificate is managed
before installing a compatible client. Do not delete an existing certificate.

```sh
sudo certbot certonly --webroot -w /var/www/portfolio-api-acme --cert-name api.ajazul.is-a.dev -d api.ajazul.is-a.dev
```

After successful issuance, replace the staged file with the HTTPS configuration:

```sh
sudo install -m 0644 deploy/nginx/api-domain-https.conf /etc/nginx/conf.d/portfolio-api-is-a-dev.conf
sudo nginx -t && sudo systemctl reload nginx
```

The new server accepts short API paths, including `/auth/login`, `/health`,
and `/admin/career/state`, and still proxies the legacy versioned API.
The same handlers enforce authentication and rate limiting.
HTTP redirects to HTTPS, except for ACME
challenges. Never send credentials over HTTP. The old domain is kept working.

If Nginx validation or new HTTPS checks fail, restore the HTTP-only template
(or remove only the new file if the hostname was not previously present),
validate and reload. Keep the old server and certificate intact. Do not change
the GitHub API base while the new domain is unhealthy.

Ensure the existing Certbot renewal timer/cron is active and a deploy hook
validates and reloads Nginx after successful renewal. Reuse an existing Nginx
reload hook if present. Otherwise create a root-owned executable hook using
`sudoedit /etc/letsencrypt/renewal-hooks/deploy/portfolio-nginx-reload`:

```sh
#!/bin/sh
/usr/sbin/nginx -t && /usr/bin/systemctl reload nginx
```

Verify executable paths first, then `sudo chmod 0755` on the hook. Test renewal
with `sudo certbot renew --cert-name api.ajazul.is-a.dev --dry-run`.

## 3. Verify before switching clients

These checks must pass with ordinary certificate verification (no insecure curl):

```sh
curl -fsS https://api.ajazul.is-a.dev/health
curl -i https://api.ajazul.is-a.dev/admin/career/state
curl -i -H 'Origin: https://ajazul.is-a.dev' https://api.ajazul.is-a.dev/health
curl -fsS https://api.ajazul.is-a.dev/api/v1/health
curl -fsS https://ajazul-api.duckdns.org/api/v1/health
```

Expect 200 and `{"status":"success"}` for all health endpoints, 401 for the
unauthenticated protected route, and Access-Control-Allow-Origin matching the
frontend. In Postman verify the new login URL with the configured Basic Auth
and admin credentials, then verify Bearer access to `/admin/career/state`.
The already-approved Basic Auth backend release and server credentials must
be installed first for the new login behavior. Test browser tab login and
refresh too. Keep credentials in private local variables. A fresh combined
backend release may be needed if the running binary is old.

## 4. Update the EC2 deployment health check and frontend

The EC2 deployment helper previously checked the DuckDNS URL. The new helper
accepts a dedicated environment value. Only the two registered origins are
allowed, and the default remains the original host. Install the reviewed
helper update on EC2 during the combined release. Make sure the deployment
service has no running release before replacing its script.

```sh
sudo systemctl status portfolio-deploy.service --no-pager
sudo install -m 0755 deploy/deploy.py /opt/portfolio/deploy/deploy.py
sudoedit /etc/portfolio/deploy.env
```

Add or update these two lines only after the short paths pass the checks, preserving all other settings:

```ini
PORTFOLIO_PUBLIC_API_ORIGIN=https://api.ajazul.is-a.dev
PORTFOLIO_PUBLIC_API_PREFIX=
```

No service restart is necessary merely to update the environment of the
oneshot deployment helper; its next invocation reads the file.

Once the new domain passes the checks above, edit the repository Actions
variable `PORTFOLIO_API_BASE` under [Actions variables](https://github.com/ajazulmustfa/ajazulmustfa.github.io/settings/variables/actions)
to `https://api.ajazul.is-a.dev` (no path or credentials). Use this same origin as the Postman collection `base_url`. The older versioned base remains supported until cutover.

Run [Deploy frontend](https://github.com/ajazulmustfa/ajazulmustfa.github.io/actions/workflows/frontend-deploy.yml)
on master. The workflow validates the new HTTPS health, administrator
authentication rejection and frontend CORS before publishing. Existing
Pages remains published if validation fails.

Verify `https://ajazul.is-a.dev/js/config.js` now contains the new base,
then open the portfolio and agent, sign in and check the contact form and
private career workspace. Reload the tab if it has an older script cached.
No frontend page design changes are needed.

## Rollback

If the frontend fails after cutover, restore `PORTFOLIO_API_BASE` to
`https://ajazul-api.duckdns.org/api/v1` and run Deploy frontend again.
Set the deployment helper origin back to `https://ajazul-api.duckdns.org` and set `PORTFOLIO_PUBLIC_API_PREFIX=/api/v1`. If necessary restore the previous Nginx template from the timestamped backup.
The old hostname and certificate are intentionally retained during migration.
Only consider retiring the old domain after validating all clients and backups.
