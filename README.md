# Ajazul Mustfa portfolio

Frontend: existing compiled React website in frontend/. Original React source is not present in this repository. Images remain in frontend/images/ to preserve existing asset paths.

Backend: Go standard library API. Run `cd backend && go run .` (Go 1.22+). Test with `go test ./...`.

Create feature branches from master and merge via PR. Set GitHub Pages source to GitHub Actions before deploying. Existing main branch is retained for rollback. Backend deployment to EC2 is not configured yet. No database or S3 in phase 1.
