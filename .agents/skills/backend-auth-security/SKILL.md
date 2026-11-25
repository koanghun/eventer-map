---
name: backend-auth-security
description: >-
  Use this skill when working on authentication, JWT, AuthMiddleware, CORS, X or Google OAuth,
  data governance/credit/trust scoring, ban checks, S3 media uploads, or SMTP email verification
  in the Eventer Map Go backend.
---

# Backend Auth, Security & Governance (`backend-auth-security`)

Covers security-critical subsystems in `backend/internal/auth/`, `backend/internal/middleware/`, `backend/internal/service/` (`auth_service.go`, `x_auth_service.go`, `credit_service.go`, `user_service.go`), `backend/internal/storage/`, and `backend/internal/mailer/`.

---

## 1. Authentication & Token Boundaries

### Dual JWT Architecture (`auth_service.go`, `auth_handler.go`)
- **Access Token**: Returned in JSON response body; short-lived; never placed in cookies.
- **Refresh Token**: Set via `buildRefreshTokenCookie()`:
  - `HttpOnly: true`.
  - `Secure: true` automatically whenever `ENV != "local"`.
  - `SameSite`: controlled by `COOKIE_SAMESITE` (`None` default when CloudFront & API Gateway use separate domains; `Lax` + `COOKIE_DOMAIN` when sharing a root domain).
- **Signing Secret**: Loaded via `GetJWTSecret()` from `JWT_SECRET` (local fallback exists ONLY for local dev; production requires strong `JWT_SECRET`).

### `AuthMiddleware` (`backend/internal/middleware/auth.go`)
- Validates `Authorization: Bearer <token>` HMAC signing method and claims.
- **Token Type Isolation**: Explicitly rejects `claims["type"] == "x_reauth"` and `"refresh"` as API Bearer credentials (`401 Unauthorized`).
- Injects parsed `uuid.UUID` under `middleware.UserIDKey` into `r.Context()`.

---

## 2. X OAuth 2.0 PKCE (`internal/auth/`)

- **Confidential Client + PKCE `S256`**: `internal/auth/x_oauth.go` & `internal/service/x_auth_service.go`.
- **OAuth State Store (`internal/auth/oauth_state_store.go`)**:
  - **Production / non-local**: `DynamoDBOAuthStateStore` backed by `OAuthStatesTable` with `expires_at` TTL and atomic conditional `DeleteItem` (prevents replay / CSRF).
  - **Fail-Closed Guard**: When `ENV != "local"` (or running in Lambda) and `DYNAMODB_OAUTH_STATE_TABLE` is missing, X OAuth requests MUST fail closed with `503 X_OAUTH_NOT_CONFIGURED` — never silently fall back to in-memory state in production.
  - **Local dev only**: `InMemoryOAuthStateStore` when `DYNAMODB_OAUTH_STATE_TABLE` is empty and `ENV=local`.

---

## 3. Data Governance & Authorization (`credit_service.go`, `credit_handler.go`)

- **Ban Enforcement (`is_banned = true`)**: Blocked users MUST receive `403 Forbidden` on creation, edit, delete, credit voting, trust voting, and modification request submission.
- **Entity Lifecycle**:
  - `USER` creates `PENDING`; `ADMIN` creates `APPROVED`.
  - `PENDING`: Only author or admin may directly `PUT` / `DELETE`. Active non-author users cast credit votes (`+1`/`-1`/`0`); `>= 5` votes and net score `>= +5` sustained 24h promotes to `APPROVED`; `<= -5` sustained 24h auto-deletes.
  - `APPROVED`: Only admin may directly `PUT` / `DELETE`; users submit `POST /modification-requests`, where trust votes (`+5` / `-5` sustained 24h) auto-apply (`APPLIED`) or auto-delete.
- **Lazy Evaluation (Lambda-safe)**: Sustained 24h transitions run via `CreditService.MaybeProcessSustainedLifecycle(ctx)` with 30-second throttling on request paths — never via background goroutines.

---

## 4. Storage & Mailer

- **S3 Uploader (`internal/storage/s3.go`)**: Uploads media (e.g., artist profiles) to `S3_MEDIA_BUCKET`. Public S3 read policy is scoped strictly to `/artists/profiles/*`, and API Gateway `BinaryMediaTypes` requires `multipart~1form-data`.
- **Email Verification (`internal/mailer/`)**: Uses SMTP when `SMTP_HOST` is set; falls back to `MockMailer` when empty. Never log raw secrets or verification tokens carelessly in production responses.

---

## 5. Verification & Role Checklists

```bash
cd backend && go test -v -race ./internal/auth/... ./internal/service/... ./internal/handler/... ./internal/mailer/...
```

- **Planner**: Check auth token type scope, ban/role/ownership guards, fail-closed OAuth state handling, and `RespondErrorCode` localization keys.
- **Coder**: Enforce `is_banned` & ownership checks in Service layer, keep `AuthMiddleware` token isolation intact, write unit tests for allowed/forbidden/reauth/banned cases.
- **Reviewer**: Audit for privilege escalation, self-voting bypass, `x_reauth`/`refresh` Bearer misuse, missing `is_banned` checks, production in-memory OAuth fallback, or secret leakage in logs/responses.
