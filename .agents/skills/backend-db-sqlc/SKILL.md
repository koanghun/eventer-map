---
name: backend-db-sqlc
description: >-
  Use this skill when creating PostgreSQL migrations, writing or optimizing SQL queries in
  backend/db/query/, running sqlc code generation, or reviewing database schema/query changes
  in Eventer Map.
---

# Backend Database, Migrations & sqlc (`backend-db-sqlc`)

Eventer Map uses PostgreSQL (hosted in Docker on NAS in production) without an ORM: schema versions are managed via `golang-migrate` and queries are compiled into type-safe Go via `sqlc`.

---

## 1. Step-by-Step Workflow

### Step 1: Create a New Migration (Schema Changes Only)
**NEVER** modify existing migration files under `backend/db/migration/`. Always create a new sequential pair using the local offline binary:
```bash
cd backend
migrate create -ext sql -dir db/migration -seq <change_name>
```
*(Uses `migrate` on `PATH`, e.g., `/usr/local/bin/migrate` or `$(go env GOPATH)/bin/migrate`.)*
If only adding or modifying queries without DDL changes, skip to Step 3.

### Step 2: Author `.up.sql` and `.down.sql`
1. **Foreign Keys**: Preserved domain entities (`events`, `venues`, `artists`, `event_threads`, `modification_requests`) MUST use `ON DELETE SET NULL` on user/author references (not `ON DELETE CASCADE`) so community data survives user withdrawal.
2. **Indexes**:
   - Prefix autocomplete searches: `LOWER(official_name) varchar_pattern_ops` / `hiragana varchar_pattern_ops`.
   - Map/feed filters: partial and composite indexes (e.g., `idx_events_active_created_at`, `idx_event_user_actions_user_status_event`).
3. **Reversibility**: Every `.up.sql` change (`CREATE TABLE`, `ADD COLUMN`, `CREATE INDEX`) MUST have a safe, matching `.down.sql` rollback.
4. **Apply Migration Locally/LAN Only**:
   ```bash
   cd backend && make migrateup
   ```
   *(Never run `migrateup` from GitHub Actions or against an unreachable DB inside a sandbox; report pending manual migration if DB is unreachable.)*

### Step 3: Write `sqlc` Queries (`backend/db/query/*.sql`)
1. **Magic Annotations (Required)**:
   - `-- name: <FuncName> :one` | `:many` | `:exec` | `:execrows`
2. **Cursor Pagination**:
   - Avoid `LIMIT + OFFSET` on unbounded/large tables. Use keyset (`WHERE id > @cursor_id`) or composite tuple cursors:
     `(t.recommend_count, t.created_at, t.id) < (sqlc.narg('cursor_recommend_count')::int, sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid)`
3. **Bidirectional Block Filtering & Join Deduplication**:
   - Exclude mutually blocked users at SQL level via `NOT EXISTS (SELECT 1 FROM user_blocks ub WHERE ...)` (see `event_thread.sql`).
   - Deduplicate 1:N joins with `WITH ... AS (SELECT DISTINCT ...)` CTEs before joining main entity columns (see `event.sql` `ListFollowingArtistsEventsForMap`).
4. **Conditional Partial Updates**:
   - Combine `sqlc.narg('field')` with `COALESCE(sqlc.narg('field'), field)` and `updated_at = NOW()`.

### Step 4: Generate & Verify
```bash
cd backend && make generate   # runs oapi-codegen + sqlc generate
cd backend && make ci         # go vet, go test -v -race, lambda build
```
- **Strict Rule**: NEVER manually edit `backend/internal/repository/*.go`.
- **Lambda DB Pool**: Preserve `cmd/server/main.go` pool settings (`MaxOpenConns=2`, `MaxIdleConns=1`, `ConnMaxLifetime=5m`, `ConnMaxIdleTime=1m`).
- **Docs**: Update `wiki/DATABASE_SCHEMA.md` and `wiki/DATABASE_MIGRATION_GUIDE.md` when schema/migrations change.

---

## 2. Role Checklists

- **Coder**:
  - Verify whether DDL migration is needed, enforce `ON DELETE SET NULL` on preserved author FKs, design indexes and reversible `.down.sql`, generate sequential migration files (if DDL changed), write annotated `sqlc` queries, run `cd backend && make generate && make ci`, update `internal/service/` callers + tests, and note if manual `make migrateup` is required post-merge.
- **Reviewer**:
  - Confirm zero edits to historical migrations or `internal/repository/*.go`, valid `.down.sql`, cursor pagination on lists, `NOT EXISTS` block filters where user content is queried, `ON DELETE SET NULL` for preserved author refs, and passing `make verify-codegen` + `make ci`.
