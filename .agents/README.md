# Eventer Map Agent, Rule & Skill Architecture (`.agents/`)

This directory configures Antigravity's **Rules**, **Agents**, and **Skills** for Eventer Map using progressive disclosure and role separation (`planner`, `coder`, `reviewer`, `pipeline`).

---

## 1. Directory Layout

```text
.agents/
├── README.md
├── rules/
│   ├── 00-core-architecture.md   # always_on: invariants + agent/skill routing
│   ├── 10-backend-go.md          # glob: Go net/http, sqlc, PostgreSQL, Lambda
│   ├── 20-frontend-react.md      # glob: React 18, Orval/TanStack Query, Zustand, i18n
│   └── 30-infra-aws-cicd.md      # glob: AWS SAM, IAM, GitHub Actions, Makefile, scripts
├── agents/
│   ├── planner.md                # Read-only planning & skill selection
│   ├── coder.md                  # Implementation & build/test verification
│   ├── reviewer.md               # Read-only security/architecture/quality audit
│   └── pipeline.md               # Full Plan -> Code -> Review orchestrator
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

## 2. Rules (Context-Budgeted)

| File | Trigger | Scope |
| :--- | :--- | :--- |
| `00-core-architecture.md` | `always_on` | API-First & codegen immutability, data governance, auth boundaries, skill routing |
| `10-backend-go.md` | `glob` (`backend/**/*.go`, `*.sql`, `openapi.yaml`, `backend/Makefile`) | `Handler -> Service -> Repository`, Lambda pool/goroutine rules, sqlc |
| `20-frontend-react.md` | `glob` (`frontend/src/**/*.{ts,tsx,css}`, `locales/*.json`) | Orval/TanStack Query vs Zustand, relative imports, `toast.apiError`, 4-locale i18n |
| `30-infra-aws-cicd.md` | `glob` (`template.yaml`, `github-oidc.yaml`, workflows, Makefiles, scripts, `nginx.conf`) | SAM invariants, 6-file env lockstep, secrets hygiene, CI/deploy parity |

---

## 3. Agents (`mainAgent: true` + `subagent: true`)

Every agent supports **both** direct invocation (`agy --agent <name>` or agent picker) **and** subagent delegation (`invoke_subagent` / `run_workflow`):

| Agent | Permissions | Role |
| :--- | :--- | :--- |
| `planner` | Read-only (`read_file`, `run_command`, `search_web`, `ask_question`) | Analyzes requirements, chooses domain skills, outputs 5-section execution plan |
| `coder` | Read/Write (`read_file`, `edit_file`, `write_file`, `run_command`, `manage_task`, `search_web`) | Loads required skills, edits code, runs `make generate` & CI checks |
| `reviewer` | Read-only (`read_file`, `run_command`, `manage_task`, `search_web`) | Independently loads skills from `git diff`, runs checks, outputs `APPROVE` / `REQUEST_CHANGES` / `BLOCK` |
| `pipeline` | Orchestrator (`invoke_subagent`, `send_message`, `manage_subagents`, `run_workflow`, `read_file`, `run_command`, `ask_question`) | Coordinates `planner -> coder -> reviewer` (with up to 2 fix loops) or dispatches single agents |

---

## 4. Usage Examples

### A. Single-Agent (Unit) Invocation
- **CLI**:
  ```bash
  agy --agent planner
  agy --agent coder
  agy --agent reviewer
  ```
- **Chat / Subagent delegation**:
  - Plan only: *"Use the `planner` agent to design a venue bookmark API and UI."*
  - Code only: *"Use the `coder` agent to implement this approved plan: ..."*
  - Review only: *"Use the `reviewer` agent to audit my current `git diff`."*

### B. Full Pipeline Invocation
- **Interactive Orchestration (`pipeline` agent)**:
  - *"Use the `pipeline` agent to plan, implement, and review adding X feature end-to-end."*
- **Autonomous Workflow Script (`run_workflow`)**:
  - `ScriptPath`: `/workspace/eventer-map/.agents/skills/dev-pipeline/scripts/run_pipeline.py`
  - `Args`:
    - Full pipeline: `{"task": "Add venue bookmark feature", "mode": "full", "max_fix_rounds": 2}`
    - Single stage via workflow: `{"task": "Review current git diff", "mode": "review"}`
