---
trigger: glob
globs: "**/backend/**/*.go, **/backend/**/*.sql, **/backend/api/openapi.yaml, **/backend/Makefile"
description: Backend Go net/http, sqlc, PostgreSQL, and AWS Lambda serverless rules.
---

# Backend Go & PostgreSQL Rules

## 1. Framework & Layering Constraints

- **Go Stdlib Only (`net/http`)**: External web frameworks (Echo, Gin, Fiber) are strictly forbidden.
- **No ORM (`sqlc` Only)**: All DB access goes through `sqlc`-generated code in `backend/internal/repository/`.
- **Unidirectional Dependency (`Handler -> Service -> Repository`)**:
  - **Handler (`internal/handler/*_handler.go`)**: Implements `oapi-codegen` `ServerInterface` on `*Server`. Handles ONLY parameter extraction, JSON body decoding (`ParseJSON` / size-limited decode), input validation, and HTTP responses (`RespondJSON`, `RespondError`, `RespondErrorCode` in `internal/handler/response.go`). **No business logic in handlers.**
  - **Service (`internal/service/*_service.go`)**: Pure Go domain logic. First parameter of every method MUST be `ctx context.Context`. Never depend on `http.Request` or `http.ResponseWriter`.
  - **Repository (`internal/repository/`)**: Auto-generated via `make generate` (`sqlc generate`). Never hand-edit.
- **Localized API Errors**: When returning user-facing business errors via `RespondErrorCode(w, status, code, message)`, ensure `errors.api.<code>` exists across all 4 frontend locale files (`ko`, `ja`, `en`, `zh`).

## 2. AWS Lambda & Serverless Constraints

- **No Background Goroutines**: Lambda execution freezes between requests. Never spawn persistent background goroutines; use 30-second-throttled lazy evaluation on request paths (see `CreditService.MaybeProcessSustainedLifecycle(ctx)`).
- **NAS PostgreSQL Connection Pool Limits**: Preserve `cmd/server/main.go` serverless pool caps (`MaxOpenConns=2`, `MaxIdleConns=1`, `ConnMaxLifetime=5m`, `ConnMaxIdleTime=1m`) to prevent exhausting NAS PostgreSQL `max_connections`.

## 3. SQL & Migration Conventions

- **sqlc Annotations**: Every query in `backend/db/query/*.sql` MUST start with `-- name: <FuncName> <:one|:many|:exec|:execrows>`.
- **Cursor Pagination**: Avoid `LIMIT + OFFSET` on large lists; use keyset/cursor (`WHERE id > @cursor_id`) or composite tuple cursors (`(t.recommend_count, t.created_at, t.id) < (...)`).
- **Conditional Partial Updates**: Combine `sqlc.narg()` and `COALESCE()`.
- **Foreign Keys**: Use `ON DELETE SET NULL` (not `CASCADE`) for author user references on preserved domain tables (`events`, `venues`, `artists`, `event_threads`, `modification_requests`).
- **Mutual Blocks & Join Dedup**: Filter blocked users bidirectionally in SQL using `NOT EXISTS (SELECT 1 FROM user_blocks ...)` and prevent 1:N join duplicates using `WITH ... AS (SELECT DISTINCT ...)` CTEs.
- **Prefix Search Indexes**: Use `LOWER(official_name) varchar_pattern_ops` / `hiragana varchar_pattern_ops` B-Tree indexes for autocomplete queries.

## 4. Mandatory Backend Verification

Before completing backend work, run and verify:
- `make verify-codegen` (from root, when `openapi.yaml` or `db/query/`/`db/migration/` changed)
- `cd backend && make ci` (runs `go vet ./...`, `go test -v -race ./...`, and `linux/arm64` Lambda `make build`)
