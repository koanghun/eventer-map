---
name: backend-api-contract
description: >-
  Use this skill when adding, modifying, or reviewing HTTP API endpoints in Eventer Map.
  Covers OpenAPI 3.0 authoring (backend/api/openapi.yaml), oapi-codegen and Orval code generation,
  Go net/http Handler and Service layer patterns, machine-readable error codes, and wiki sync.
---

# Backend API Contract & Codegen (`backend-api-contract`)

Eventer Map uses `backend/api/openapi.yaml` as the Single Source of Truth to generate both the Go `ServerInterface` (`oapi-codegen`) and React TanStack Query v5 hooks (`Orval`).

---

## 1. Step-by-Step Workflow

### Step 1: Update `backend/api/openapi.yaml`
1. Define `path`, HTTP `method`, `tags`, `operationId`, `parameters`/`requestBody`, and `responses`.
2. **Conventions**:
   - **`tags`**: Orval uses `tags-split` mode (`frontend/src/api/generated/<tag>/`). Use standard tags: `Events`, `Artists`, `Venues`, `Auth`, `User`, `Threads`, `ModificationRequests`, `System`.
   - **`operationId`**: Use clear `camelCase` (becomes `ServerInterface.<OperationId>` in Go and `use<OperationId>` in TypeScript).
   - **DTO Reuse**: Define shared request/response objects under `components.schemas`.
   - **Error Responses**: Document `400`/`401`/`403`/`404`/`409`/`503` consistently when adding protected or validated endpoints.

### Step 2: Run Code Generators
Run from workspace root (or per side):
```bash
# Recommended: regenerate Backend (oapi-codegen + sqlc) & Frontend (Orval)
make generate
```
Or individually:
```bash
cd backend && make generate        # oapi-codegen + sqlc
cd frontend && npm run generate:api # Orval
```
- **Strict Rules**:
  - NEVER manually edit `backend/internal/handler/openapi.gen.go` or `frontend/src/api/generated/**`.
  - NEVER create manual wrapper files (e.g., `openapi_*_wrapper.go`) to work around codegen gaps. Fix `backend/api/openapi.yaml` and rerun `make generate`.

### Step 3: Implement Handler -> Service -> Repository
1. **Handler (`backend/internal/handler/<domain>_handler.go`)**:
   - Check the generated method signature on `ServerInterface` in `internal/handler/openapi.gen.go` and implement it on `*Server`.
   - Responsibilities ONLY: extract path/query params, decode JSON (`ParseJSON` or bounded body decode), validate input, extract authenticated user ID (`middleware.UserIDKey`), call Service, and return response via `internal/handler/response.go`:
     - `RespondJSON(w, status, data)`
     - `RespondError(w, status, message)`
     - `RespondErrorCode(w, status, code, message)` — for user-facing errors localized in frontend `errors.api.<code>` (`frontend/src/i18n/locales/{ko,ja,en,zh}.json`).
2. **Service (`backend/internal/service/<domain>_service.go`)**:
   - Pure Go business logic. First argument of every method MUST be `ctx context.Context`.
   - NEVER import or accept `http.Request` / `http.ResponseWriter`.
   - **Lambda Serverless Constraint**: Do NOT spawn persistent background goroutines. For deferred state transitions, follow the 30s-throttled lazy evaluation pattern (`CreditService.MaybeProcessSustainedLifecycle(ctx)`).

### Step 4: Verify & Sync Docs
```bash
make verify-codegen
cd backend && make ci
cd frontend && npx tsc --noEmit
```
Update `wiki/API_SPECIFICATION.md` when endpoints, schemas, or authorization policies change.

---

## 2. Role Checklists

- **Planner**:
  - Verify `tags`, `operationId`, request/response schemas, auth requirements (`AuthMiddleware`), `is_banned` / governance status checks, and whether frontend i18n `errors.api.<CODE>` keys are needed.
- **Coder**:
  - Edit `openapi.yaml` -> run `make generate` -> implement Handler + Service + unit tests -> add `errors.api.<CODE>` across all 4 locale files if using `RespondErrorCode` -> verify `make verify-codegen` & `cd backend && make ci`.
- **Reviewer**:
  - Confirm `make verify-codegen` passes with clean git diff on generated files; verify zero business logic in handlers, `ctx` first arg in services, no manual edits to `openapi.gen.go`, and matching error codes across backend and `ko/ja/en/zh` JSONs.
