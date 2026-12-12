---
paths:
  - "backend/**/*.go"
  - "backend/**/*.sql"
  - "backend/api/openapi.yaml"
---

# Backend rules
- Stdlib `net/http` only (no Echo/Gin/Fiber). No ORM: DB access only through sqlc code.
- `Handler -> Service -> Repository`:
  - Handler implements `ServerInterface` on `*Server`: params, `ParseJSON`, validation, `RespondJSON`/`RespondError`/`RespondErrorCode` (`internal/handler/response.go`). No business logic.
  - Service: first param `ctx context.Context`; never touches `http.Request`/`ResponseWriter`. Ban/role/ownership checks live here.
- `RespondErrorCode(w, status, code, msg)` → add `errors.api.<code>` to all 4 locale files (`frontend/src/i18n/locales/{ko,ja,en,zh}.json`). The UI never shows the raw `error` text. Return service errors with `respondServiceError`; give one a code in `serviceErrorCodes` when the user needs to know the reason.
- Lambda: no background goroutines; deferred transitions use 30s-throttled lazy evaluation (`CreditService.MaybeProcessSustainedLifecycle(ctx)`).
- Keep `cmd/server/main.go` pool caps (`MaxOpenConns=2`, `MaxIdleConns=1`, `ConnMaxLifetime=5m`, `ConnMaxIdleTime=1m`).

## SQL
- Every query starts with `-- name: <Func> :one|:many|:exec|:execrows`.
- Large lists: keyset/tuple cursors, not `LIMIT + OFFSET`.
- Partial updates: `COALESCE(sqlc.narg('f'), f)` + `updated_at = NOW()`.
- Author FKs on `events`, `venues`, `artists`, `event_threads`, `modification_requests`: `ON DELETE SET NULL`.
- Filter blocked users both ways with `NOT EXISTS (SELECT 1 FROM user_blocks ...)`; dedupe 1:N joins with `SELECT DISTINCT` CTEs.
- Every `.up.sql` needs a safe `.down.sql`. Never run `make migrateup` from CI; if the DB is unreachable, report the pending manual migration.
