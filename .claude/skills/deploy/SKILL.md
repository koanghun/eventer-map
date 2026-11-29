---
name: deploy
description: Eventer Map AWS deployment runbook (pre-flight checks, migration ordering, backend/frontend deploy). Use only when the user asks to deploy or check deploy readiness.
disable-model-invocation: true
---

# Deploy runbook

Each step changes real infrastructure, so confirm with the user before running it.

1. Pre-flight (read-only): `make deploy-check`, then `bash scripts/setup_github_secrets.sh --check`.
2. If the release includes new migrations: run `cd backend && make migrateup` from local/LAN **before** deploying the backend code. Never run it from GitHub Actions.
3. Backend: `make deploy-be` (Lambda, API Gateway, S3, DynamoDB, CloudFront).
4. Frontend: `make deploy-fe` (reads stack outputs, builds with `REACT_APP_API_URL`, uploads with differential cache headers, invalidates `/index.html` and `/`).
5. Check: `make stack-outputs`, then smoke-test the CloudFront URL.

CI path: pushing to `main` or `release` runs `.github/workflows/deploy.yml` (`verify-backend` + `verify-frontend` → `deploy-backend` → `deploy-frontend`).
