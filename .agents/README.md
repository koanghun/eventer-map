# Eventer Map Agent, Rule, Hook & Skill Architecture (`.agents/`)

This directory configures Antigravity's **Rules**, **Hooks**, **Agents**, and **Skills** for Eventer Map as a 3-stage **`prototyper -> coder -> reviewer (tester)`** pipeline with progressive disclosure and physical immutability guardrails.

---

## 1. Directory Layout

```text
.agents/
├── README.md
├── hooks.json                      # PreToolUse guardrail blocking codegen/historical-migration edits
├── scripts/
│   └── guard-immutable.py          # Stdlib Python hook checking generated files & HEAD migrations
├── rules/
│   ├── 00-core-architecture.md     # always_on: philosophies, invariants, SSOT skill routing matrix
│   ├── 10-backend-go.md            # glob: Go net/http, sqlc, PostgreSQL, Lambda
│   ├── 20-frontend-react.md        # glob: React 18, Orval/TanStack Query, Zustand, i18n
│   └── 30-infra-aws-cicd.md        # glob: AWS SAM, IAM, GitHub Actions, Makefile, scripts
├── agents/
│   ├── prototyper.md               # Stage 1: minimal runnable code/test structure (replaces prose plans)
│   ├── coder.md                    # Stage 2: production hardening, edge cases, codegen, i18n, tests
│   ├── reviewer.md                 # Stage 3: Reviewer = Tester (lint, build, test gate + diff/security audit)
│   └── pipeline.md                 # Prototype -> Code -> Review/Test -> Fix orchestrator
└── skills/
    ├── dev-pipeline/
    │   ├── SKILL.md
    │   └── scripts/run_pipeline.py
    ├── backend-api-contract/SKILL.md
    ├── backend-db-sqlc/SKILL.md
    ├── backend-auth-security/SKILL.md
    ├── frontend-feature-dev/SKILL.md
    ├── frontend-map-i18n/SKILL.md
    ├── infra-aws-sam/SKILL.md
    └── infra-ci-deploy/SKILL.md
```

---

## 2. Coding Philosophies & Physical Guardrails

- **"계획서는 필요없다. 코드가 명세서다." (Code Is the Spec)**:
  - Do not generate intermediate prose plan documents. Executable contracts (`openapi.yaml`, `db/migration/*.sql`, `db/query/*.sql`), minimal runnable prototypes (`prototyper`), generated types, source code, and tests are the single specification.
- **"예상이 아니라 실패와 검증을 경험한 코드가 항상 옳다." (Battle-Tested Code Over Speculation)**:
  - Never rely on mental prediction. `prototyper` compiles and runs the simplest skeleton (or failing reproduction test) to experience real failures early; `coder` hardens and tests it; `reviewer` (`Reviewer = Tester`) actively executes lint, build, codegen sync, and test suites as a hard pass/fail gate.
- **Physical Immutability Guardrail (`.agents/hooks.json`)**:
  - `PreToolUse` (`edit_file|write_file`) runs `.agents/scripts/guard-immutable.py` to physically `deny` direct edits to:
    - `backend/internal/handler/openapi.gen.go`
    - `backend/internal/repository/*.go`
    - `frontend/src/api/generated/**`
    - Committed historical `backend/db/migration/*.sql` files (already in git `HEAD`), while allowing brand-new sequential migration files.

---

## 3. Rules (Context-Budgeted)

| File | Trigger | Scope |
| :--- | :--- | :--- |
| `00-core-architecture.md` | `always_on` | Coding philosophies, API-First & codegen immutability, data governance, auth boundaries, SSOT skill matrix |
| `10-backend-go.md` | `glob` (`backend/**/*.go`, `*.sql`, `openapi.yaml`, `backend/Makefile`) | `Handler -> Service -> Repository`, Lambda pool/goroutine rules, sqlc |
| `20-frontend-react.md` | `glob` (`frontend/src/**/*.{ts,tsx,css}`, `locales/*.json`) | Orval/TanStack Query vs Zustand, relative imports, `toast.apiError`, 4-locale i18n |
| `30-infra-aws-cicd.md` | `glob` (`template.yaml`, `github-oidc.yaml`, workflows, Makefiles, scripts, `nginx.conf`) | SAM invariants, 6-file env lockstep, secrets hygiene, CI/deploy parity |

---

## 4. Agents (`mainAgent: true` + `subagent: true`)

Every agent supports **both** direct invocation (`agy --agent <name>` or agent picker) **and** subagent delegation (`invoke_subagent` / `run_workflow`):

| Agent | Permissions | Role |
| :--- | :--- | :--- |
| `prototyper` | Read/Write (`read_file`, `edit_file`, `write_file`, `run_command`, `manage_task`, `search_web`, `ask_question`) | Stage 1: builds simplest runnable structure or failing reproduction test and runs it to expose real failures |
| `coder` | Read/Write (`read_file`, `edit_file`, `write_file`, `run_command`, `manage_task`, `search_web`, `ask_question`) | Stage 2: hardens prototype (or executes task/fix rounds) into production code, runs `make generate` & CI checks |
| `reviewer` | Read-only (`read_file`, `run_command`, `manage_task`, `search_web`) | Stage 3 (`Reviewer = Tester`): runs lint, vet, typecheck, codegen sync, build & tests + diff/security audit; issues `APPROVE` / `REQUEST_CHANGES` / `BLOCK` |
| `pipeline` | Orchestrator (`invoke_subagent`, `send_message`, `manage_subagents`, `run_workflow`, `read_file`, `run_command`, `ask_question`) | Coordinates `prototyper -> coder -> reviewer (tester)` (with up to 2 fix loops) or dispatches single agents |

---

## 5. Usage Examples

### A. Single-Agent (Unit) Invocation
- **CLI**:
  ```bash
  agy --agent prototyper
  agy --agent coder
  agy --agent reviewer
  ```
- **Chat / Subagent delegation**:
  - Prototype only: *"Use the `prototyper` agent to build a minimal runnable skeleton for venue bookmarks."*
  - Code only: *"Use the `coder` agent to add a venue bookmark endpoint and UI."*
  - Review / Test Gate only: *"Use the `reviewer` agent to run lint/build/test gates and audit my current `git diff`."*

### B. Full 3-Stage Pipeline Invocation (`Prototype -> Code -> Review/Test -> Fix`)
- **Interactive Orchestration (`pipeline` agent)**:
  - *"Use the `pipeline` agent to prototype, implement, and test/review adding X feature end-to-end."*
- **Autonomous Workflow Script (`run_workflow`)**:
  - `ScriptPath`: `<workspace-root>/.agents/skills/dev-pipeline/scripts/run_pipeline.py`
  - `Args`:
    - Full 3-stage pipeline: `{"task": "Add venue bookmark feature", "mode": "full", "max_fix_rounds": 2}`
    - Single stage via workflow: `{"task": "Reproduce bookmark duplicate error with minimal test", "mode": "prototype"}`
    - Review / test gate via workflow: `{"task": "Run gate checks and review current git diff", "mode": "review"}`
