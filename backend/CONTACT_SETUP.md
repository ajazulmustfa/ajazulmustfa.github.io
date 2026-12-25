# Contact setup

Contact requests are validated in Go and sent using Resend. No email credentials are sent to the browser.

Set these environment variables in the backend service (see `.env.example`):

- `RESEND_API_KEY`: Resend API key.
- `CONTACT_FROM`: permitted or verified sender address.
- `CONTACT_TO`: your destination inbox.
- `CONTACT_ALLOWED_ORIGIN`: comma-separated frontend origins, e.g. `https://ajazulmustfa.github.io,https://ajazul.is-a.dev`.

Deploy the API over HTTPS. In the GitHub repository, set Settings → Secrets and variables → Actions → Variables → `PORTFOLIO_API_BASE` to the deployed public HTTPS origin (for example `https://api.ajazul.is-a.dev`) after the short routes have been verified. Run the frontend deployment workflow again.

If this variable is unset, GitHub Pages uses generated read-only data and disables contact submission. Local development uses the same-origin Go API. Without Resend credentials the API returns HTTP 503, not a fake success.

## Optional job description attachment

- The recruiter form accepts one non-empty PDF of at most 2 MiB, in addition to name, email, inquiry type and role details.
- Text-only inquiries still use the existing JSON contract. For an attachment, use `POST /contact` with multipart form fields `name`, `email`, `type`, `message` and a file field named `jd`. In Postman select Body → form-data, set `jd` to File, and let Postman generate Content-Type and boundary. Authentication requirements for this public endpoint are unchanged.
- Go bounds the complete upload, validates the extension and PDF signatures, and sends the bytes as a Base64 attachment named `job-description.pdf` using the already configured [Resend email API](https://resend.com/docs/dashboard/emails/attachments). The app does not store the upload in a database or filesystem; Resend and the recipient mailbox handle the email and attachment. PDF signature checks are not malware scanning; treat external files as untrusted.
- Deploy the new backend before or alongside the frontend. The new API-domain Nginx configuration already permits a 3 MiB request body. Verify the effective proxy limit if using any older domain (set at least 3 MiB for uploads). The Go service independently enforces its smaller limit.
- Verify a real attachment using a harmless test PDF after approval; only an accepted provider response is reported as sent. Existing Resend limits apply.

The contact endpoint has a simple five-request-per-minute process-wide limit. For a public deployment, configure IP-based proxy rate limits and abuse protection as appropriate. CORS restricts browser origins; it is not authentication.
