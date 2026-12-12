---
trigger: glob
globs: "**/backend/template.yaml, **/backend/github-oidc.yaml, **/backend/db-backup.yaml, **/.github/workflows/*.yml, **/Makefile, **/backend/Makefile, **/scripts/*.sh, **/frontend/nginx.conf, **/infra/**"
description: AWS SAM serverless infrastructure, GitHub Actions CI/CD, backup/restore, secrets hygiene, and deployment rules.
---

# Infra / CI rules
- Never commit `.env` or secrets; never echo secrets in scripts or Actions logs. Sensitive CFN params use `NoEcho: true`.
- Single stack `eventer-map-stack` (default `ap-northeast-1`). Lambda settings live only in `backend/template.yaml` `Globals.Function`; keep `BuildMethod: makefile`.
- API Gateway is an HTTP API (payload 2.0) with a `$default` route; CORS is handled by the Go middleware, not the gateway.
- `MediaBucket` fully private; CloudFront OAC reads only `${MediaBucket.Arn}/artists/profiles/*` and `${MediaBucket.Arn}/users/profiles/*` (served at the same paths, `S3_PUBLIC_BASE_URL` = site origin). Never re-enable public S3 reads: uncached direct GETs are an unbounded cost. `OAuthStatesTable`: `PAY_PER_REQUEST`, key `state_hash`, TTL `expires_at`, SSE; Lambda gets only `dynamodb:PutItem`/`DeleteItem`. `FrontendBucket` fully private behind CloudFront OAC; 403/404 -> `200 /index.html`.
- Least-privilege IAM scoped to exact stack resources.
- Adding/renaming/removing a backend env var: update all 6 together — `backend/template.yaml` (Parameters + Environment), `backend/.env.example`, `backend/Makefile` deploy overrides (`sam` and `aws cloudformation` fallback), `.github/workflows/deploy.yml`, `scripts/check_aws_env.sh`, `scripts/setup_github_secrets.sh` (+ `wiki/AWS_DEPLOYMENT_GUIDE.md` if user-facing).
- Never deploy a private/loopback DB URL to Lambda (`PROD_DATABASE_URL` overrides `DATABASE_URL`).
- Keep `ci.yml` and `deploy.yml` gates/tool versions aligned (Go from `backend/go.mod`, `oapi-codegen@v2.8.2`, `sqlc@v1.31.1`, Node 20).
- S3 caching: hashed assets `public, max-age=31536000, immutable`; `index.html`/`asset-manifest.json` `no-cache, no-store, must-revalidate`; invalidate only `/index.html` and `/`.
- Migrations run only from local/LAN (`cd backend && make migrateup`), never from Actions. `migrateup`/`migratedown` first take an encrypted `pre-migrate` snapshot via `scripts/pg-backup.sh` (bypass only with `SKIP_DB_SNAPSHOT=1`).
- DB backups: `scripts/pg-backup.sh` (`pg_dump` -> `age` -> S3) into `backend/db-backup.yaml` (Object Lock, `DeletionPolicy: Retain`). NAS IAM user stays `s3:PutObject`-only; never put the age private key on the NAS or in the repo.
- Restore drills: `scripts/pg-backup.sh drill|drill-pitr` (throwaway containers, `archive_mode=off`, no published ports). Never point `restore` at production except during an incident. Runbook: `wiki/AWS_DEPLOYMENT_GUIDE.md` §4.5.
- DB connections require TLS (`pg_hba` `hostssl`); every DB URL must use `sslmode=require` or stricter.
- NAS PostgreSQL image (`infra/nas/postgres/Dockerfile`) stays pinned to a major version (`postgres:18`); never `latest`. WAL-G bucket has no Object Lock (SDK v1 checksum); protection = versioning + no Delete permission.
- Verify: `bash -n scripts/*.sh`, YAML parse, `cd backend && make build`.
