---
name: infra-ci-deploy
description: >-
  Use this skill when updating GitHub Actions CI/CD workflows (.github/workflows/ci.yml,
  deploy.yml), Makefiles, deployment/diagnostic scripts (scripts/*.sh), or verifying
  pre-deployment readiness and cache/migration procedures in Eventer Map.
---

# CI/CD, Makefiles & Deployment Operations (`infra-ci-deploy`)

Covers local CI parity (`Makefile`, `backend/Makefile`), GitHub Actions (`.github/workflows/ci.yml`, `.github/workflows/deploy.yml`), operational scripts (`scripts/*.sh`), and production release safety.

---

## 1. Local & GitHub Actions CI Parity

### Standard Local CI Commands (Root `Makefile`)
- `make verify-codegen`: Runs `make generate` (`oapi-codegen` + `sqlc` + `orval`) and fails via `git diff --exit-code` if generated code is out of sync.
- `make test-be`: `cd backend && make ci` (`go vet ./...`, `go test -v -race ./...`, `linux/arm64` Lambda `make build`).
- `make test-fe`: `cd frontend && npx tsc --noEmit && CI=true npm test -- --watchAll=false && CI=true npm run build`.
- `make ci`: Runs `verify-codegen`, `test-be`, `test-fe`.

### Pinned Tooling Parity (`ci.yml` & `deploy.yml`)
Keep tool versions synchronized across `backend/Makefile`, `.github/workflows/ci.yml`, and `.github/workflows/deploy.yml`:
- Go version: read from `backend/go.mod` (`go-version-file: backend/go.mod`)
- `oapi-codegen`: `v2.8.2`
- `sqlc`: `v1.31.1`
- Node.js: `'20'`

---

## 2. Deployment Runbook & Safety Guards

### Pre-Flight & Secret Sync
1. `make deploy-check` (`scripts/check_aws_env.sh`): Validates CLI tools, AWS credentials/region SCP access, OIDC stack, `backend/.env` (public DB URL, `JWT_SECRET`), and `frontend/.env`.
2. `bash scripts/setup_github_secrets.sh --check` (or `make setup-github-secrets`): Safely inspects readiness without printing raw secret values.
3. **Public DB Guard**: `backend/Makefile` (`deploy`) and `scripts/check_aws_env.sh` block private/loopback DB IPs (`localhost`, `127.0.0.1`, `10.*`, `192.168.*`, `172.16-31.*`) so Lambda never receives an unreachable NAS LAN address (`PROD_DATABASE_URL` overrides `DATABASE_URL`).

### Deployment & Differential S3/CloudFront Caching (`Makefile` & `deploy.yml`)
- `make deploy-be` -> deploys Lambda + API Gateway + S3 + DynamoDB + CloudFront.
- `make deploy-fe` -> fetches `EventerMapApi`, `FrontendBucketName`, `CloudFrontDistributionId` from CloudFormation outputs, builds React with `REACT_APP_API_URL=$API_URL`, and uploads:
  - Hashed assets (`--exclude "index.html" --exclude "asset-manifest.json"`): `Cache-Control: public, max-age=31536000, immutable`
  - Entry files (`index.html`, `asset-manifest.json`): `Cache-Control: no-cache, no-store, must-revalidate`
  - CloudFront invalidation: minimal paths `"/index.html" "/"`

### Critical Database Pitfalls
- **PostgreSQL Migrations**: Production PostgreSQL runs in Docker on Synology NAS. Run `cd backend && make migrateup` from local/LAN **before** deploying incompatible backend code — NEVER run migrations from GitHub Actions.
- **Backups**: `scripts/pg-backup.sh backup|restore` (pg_dump -Fc -> age -> S3 Object Lock bucket from `backend/db-backup.yaml`, deployed with `make setup-db-backup`). Migrations auto-snapshot to `pre-migrate/` first. Monthly restore drills: `drill` / `drill-pitr` (runbook `wiki/AWS_DEPLOYMENT_GUIDE.md` §4.5). DB requires TLS: all URLs `sslmode=require`+.

---

## 3. Validation & Role Checklists

```bash
# Shell script syntax check
bash -n scripts/*.sh

# Local CI suite
make ci
```

- **Coder**: Check CI/CD job dependencies (`verify-backend` & `verify-frontend` gating `deploy-backend` -> `deploy-frontend`), migration ordering vs code deploy, and secret requirements; keep `ci.yml`, `deploy.yml`, `Makefile`, and `scripts/*.sh` consistent; never echo secrets; test shell syntax (`bash -n`) and local CI targets.
- **Reviewer**: Verify `ci.yml` and `deploy.yml` stay in sync, check for secret exposure in logs/outputs, confirm `PROD_DATABASE_URL` private-IP guard and cache-control/invalidation rules remain intact, and flag any unsafe DB migration automation.
