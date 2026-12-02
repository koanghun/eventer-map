---
trigger: always_on
description: Core Eventer Map invariants, codegen immutability, governance, auth boundaries, and verification commands.
---

# Eventer Map

API-First, end-to-end type-safe: PostgreSQL + Go (`net/http`, AWS Lambda) + React 18 (TypeScript).

## Working style
- Code, contracts, and tests are the spec (no prose plan docs); prove feasibility with a minimal runnable slice or failing repro test first, then harden.
- Never claim success without running the applicable verification commands after the final edit.
- Confirm briefly in chat before irreversible changes: new/altered DB migrations or backfills, auth/JWT/OAuth/ban/credit-governance behavior, IAM/CloudFormation resource replacement, breaking `openapi.yaml` changes.
- Subtract before you add: scoped diffs, root-cause fixes, no filler comments or speculative abstractions.

## Sources of truth & codegen (enforced by `.agents/hooks.json`)
- API: `backend/api/openapi.yaml` · DB: `backend/db/migration/`, `backend/db/query/` -> `make generate`.
- Never hand-edit `backend/internal/handler/openapi.gen.go`, `backend/internal/repository/*.go`, `frontend/src/api/generated/**`; no manual wrapper workarounds.
- Never edit committed migrations; add a new pair: `cd backend && migrate create -ext sql -dir db/migration -seq <name>`.

## Domain & auth invariants
- `events`/`artists`/`venues`: `USER` creates `PENDING`, `ADMIN` creates `APPROVED`.
- `PENDING`: author/admin may PUT/DELETE; non-author active users credit-vote (`+1/-1/0`); `>=5` votes & net `>=+5` sustained 24h -> `APPROVED`; `<=-5` sustained 24h -> deleted.
- `APPROVED`: admin-only PUT/DELETE; users submit `POST /modification-requests`; trust votes `±5` sustained 24h -> `APPLIED` / deleted.
- `is_banned = true` -> `403` on create/edit/delete/vote/modification request.
- Access token memory-only (`frontend/src/lib/axios.ts`); refresh token in `HttpOnly`+`Secure` cookie; `AuthMiddleware` rejects `x_reauth`/`refresh` as Bearer.
- X OAuth PKCE S256 uses `DynamoDBOAuthStateStore`; fails closed (`503 X_OAUTH_NOT_CONFIGURED`) outside local.
- Logout/withdrawal must call `AuthContext.clearPrivateClientState()`.

## Verification (run what the change touches)
- Codegen changed: `make verify-codegen`
- Backend: `make test-be` (`go vet`, `go test -race`, arm64 Lambda build)
- Frontend: `make test-fe` (`tsc --noEmit`, ESLint, Jest, production build)
- Locales / UI copy / `RespondErrorCode`: `node .agents/scripts/check-i18n.js`
- Full suite: `make ci`

Domain rules load automatically by glob from `.agents/rules/`; workflows live in `.agents/skills/`; delegate to the `reviewer` subagent for independent read-only verification.
