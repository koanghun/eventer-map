---
name: ship
description: End-to-end delivery workflow for a feature or bug fix in Eventer Map (prototype -> harden -> self-gate -> reviewer subagent -> fix loop). Use when asked to ship or deliver a task end-to-end.
---

# Ship Workflow

1. **Prototype** — build the smallest runnable slice (or a failing reproduction test for a bug) and run it immediately; iterate on real compiler/test errors rather than speculation.
2. **Harden** — complete edge cases, ban/role/ownership guards, 4-locale i18n, codegen sync, and tests; remove leftover spike code.
3. **Self-gate** — after the final edit, run every applicable verification command (`make verify-codegen`, `make test-be`, `make test-fe`, `node .agents/scripts/check-i18n.js`).
4. **Review** — delegate independent verification to `invoke_subagent(TypeName="reviewer", Role="Reviewer & Tester", Prompt=...)` with the task summary and touched scope.
5. **Fix loop** — on `REQUEST_CHANGES` or `BLOCK`, fix every Critical/Warning finding and gate failure, re-run local gates, and resume the same reviewer via `send_message`. Cap at 2 rounds (or stop immediately if the same finding recurs) and escalate remaining blockers to the user.
6. **Report (Korean, concise)** — state changed files, executed gate commands with pass/fail, `reviewer` verdict, and manual follow-ups (e.g., `make migrateup`, new secrets). Never report completion unless the build passed on the final tree.
