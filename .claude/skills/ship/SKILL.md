---
name: ship
description: Run the full Eventer Map pipeline for a feature or bug fix — prototype → harden → independent reviewer gate → fix loop. Use when the user asks to ship or pipeline a task end-to-end.
disable-model-invocation: true
argument-hint: <task description>
---

# Ship: $ARGUMENTS

1. **Prototype** — build the smallest runnable slice (or a failing reproduction test for a bug) and run it right away. Iterate on real compiler/test output, not on predictions.
2. **Harden** — add edge cases, ban/role/ownership guards, 4-locale i18n, codegen sync, and tests. Remove leftover spike code.
3. **Self-gate** — after the final edit, run every verification command from CLAUDE.md that applies to the touched paths.
4. **Review** — delegate to the `reviewer` agent, telling it the task and the touched areas.
5. **Fix loop** — on `REQUEST_CHANGES`/`BLOCK`, fix every Critical/Warning finding and gate failure, re-run the gates, then re-run `reviewer`. Stop after 2 rounds, or if the same finding comes back, and escalate to the user.
6. **Report** (Korean): what changed (files), gate commands with pass/fail, reviewer verdict, manual follow-ups (e.g. `make migrateup`, new secrets).

Never report completion unless the build passed on the final tree.
