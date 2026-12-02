---
name: api-change
description: Use this skill when adding or modifying an HTTP API endpoint, PostgreSQL migration, or sqlc query in Eventer Map (openapi.yaml -> codegen -> handler/service -> tests -> docs).
---

# API / DB Change Workflow

1. **Contract** — edit `backend/api/openapi.yaml`:
   - `tags`: use `Events`, `Artists`, `Venues`, `Auth`, `User`, `Threads`, `ModificationRequests`, `System` (Orval splits by tag).
   - `operationId`: camelCase (-> `ServerInterface.<Op>` in Go, `use<Op>` in TS); reuse DTOs under `components.schemas`; document `400`/`401`/`403`/`404`/`409`/`503` where relevant.
2. **Schema (DDL only)** — confirm with the user first, then run `cd backend && migrate create -ext sql -dir db/migration -seq <name>`; write `.up.sql` + reversible `.down.sql`.
3. **Queries** — edit `backend/db/query/*.sql` (follow `event.sql` / `event_thread.sql` patterns for cursors, `user_blocks` `NOT EXISTS`, and `SELECT DISTINCT` CTEs).
4. **Generate** — run `make generate` from workspace root (oapi-codegen + sqlc + Orval). Fix source contracts/queries rather than generated output.
5. **Implement** — implement handler in `internal/handler/<domain>_handler.go` (using `middleware.UserIDKey`) and domain logic in `internal/service/<domain>_service.go` + unit tests covering allowed, forbidden, banned, and not-found cases.
6. **i18n** — add `errors.api.<code>` across all 4 locale JSONs for any new `RespondErrorCode`, then run `node .agents/scripts/check-i18n.js`.
7. **Verify** — run `make verify-codegen && make test-be` (plus `make test-fe` if frontend changed).
8. **Docs & Report** — update `wiki/API_SPECIFICATION.md` (endpoints/auth), `wiki/DATABASE_SCHEMA.md`, and `wiki/DATABASE_MIGRATION_GUIDE.md` (schema), and note if manual LAN `cd backend && make migrateup` is required before deploy.
