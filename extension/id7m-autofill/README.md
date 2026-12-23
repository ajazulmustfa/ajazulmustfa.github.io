# ID7M Application Autofill (local preview)

This Manifest V3 extension assists a real application after you open an official employer form through ID7M. It does not submit applications, click buttons on employer pages, read passwords, bypass CAPTCHAs, upload files, or access employer API keys. It makes no extension network requests and has no permanent host permissions or background worker.

## Install locally (Chrome / Edge)
1. Clone or download this repository, then locate the `extension/id7m-autofill` directory.
2. Open `chrome://extensions` (Chrome) or `edge://extensions` (Edge).
3. Enable **Developer mode** and select **Load unpacked**.
4. Select the directory above (containing manifest.json). Pin the ID7M extension if desired.

No store registration, payment, browser automation server, or AWS changes are required. This is source code for local installation, not a published store listing. Do not install on a managed machine without permission.

## Use
1. Open ID7M Opportunities, queue an eligible job, prepare/review your draft if desired, and open the official application page.
2. Open the ID7M extension and enter your own basic applicant details. Save on this device only if desired; use Clear profile to remove saved data. Browser-local extension storage is not encrypted by this extension; avoid shared devices.
3. Check employer rules and tick the permission checkbox. Preview fields, then click Fill reviewed fields. Inspect every field before proceeding.
4. Attach the real resume manually. Answer employer-specific questions yourself, including salary, eligibility, work authorization, legal declarations and consent. Copy any reviewed application draft separately.
5. Submit yourself on the official site. After acceptance, return to ID7M Applications to record the confirmed submission.

## Supported paths (initial rules, not guaranteed live compatibility)
- Ashby: jobs.ashbyhq.com/{board}/{job UUID}/application.
- Lever: jobs.lever.co or jobs.eu.lever.co/{board}/{job UUID}/apply.
- Greenhouse: boards.greenhouse.io, job-boards.greenhouse.io and their EU variants/{board}/jobs/{numeric ID}.

Only a single visible form with recognized name, email and a labelled resume/CV file control is eligible. Exact labels or standard autocomplete attributes map to allowed basic fields. Already-filled, hidden, disabled, read-only, duplicate or unknown controls are skipped. Embedded frames, custom hostnames, non-form layouts, ambiguous forms and multi-step forms may need manual entry. Actual employer pages can change. No ATS has been live-submitted by this extension. It does not synchronize with ID7M or automatically mark applied.

Local tests: `node --test tests/autofill.test.mjs` (from repository root). Tests exercise representative form fixtures and URL/permission checks.
