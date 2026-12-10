#!/usr/bin/env python3
"""Claude Code PreToolUse guard: blocks edits to codegen output and committed migrations."""

import json
import os
import re
import subprocess
import sys
from pathlib import Path

GENERATED_RE = (
    r"backend/internal/handler/openapi\.gen\.go"
    r"|backend/internal/repository/[\w./-]*\.go"
    r"|frontend/src/api/generated/[\w./-]*"
    r"|bot/internal/api/client\.gen\.go"
)
MIGRATION_RE = r"backend/db/migration/[\w./-]*\.sql"
MUTATION_RE = re.compile(
    r"(?:^|[\s;&|(])(?:sed\s+(?:-\w*i|--in-place)|perl\s+-\w*i|tee|mv|cp|rm|truncate|install|dd|patch|ed)\b"
    r"|>>?\s*\S"
    r"|\bopen\([^)]*['\"][wa]\+?['\"]"
    r"|\.write(?:_text|_bytes)?\("
    r"|\bgit\s+(?:checkout|restore|apply)\b"
)


def decide(decision: str, reason: str) -> int:
    print(json.dumps({
        "hookSpecificOutput": {
            "hookEventName": "PreToolUse",
            "permissionDecision": decision,
            "permissionDecisionReason": reason,
        }
    }, ensure_ascii=False))
    return 0


def in_head(root: Path, rel: str) -> bool:
    return subprocess.run(
        ["git", "-C", str(root), "cat-file", "-e", f"HEAD:{rel}"],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False,
    ).returncode == 0


def violation(root: Path, rel: str):
    if re.fullmatch(GENERATED_RE, rel):
        return (f"'{rel}' is codegen output. Edit backend/api/openapi.yaml or "
                "backend/db/query/*.sql and run 'make generate'.")
    if re.fullmatch(MIGRATION_RE, rel) and in_head(root, rel):
        return (f"'{rel}' is a committed migration. Create a new pair with "
                "'migrate create -ext sql -dir db/migration -seq <name>'.")
    return None


def main() -> int:
    try:
        payload = json.loads(sys.stdin.read() or "{}")
    except Exception:
        return 0

    root = Path(os.environ.get("CLAUDE_PROJECT_DIR") or payload.get("cwd") or ".").resolve()
    tool_input = payload.get("tool_input") or {}

    if payload.get("tool_name") == "Bash":
        command = tool_input.get("command") or ""
        if MUTATION_RE.search(command):
            for m in re.finditer(f"{GENERATED_RE}|{MIGRATION_RE}", command):
                reason = violation(root, m.group(0))
                if reason:
                    return decide("ask", f"Command may modify a protected file. {reason}")
        return 0

    target = tool_input.get("file_path") or tool_input.get("notebook_path") or ""
    if not target:
        return 0
    path = Path(target)
    if not path.is_absolute():
        path = Path(payload.get("cwd") or root) / path
    try:
        rel = path.resolve().relative_to(root).as_posix()
    except ValueError:
        return 0
    reason = violation(root, rel)
    return decide("deny", reason) if reason else 0


if __name__ == "__main__":
    sys.exit(main())
