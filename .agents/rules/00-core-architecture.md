---
trigger: always_on
description: Core Eventer Map architectural invariants, data governance, auth boundaries, and agent/skill routing matrix.
---

# Eventer Map Core Architecture & Routing

Eventer Map uses an **API-First, End-to-End Type-Safe** architecture with **PostgreSQL + Go (`net/http` / AWS Lambda) + React 18 (TypeScript)**.

## 1. Single Sources of Truth & Codegen Immutability

- **API Contract**: `backend/api/openapi.yaml`
- **Database Schema & Queries**: `backend/db/migration/` and `backend/db/query/`
- **Strict Immutability**:
  - NEVER manually edit `backend/internal/handler/openapi.gen.go`, `backend/internal/repository/*.go`, or `frontend/src/api/generated/**`.
  - NEVER create manual wrapper files (e.g., `openapi_*_wrapper.go`) to work around codegen gaps; update `backend/api/openapi.yaml` or `backend/db/query/*.sql` and regenerate (`make generate`).
  - NEVER modify already-applied migration files in `backend/db/migration/`; always add a new sequential `.up.sql` / `.down.sql` pair.

## 2. Data Governance Invariants

- **Dual-Status Model (`events`, `artists`, `venues`)**:
  - `role = 'USER'` creates entities with `status = 'PENDING'`; `role = 'ADMIN'` creates `status = 'APPROVED'`.
- **`PENDING` Entities**:
  - Only the author or an admin may directly `PUT` or `DELETE`.
  - Active non-author users may cast credit votes (`PUT .../{id}/credit`, `+1`/`-1`/`0`). Requires `>= 5` votes and net score `>= +5` sustained for 24h to promote to `APPROVED`, or `<= -5` sustained for 24h to auto-delete.
- **`APPROVED` Entities**:
  - Only admins may directly `PUT` or `DELETE`.
  - Regular users propose changes via `POST /modification-requests`; community trust votes (`PUT /modification-requests/{requestId}/trust`) at `>= +5` sustained 24h auto-apply (`APPLIED`), or `<= -5` sustained 24h auto-delete.
- **Banned Accounts (`is_banned = true`)**:
  - Creation, editing, deletion, credit/trust voting, and modification requests MUST be rejected with `403 Forbidden`.

## 3. Auth & Security Invariants

- **Dual JWT Tokens**:
  - **Access Token**: Returned in JSON body and stored **only in client memory** (`frontend/src/lib/axios.ts` `accessToken` variable) — never `localStorage`/`sessionStorage`.
  - **Refresh Token**: Stored in an `HttpOnly`, `Secure` (non-local) cookie sent via `withCredentials: true`.
- **Token Type Isolation**: `AuthMiddleware` (`backend/internal/middleware/auth.go`) MUST reject `x_reauth` and `refresh` tokens as API Bearer credentials.
- **X OAuth PKCE (`S256`)**: Uses `DynamoDBOAuthStateStore` (`OAuthStatesTable`, TTL + atomic conditional `DeleteItem`) in production and fails closed (`503 X_OAUTH_NOT_CONFIGURED`) if unset in non-local environments.
- **Client Privacy Purge**: Logout and account withdrawal MUST clear private caches via `AuthContext.clearPrivateClientState()` (`/users/me*`, personalized `/events` filters).

## 4. Agents & Dynamic Skill Routing

### Role & Pipeline Agents (`.agents/agents/`)
- **`planner`** (read-only): Investigates codebase, selects required skills, produces an execution-ready plan.
- **`coder`** (read/write): Loads required skills, executes plan or task, runs codegen and tests.
- **`reviewer`** (read-only): Independently selects skills from changed files, runs verification checks, issues `APPROVE` / `REQUEST_CHANGES` / `BLOCK`.
- **`pipeline`** (orchestrator): Runs `planner -> coder -> reviewer` (with review-fix loop) or dispatches an individual stage agent.

### Skill Discovery Matrix (`.agents/skills/`)
Before planning, editing, or reviewing, judge which skills apply to the task or touched paths and read their `SKILL.md` files in parallel:

| Domain / Trigger Signals | Skill Path |
| :--- | :--- |
| Full pipeline orchestration, multi-agent workflow, `run_pipeline.py` | `.agents/skills/dev-pipeline/SKILL.md` |
| `openapi.yaml`, new/modified endpoints, `oapi-codegen`, Orval, Go Handler/Service | `.agents/skills/backend-api-contract/SKILL.md` |
| `db/migration/`, `db/query/`, `sqlc`, indexes, pagination, Postgres queries | `.agents/skills/backend-db-sqlc/SKILL.md` |
| JWT, `AuthMiddleware`, Google/X OAuth, `credit_service`, bans, S3, SMTP mailer | `.agents/skills/backend-auth-security/SKILL.md` |
| React components, TanStack Query v5, Zustand v5, Radix UI, forms, `toast.apiError` | `.agents/skills/frontend-feature-dev/SKILL.md` |
| Google Maps, Nominatim geocoding, URL query filters, X OAuth UI, 4-locale i18n JSON | `.agents/skills/frontend-map-i18n/SKILL.md` |
| `template.yaml`, `github-oidc.yaml`, Lambda/S3/CloudFront/DynamoDB, env lockstep, `nginx.conf` | `.agents/skills/infra-aws-sam/SKILL.md` |
| `.github/workflows/`, `Makefile`, `scripts/*.sh`, CI parity, AWS deployment | `.agents/skills/infra-ci-deploy/SKILL.md` |
