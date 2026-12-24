# Contact setup

Contact requests are validated in Go and sent using Resend. No email credentials are sent to the browser.

Set these environment variables in the backend service (see `.env.example`):

- `RESEND_API_KEY`: Resend API key.
- `CONTACT_FROM`: permitted or verified sender address.
- `CONTACT_TO`: your destination inbox.
- `CONTACT_ALLOWED_ORIGIN`: comma-separated frontend origins, e.g. `https://ajazulmustfa.github.io,https://ajazul.is-a.dev`.

Deploy the API over HTTPS. In the GitHub repository, set Settings → Secrets and variables → Actions → Variables → `PORTFOLIO_API_BASE` to the deployed public HTTPS origin (for example `https://api.ajazul.is-a.dev`) after the short routes have been verified. Run the frontend deployment workflow again.

If this variable is unset, GitHub Pages uses generated read-only data and disables contact submission. Local development uses the same-origin Go API. Without Resend credentials the API returns HTTP 503, not a fake success.

The contact endpoint has a simple five-request-per-minute process-wide limit. For a public deployment, configure IP-based proxy rate limits and abuse protection as appropriate. CORS restricts browser origins; it is not authentication.
