---
name: dev-pipeline
description: >-
  Use this skill when orchestrating or dispatching the Prototype -> Code -> Review/Test -> Fix
  pipeline, invoking prototyper/coder/reviewer agents individually or together, or running the
  automated workflow script (.agents/skills/dev-pipeline/scripts/run_pipeline.py) in Eventer Map.
---

# Eventer Map Development Pipeline (`dev-pipeline`)

This skill defines how `pipeline` (or any coordinator) orchestrates the 3-stage **`prototyper -> coder -> reviewer (tester)`** workflow under the philosophies defined in `.agents/rules/00-core-architecture.md` §0.

---

## 1. Execution Modes

### Mode A: Single-Stage Invocation (Unit Mode)
Invoke only the requested agent via `invoke_subagent` (or `agy --agent <name>`):
- **Prototype only**: `TypeName="prototyper"` — Simplest runnable code/contract skeleton or failing bug reproduction test, executed immediately to surface real failures.
- **Code only**: `TypeName="coder"` — Production implementation, edge cases, codegen, i18n, and tests.
- **Review / Test Gate only**: `TypeName="reviewer"` — Read-only `Reviewer = Tester` gate running lint, typecheck, codegen sync, build, tests, and diff/security audit.

### Mode B: Full 3-Stage Interactive Pipeline (`prototyper -> coder -> reviewer -> fix`)
Use `invoke_subagent` + `send_message` when interactive checkpoints may be needed:
1. **Stage 1 — Prototype (`prototyper`)**: `invoke_subagent(TypeName="prototyper", Role="Executable Prototyper", Prompt=...)`
   - Builds the simplest runnable structure (or failing reproduction test) and runs it to prove feasibility and capture real errors/learnings.
2. **Stage 2 — Code (`coder`)**: `invoke_subagent(TypeName="coder", Role="Feature Implementer", Prompt=...)`
   - Pass the user's goal plus `prototyper`'s modified files and failure/verification logs; `coder` hardens it into production code with full tests, codegen, and i18n.
3. **Stage 3 — Review & Test Gate (`reviewer`)**: `invoke_subagent(TypeName="reviewer", Role="Reviewer & Tester", Prompt=...)`
   - `reviewer` inspects `git status`/`git diff`, independently selects skills, and runs real lint, **build test**, and test gates on the final working tree to decide pass vs return.
4. **Fix Loop**:
   - If `Verdict` is `APPROVE` and all gates (including the **Build Test Gate**) pass: finalize and report.
   - If `Verdict` is `REQUEST_CHANGES` or `BLOCK` (or any lint/build/test gate fails): send exact gate failures and findings to `coder` via `send_message`, wait for fixes + re-verification (including re-running the build test), then re-run `reviewer`.
   - Cap at **2 fix rounds**; if still unresolved, or if the same finding recurs after a fix, stop and escalate to the user.

### Mode C: Autonomous Scripted Pipeline (`run_workflow`)
For hands-off, schema-validated execution of `full` / `prototype` / `code` / `review` modes:
- Script: [run_pipeline.py](./scripts/run_pipeline.py)
- Call `run_workflow` with `ScriptPath` resolved to `<workspace-root>/.agents/skills/dev-pipeline/scripts/run_pipeline.py`:
  - `Args`:
    - `task` (string, required): Clear description of the feature, bug, or review target.
    - `mode` (string, optional, default `"full"`): `"full"` | `"prototype"` | `"code"` | `"review"`.
    - `max_fix_rounds` (integer, optional, default `2`): Max coder-reviewer fix iterations.

---

## 2. Mandatory Build Test Gate (필수 빌드 테스트 공정)

Both Mode B (`pipeline` orchestrator) and Mode C (`run_pipeline.py`, enforcing `build_passed == true`) MUST verify that a real production build succeeds on the **final** working tree before finalizing:

- **Frontend touched**: `make test-fe` (or `cd frontend && npx tsc --noEmit && npx eslint "src/**/*.{ts,tsx}" --ignore-pattern "src/api/generated/**" && CI=true npm test -- --watchAll=false && CI=true npm run build`)
- **Backend touched**: `make test-be` (or `cd backend && make ci`, which runs `go vet ./...`, `go test -v -race ./...`, and `make build`)
- **Full-stack / Codegen touched**: `make ci` (`verify-codegen`, `test-be`, `test-fe`)

Rules:
- `coder` MUST run the build test strictly after the very last edit — any subsequent edit invalidates the prior build pass and requires re-running it.
- `reviewer` MUST independently execute the build test on the final working tree and report exact exit status and build artifact/bundle output.
- Never report completion if the build test failed or was skipped.

---

## 3. Dynamic Skill Selection (SSOT)

Every agent (`prototyper`, `coder`, `reviewer`) MUST evaluate the task or changed files against the **Skill Discovery Matrix** in `.agents/rules/00-core-architecture.md` and read every matching `SKILL.md` in parallel before acting.

---

## 4. Handoff Quality Standards

- **Prototyper -> Coder**: Report minimal files touched, exact commands executed, real failures encountered & resolved (or reproduced), and concise hardening gaps.
- **Coder -> Reviewer (Tester)**: Report loaded skills, exact files modified, codegen run, and observed command outputs (including the final build test) after the final edit.
- **Reviewer (Tester) -> Coder / User**: Record exact lint/build/test commands executed with pass/fail outputs (including build exit status & bundle/artifact output), and ground every `Critical` / `Warning` finding in `file:line` + violated rule/skill/gate + concrete remediation.
