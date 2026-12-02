---
name: deploy
description: Eventer Map AWS deployment runbook (pre-flight checks, migration ordering, backend/frontend deploy). Use only when the user explicitly asks to deploy or check deployment readiness.
---

# Deploy Runbook

Each deploy step mutates live AWS or DB state; confirm with the user before executing.

1. **Pre-flight (read-only)**: `make deploy-check`, then `bash scripts/setup_github_secrets.sh --check`.
2. **Database migrations (if release includes new migrations)**: run `cd backend && make migrateup` from local/LAN **before** deploying incompatible backend code. Never run migrations from GitHub Actions.
3. **Backend**: `make deploy-be` (SAM/CloudFormation stack: Lambda, HTTP API, S3, DynamoDB, CloudFront).
4. **Frontend**: `make deploy-fe` (reads stack outputs, builds with `REACT_APP_API_URL`, uploads assets with differential `Cache-Control`, invalidates `/index.html` and `/`).
5. **Verify**: `make stack-outputs`, then smoke-test the CloudFront URL.

CI/CD path: pushing to `main` or `release` triggers `.github/workflows/deploy.yml` (`verify-backend` + `verify-frontend` -> `deploy-backend` -> `deploy-frontend`).
