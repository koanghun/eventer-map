---
trigger: glob
globs: "**/backend/**/*.go, **/backend/**/*.sql, **/backend/api/openapi.yaml"
description: Backend Go net/http, sqlc, PostgreSQL, and AWS Lambda serverless rules.
---

# Backend rules
- Stdlib `net/http` only (no Echo/Gin/Fiber). No ORM: DB access only through `sqlc`-generated code in `backend/internal/repository/`.
- `Handler -> Service -> Repository`:
  - Handler (`internal/handler/*_handler.go`) implements `ServerInterface` on `*Server`: params, `ParseJSON`, validation, `RespondJSON`/`RespondError`/`RespondErrorCode` (`internal/handler/response.go`). No business logic.
  - Service (`internal/service/*_service.go`): first param `ctx context.Context`; never touches `http.Request`/`ResponseWriter`. Ban/role/ownership checks live here.
- `RespondErrorCode(w, status, code, msg)` -> add `errors.api.<code>` to all 4 locale files (`frontend/src/i18n/locales/{ko,ja,en,zh}.json`).
- Lambda: no persistent background goroutines; deferred transitions use 30s-throttled lazy evaluation (`CreditService.MaybeProcessSustainedLifecycle(ctx)`).
- Keep `cmd/server/main.go` pool caps (`MaxOpenConns=2`, `MaxIdleConns=1`, `ConnMaxLifetime=5m`, `ConnMaxIdleTime=1m`).

## SQL & migrations
- Every query starts with `-- name: <Func> :one|:many|:exec|:execrows`.
- Large lists: keyset/tuple cursors, not `LIMIT + OFFSET`.
- Partial updates: `COALESCE(sqlc.narg('f'), f)` + `updated_at = NOW()`.
- Author FKs on `events`, `venues`, `artists`, `event_threads`, `modification_requests`: `ON DELETE SET NULL`.
- Filter blocked users both ways with `NOT EXISTS (SELECT 1 FROM user_blocks ...)`; dedupe 1:N joins with `SELECT DISTINCT` CTEs.
- Prefix autocomplete searches: `LOWER(official_name) varchar_pattern_ops` / `hiragana varchar_pattern_ops`.
- Every `.up.sql` needs a safe `.down.sql`. Run `cd backend && make migrateup` only from local/LAN, never from CI; if DB is unreachable, report the pending manual migration.
