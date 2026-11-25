---
name: dev-pipeline
description: >-
  Use this skill when orchestrating or dispatching the Plan -> Code -> Review pipeline,
  invoking planner/coder/reviewer agents individually or together, or running the automated
  workflow script (.agents/skills/dev-pipeline/scripts/run_pipeline.py) in Eventer Map.
---

# Eventer Map Development Pipeline (`dev-pipeline`)

This skill defines how `pipeline` (or any coordinator) orchestrates `planner`, `coder`, and `reviewer`, and how every agent dynamically selects domain skills.

---

## 1. Execution Modes

### Mode A: Single-Stage Invocation (Unit Mode)
Invoke only the requested agent via `invoke_subagent` (or `agy --agent <name>`):
- **Plan only**: `TypeName="planner"` — Read-only impact analysis and implementation plan.
- **Code only**: `TypeName="coder"` — Execute an already-approved plan or small direct fix.
- **Review only**: `TypeName="reviewer"` — Read-only audit of current `git diff`, branch, or target files.

### Mode B: Full Interactive Pipeline (`planner -> coder -> reviewer -> fix`)
Use `invoke_subagent` + `send_message` when user checkpoints or interactive clarification may be needed:
1. **Plan**: `invoke_subagent(TypeName="planner", Role="Feature Planner", Prompt=...)`
   - Optional checkpoint: if the plan alters DB schema, auth/governance rules, or AWS infra, summarize the plan for user confirmation before coding (unless user requested end-to-end autonomy).
2. **Code**: `invoke_subagent(TypeName="coder", Role="Feature Implementer", Prompt=...)`
   - Pass the full plan, exact target paths, required skills, and mandatory verification commands.
3. **Review**: `invoke_subagent(TypeName="reviewer", Role="Code & Security Reviewer", Prompt=...)`
   - Instruct the reviewer to inspect `git status`/`git diff`, independently select skills, and run verification checks.
4. **Fix Loop**:
   - If `Verdict` is `APPROVE`: finalize and report.
   - If `Verdict` is `REQUEST_CHANGES` or `BLOCK`: send the findings to the `coder` subagent via `send_message`, wait for completion + re-verification, then re-invoke/message `reviewer`.
   - Cap at **2 fix rounds**; if still unresolved, stop and escalate to the user.

### Mode C: Autonomous Scripted Pipeline (`run_workflow`)
For hands-off, schema-validated execution of `full` / `plan` / `code` / `review` modes:
- Script: [run_pipeline.py](./scripts/run_pipeline.py)
- Call `run_workflow`:
  - `ScriptPath`: `"/workspace/eventer-map/.agents/skills/dev-pipeline/scripts/run_pipeline.py"`
  - `Args`:
    - `task` (string, required): Clear description of the feature, bug, or review target.
    - `mode` (string, optional, default `"full"`): `"full"` | `"plan"` | `"code"` | `"review"`.
    - `plan_context` (string, optional): Approved plan text when `mode == "code"`.
    - `max_fix_rounds` (integer, optional, default `2`): Max coder-reviewer fix iterations.

---

## 2. Dynamic Skill Selection Matrix (For All Agents)

Every agent (`planner`, `coder`, `reviewer`) MUST evaluate the task or changed files against this matrix and read every matching `SKILL.md` before acting:

| Path / Keyword Signals | Skill |
| :--- | :--- |
| `backend/api/openapi.yaml`, `internal/handler/`, `internal/service/`, new/updated endpoint, Orval/oapi-codegen | `backend-api-contract` |
| `backend/db/migration/`, `backend/db/query/`, `internal/repository/`, `sqlc`, indexes, pagination | `backend-db-sqlc` |
| `internal/auth/`, `internal/middleware/`, `internal/mailer/`, `internal/storage/`, `credit_service`, JWT, OAuth, bans | `backend-auth-security` |
| `frontend/src/components/`, `frontend/src/pages/`, `frontend/src/store/`, TanStack Query, forms, Radix UI, `toast.apiError` | `frontend-feature-dev` |
| `MapPage`, `VenueFormPane`, Google Maps, Nominatim, URL query filters, `xOAuth.ts`, `frontend/src/i18n/locales/*.json` | `frontend-map-i18n` |
| `backend/template.yaml`, `backend/github-oidc.yaml`, `frontend/nginx.conf`, env vars, IAM, CloudFront/S3/DynamoDB | `infra-aws-sam` |
| `.github/workflows/`, `Makefile`, `backend/Makefile`, `scripts/*.sh`, CI checks, AWS deployment | `infra-ci-deploy` |

---

## 3. Handoff Quality Standards

- **Planner -> Coder**: Include exact file paths, symbol names, contract changes, selected skills, and verification commands.
- **Coder -> Reviewer**: Report exact files modified, codegen run, and observed command outputs (never skip checks).
- **Reviewer -> Coder / User**: Ground every `Critical` / `Warning` finding in `file:line` + violated rule/skill + concrete remediation.
