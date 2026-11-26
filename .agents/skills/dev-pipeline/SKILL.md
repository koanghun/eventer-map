---
name: dev-pipeline
description: >-
  Use this skill when orchestrating or dispatching the Prototype -> Code -> Review/Test -> Fix
  pipeline, invoking prototyper/coder/reviewer agents individually or together, or running the
  automated workflow script (.agents/skills/dev-pipeline/scripts/run_pipeline.py) in Eventer Map.
---

# Eventer Map Development Pipeline (`dev-pipeline`)

This skill defines how `pipeline` (or any coordinator) orchestrates the 3-stage **`prototyper -> coder -> reviewer (tester)`** workflow under two core philosophies:
- **"계획서는 필요없다. 코드가 명세서다." (Code Is the Spec)**
- **"예상이 아니라 실패와 검증을 경험한 코드가 항상 옳다." (Battle-Tested Code Over Speculation)**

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
   - `reviewer` inspects `git status`/`git diff`, independently selects skills, and runs real lint/build/test gates to decide pass vs return.
4. **Fix Loop**:
   - If `Verdict` is `APPROVE` and all gates pass: finalize and report.
   - If `Verdict` is `REQUEST_CHANGES` or `BLOCK` (or any lint/build/test gate fails): send exact gate failures and findings to `coder` via `send_message`, wait for fixes + re-verification, then re-run `reviewer`.
   - Cap at **2 fix rounds**; if still unresolved, stop and escalate to the user.

### Mode C: Autonomous Scripted Pipeline (`run_workflow`)
For hands-off, schema-validated execution of `full` / `prototype` / `code` / `review` modes:
- Script: [run_pipeline.py](./scripts/run_pipeline.py)
- Call `run_workflow` with `ScriptPath` resolved to `<workspace-root>/.agents/skills/dev-pipeline/scripts/run_pipeline.py`:
  - `Args`:
    - `task` (string, required): Clear description of the feature, bug, or review target.
    - `mode` (string, optional, default `"full"`): `"full"` | `"prototype"` | `"code"` | `"review"`.
    - `max_fix_rounds` (integer, optional, default `2`): Max coder-reviewer fix iterations.

---

## 2. Dynamic Skill Selection (SSOT)

Every agent (`prototyper`, `coder`, `reviewer`) MUST evaluate the task or changed files against the **Skill Discovery Matrix** in `.agents/rules/00-core-architecture.md` and read every matching `SKILL.md` in parallel before acting.

---

## 3. Handoff Quality Standards

- **Prototyper -> Coder**: Report minimal files touched, exact commands executed, real failures encountered & resolved (or reproduced), and concise hardening gaps.
- **Coder -> Reviewer (Tester)**: Report loaded skills, exact files modified, codegen run, and observed command outputs after the final edit.
- **Reviewer (Tester) -> Coder / User**: Record exact lint/build/test commands executed with pass/fail outputs, and ground every `Critical` / `Warning` finding in `file:line` + violated rule/skill/gate + concrete remediation.
