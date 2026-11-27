---
trigger: always_on
description: Core Eventer Map architectural invariants, data governance, auth boundaries, coding philosophy, and agent/skill routing matrix.
---

# Eventer Map Core Architecture & Routing

Eventer Map uses an **API-First, End-to-End Type-Safe** architecture with **PostgreSQL + Go (`net/http` / AWS Lambda) + React 18 (TypeScript)**.

## 0. Coding Philosophy

- **"계획서는 필요없다. 코드가 명세서다." (Code Is the Spec)**: Do not write separate prose plan or design documents before implementing. In Eventer Map, executable contracts, minimal runnable prototypes (`prototyper`), generated Go/TS types, implementation, and tests ARE the specification. Read real code directly and move straight to runnable code/contract edits.
- **"예상이 아니라 실패와 검증을 경험한 코드가 항상 옳다." (Battle-Tested Code Over Speculation)**: Never rely on mental prediction or assumed correctness. Validate feasibility early by running a minimal prototype or failing reproduction test (`prototyper`), harden it (`coder`), and pass real lint, build, and test execution (`reviewer` = tester) before accepting any change.
- **Exception — Confirm Before Irreversible Changes**: "No plan documents" does not mean "no alignment". Before implementing changes that are hard to reverse (new/altered DB migrations or data backfills, auth/JWT/OAuth/ban/credit-governance behavior, IAM/CloudFormation resource replacement, breaking `openapi.yaml` changes), state the intended change in a few lines in chat and get the user's confirmation (`ask_question` or a short message). Never create a separate plan file.
- **Single Source for Philosophy**: This section is the only authoritative statement of the two philosophies above. Agent and skill files reference it instead of restating it.
- **Subtract Before You Add**: Prefer deleting or simplifying over adding layers; keep diffs strictly scoped; zero AI slop (no filler comments, speculative abstractions, or manual codegen wrappers).
- **Fix Root Causes**: Trace defects to the root contract, schema, or domain logic instead of patching symptoms.

## 1. Single Sources of Truth & Codegen Immutability

- **API Contract**: `backend/api/openapi.yaml`
- **Database Schema & Queries**: `backend/db/migration/` and `backend/db/query/`
- **Strict Immutability** (physically enforced by `.agents/hooks.json`):
  - NEVER manually edit `backend/internal/handler/openapi.gen.go`, `backend/internal/repository/*.go`, or `frontend/src/api/generated/**`.
  - NEVER create manual wrapper files (e.g., `openapi_*_wrapper.go`) to work around codegen gaps; update `backend/api/openapi.yaml` or `backend/db/query/*.sql` and regenerate (`make generate`).
  - NEVER modify already-applied/committed migration files in `backend/db/migration/`; always add a new sequential `.up.sql` / `.down.sql` pair.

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
- **`prototyper`** (read/write): Replaces prose planning by building the simplest runnable code/contract structure (or failing reproduction test) and executing it to surface real failures and prove feasibility.
- **`coder`** (read/write): Hardens the validated prototype (or executes direct tasks/fix rounds) into complete, clean production code with full edge cases, codegen, i18n, and unit tests.
- **`reviewer`** (read-only tester & gatekeeper): **Reviewer = Tester** — actively runs lint/vet, typecheck, codegen sync, build, and tests plus security/architecture/diff-minimalism audit to decide whether code passes (`APPROVE`) or returns to `coder` (`REQUEST_CHANGES` / `BLOCK`).
- **`pipeline`** (orchestrator): Coordinates the 3-stage **`prototyper -> coder -> reviewer (tester) -> fix loop`** or dispatches single agents on demand.

### Skill Discovery Matrix (`.agents/skills/` — SSOT)
Before editing or reviewing, judge which skills apply to the task or touched paths and read their `SKILL.md` files in parallel:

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
