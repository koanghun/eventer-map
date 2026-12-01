---
trigger: glob
globs: "**/backend/template.yaml, **/backend/github-oidc.yaml, **/.github/workflows/*.yml, **/Makefile, **/backend/Makefile, **/scripts/*.sh, **/frontend/nginx.conf"
description: AWS SAM serverless infrastructure, GitHub Actions CI/CD, secrets hygiene, and deployment rules.
---

# Infrastructure, AWS SAM & CI/CD Rules

## 1. AWS SAM Architecture Invariants (`backend/template.yaml`)

- **Single Stack**: `eventer-map-stack` (default region `ap-northeast-1`).
- **Lambda (`EventerMapApiFunction`)**: runtime, architecture, timeout, and memory are defined only in `backend/template.yaml` (`Globals.Function`) — read it, don't restate values. Keep `BuildMethod: makefile`. API Gateway is an HTTP API (payload 2.0) with a `$default` route; CORS is handled by the Go middleware.
- **Storage & Auth State**:
  - `MediaBucket`: public `s3:GetObject` restricted strictly to `${MediaBucket.Arn}/artists/profiles/*`.
  - `OAuthStatesTable`: `PAY_PER_REQUEST`, hash key `state_hash`, TTL `expires_at`, SSE enabled.
  - `FrontendBucket` + CloudFront OAC: all public S3 access blocked; CloudFront uses `redirect-to-https`, HTTP/2 & HTTP/3, and maps `403`/`404` -> `200 /index.html` for React Router SPA routes.
- **Least-Privilege IAM**: Scope Lambda policies and `backend/github-oidc.yaml` role permissions to exact stack resources and required actions.

## 2. Secrets Hygiene & 6-File Env Lockstep

- **Secret Safety**: NEVER commit `.env` files or raw secret values; NEVER echo secrets in scripts or GitHub Actions logs.
- **Public DB Guard**: Never deploy local/private IP DB URLs (`localhost`, `127.0.0.1`, `10.*`, `192.168.*`, `172.16-31.*`) to Lambda (`PROD_DATABASE_URL` takes precedence over `DATABASE_URL`).
- **6-File Env Lockstep**: Whenever adding, renaming, or removing a backend deployment env var, update ALL 6 files together:
  1. `backend/template.yaml` (Parameters + Function Environment)
  2. `backend/.env.example`
  3. `backend/Makefile` (`deploy` target `--parameter-overrides`)
  4. `.github/workflows/deploy.yml` (`deploy-backend` env)
  5. `scripts/check_aws_env.sh`
  6. `scripts/setup_github_secrets.sh` (plus `wiki/AWS_DEPLOYMENT_GUIDE.md` if user-facing)

## 3. CI/CD Parity, Caching & DB Migration Safety

- **CI/CD Gate Parity**: Keep `.github/workflows/ci.yml` and `.github/workflows/deploy.yml` verification steps aligned (`oapi-codegen@v2.8.2`, `sqlc@v1.31.1`, Go version from `backend/go.mod`, Node `20`, `make verify-codegen`, `go vet`, `go test -v -race ./...`, `make build`, `tsc --noEmit`, Jest tests, production build).
- **Differential S3/CloudFront Caching**: Hashed static assets use `public, max-age=31536000, immutable`; `index.html` and `asset-manifest.json` use `no-cache, no-store, must-revalidate`; invalidate only `/index.html` and `/`.
- **Database Safety**:
  - Run PostgreSQL migrations (`cd backend && make migrateup`) from local/LAN only — NEVER from GitHub Actions.
  - `make migrateup`/`migratedown` take an encrypted `pre-migrate` snapshot first (`scripts/pg-backup.sh`); bypass only with `SKIP_DB_SNAPSHOT=1`.
  - Backups: `scripts/pg-backup.sh` -> separate `backend/db-backup.yaml` stack (Object Lock). Keep the NAS IAM user PutObject-only.
