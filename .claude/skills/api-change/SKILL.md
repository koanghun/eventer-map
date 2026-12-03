---
name: api-change
description: Workflow for adding/changing an API endpoint, DB migration, or sqlc query in Eventer Map (openapi.yaml → codegen → handler/service → tests → docs).
---

# API / DB change workflow

1. **Contract** — edit `backend/api/openapi.yaml`:
   - `tags` from `Events`, `Artists`, `Venues`, `Auth`, `User`, `Threads`, `ModificationRequests`, `System` (Orval splits output by tag).
   - camelCase `operationId` (→ `ServerInterface.<Op>` in Go, `use<Op>` in TS). Shared DTOs under `components.schemas`.
   - Document 400/401/403/404/409/503 where relevant.
2. **Schema (DDL only)** — confirm with the user first, then `cd backend && migrate create -ext sql -dir db/migration -seq <name>`; write `.up.sql` + reversible `.down.sql`.
3. **Queries** — edit `backend/db/query/*.sql` (see the reference patterns in `event.sql`/`event_thread.sql` for cursors, block filters, DISTINCT CTEs).
4. **Generate** — `make generate` (root: oapi-codegen + sqlc + Orval). Fix the source instead of the output if anything is off.
5. **Implement** — handler in `internal/handler/<domain>_handler.go` (use the generated signature; user ID from `middleware.UserIDKey`), logic in `internal/service/<domain>_service.go`, plus tests covering allowed, forbidden, banned, and not-found cases.
6. **i18n** — every new `RespondErrorCode` code gets `errors.api.<code>` in all 4 locale files.
7. **Verify** — `make verify-codegen && make test-be` (+ frontend gate if UI changed).
8. **Docs** — update `wiki/API_SPECIFICATION.md` (endpoints/auth), `wiki/DATABASE_SCHEMA.md` and `wiki/DATABASE_MIGRATION_GUIDE.md` (schema).
9. **Report** — if a migration was added, say that `cd backend && make migrateup` must be run manually from LAN (it snapshots first; check for `backup OK`) and must finish before the backend deploys. Never suggest `SKIP_DB_SNAPSHOT=1` as the normal path.
