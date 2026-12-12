# Eventer Map

API-First, end-to-end type-safe: PostgreSQL + Go (`net/http`, AWS Lambda) + React 18 (TypeScript).

## Working style
- No prose plan documents: code, contracts, and tests are the spec. Prove feasibility with a minimal runnable slice or a failing reproduction test first, then harden.
- Never claim success without running the real lint/build/test commands below after the final edit.
- Confirm with the user in a few lines before irreversible changes: new/altered migrations or backfills, auth/JWT/OAuth/ban/credit-governance behavior, IAM/CloudFormation resource replacement, breaking `openapi.yaml` changes.
- Subtract before you add: scoped diffs, root-cause fixes, no filler comments or speculative abstractions.

## Sources of truth & codegen (enforced by `.claude/hooks/guard-immutable.py`)
- API: `backend/api/openapi.yaml` · DB: `backend/db/migration/`, `backend/db/query/` → `make generate`
- Never hand-edit `backend/internal/handler/openapi.gen.go`, `backend/internal/repository/*.go`, `frontend/src/api/generated/**`; no manual wrapper workarounds.
- Never modify committed migrations; add a new pair: `cd backend && migrate create -ext sql -dir db/migration -seq <name>`.

## Domain invariants
- `events`/`artists`/`venues`: `USER` creates `PENDING`, `ADMIN` creates `APPROVED`.
- `PENDING`: only author/admin may PUT/DELETE; others credit-vote (`+1/-1/0`). ≥5 votes and net ≥+5 sustained 24h → `APPROVED`; ≤−5 sustained 24h → deleted. An author edit that changes content resets votes if the score is positive.
- `APPROVED`: only admin may PUT/DELETE; users submit `POST /modification-requests`, trust score ≥ entity `credit_score`+1 (clamped to 5–10) → `APPLIED` immediately; ≤−5 → deleted immediately.
- `is_banned = true` → `403` on create/edit/delete/vote/modification request.
- Access token lives only in memory (`frontend/src/lib/axios.ts`); refresh token in HttpOnly+Secure cookie. `AuthMiddleware` rejects `x_reauth`/`refresh` tokens as Bearer.
- X OAuth PKCE S256 uses `DynamoDBOAuthStateStore`; fails closed (`503 X_OAUTH_NOT_CONFIGURED`) outside local.
- Logout/withdrawal must call `AuthContext.clearPrivateClientState()`.

## Verification (run what the change touches)
- Codegen changed: `make verify-codegen`
- Backend: `make test-be` (`go vet`, `go test -race`, arm64 Lambda build)
- Frontend: `cd frontend && npx tsc --noEmit && npm run lint && CI=true npm test -- --watchAll=false && CI=true npm run build`
- Locale files / UI copy / `RespondErrorCode`: `node .claude/scripts/check-i18n.js`
- Everything: `make ci`

Domain-specific rules load automatically from `.claude/rules/`; step-by-step workflows live in `.claude/skills/`. For independent review of a diff, use the `reviewer` agent.
