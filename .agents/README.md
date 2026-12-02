# Eventer Map Antigravity Configuration (`.agents/`)

Token-efficient Antigravity IDE setup using `always_on` + `glob` rules, on-demand skills, a `PreToolUse` immutability hook, and a single read-only `reviewer` subagent.

## Layout

```text
.agents/
├── README.md
├── hooks.json                      # PreToolUse guardrail for codegen outputs & committed migrations
├── scripts/
│   ├── guard-immutable.py          # Blocks direct edits to generated files & HEAD migrations
│   ├── test_guard_immutable.py     # Unit tests for guard-immutable.py
│   └── check-i18n.js               # Verifies ko/ja/en/zh locale key parity
├── rules/
│   ├── 00-core-architecture.md     # always_on: invariants, codegen rules, verification commands
│   ├── 10-backend-go.md            # glob: backend Go/SQL/OpenAPI rules
│   ├── 20-frontend-react.md        # glob: frontend React/Orval/Zustand/i18n rules
│   └── 30-infra-aws-cicd.md        # glob: AWS SAM, backup/restore, CI/CD rules
├── agents/
│   └── reviewer.md                 # Read-only reviewer & test-gate subagent
└── skills/
    ├── api-change/SKILL.md         # OpenAPI/DB migration -> codegen -> handler/service -> docs
    ├── deploy/SKILL.md             # AWS deploy & migration ordering runbook
    └── ship/SKILL.md               # Prototype -> harden -> self-gate -> reviewer -> fix loop
```

## Usage
- **Rules** load automatically (`00-core-architecture.md` always; domain rules on matching file globs).
- **Skills** activate on demand when matching tasks (`api-change`, `deploy`, `ship`).
- **Independent Verification**: Delegate final diff & gate verification to `reviewer` (`invoke_subagent` or `@reviewer`).
