#!/usr/bin/env python3
"""Antigravity PreToolUse guardrail for generated codegen files and historical migrations."""

import json
import re
import subprocess
import sys
from pathlib import Path


def allow():
    print(json.dumps({"decision": "allow"}))
    return 0


def deny(reason: str):
    print(json.dumps({"decision": "deny", "reason": reason}, ensure_ascii=False))
    return 0


def ask(reason: str):
    print(json.dumps({"decision": "ask", "reason": reason}, ensure_ascii=False))
    return 0


def find_repo_root(payload: dict) -> Path:
    candidates = []
    for ws in payload.get("workspacePaths") or []:
        if isinstance(ws, str) and ws:
            candidates.append(Path(ws))
    cwd = payload.get("cwd")
    if isinstance(cwd, str) and cwd:
        candidates.append(Path(cwd))
    candidates.append(Path(__file__).resolve().parents[2])

    for candidate in candidates:
        try:
            resolved = candidate.resolve()
        except OSError:
            continue
        if (resolved / ".git").exists():
            return resolved
        for parent in resolved.parents:
            if (parent / ".git").exists():
                return parent
    return Path(__file__).resolve().parents[2]


def is_committed_in_head(repo_root: Path, rel_path: str) -> bool:
    proc = subprocess.run(
        ["git", "-C", str(repo_root), "cat-file", "-e", f"HEAD:{rel_path}"],
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        check=False,
    )
    return proc.returncode == 0


GENERATED_RE = (
    r"backend/internal/handler/openapi\.gen\.go"
    r"|backend/internal/repository/[\w./-]*\.go"
    r"|frontend/src/api/generated/[\w./-]*"
)
MIGRATION_RE = r"backend/db/migration/[\w./-]*\.sql"
MUTATION_RE = re.compile(
    r"(?:^|[\s;&|(])(?:sed\s+(?:-\w*i|--in-place)|perl\s+-\w*i|tee|mv|cp|rm|truncate|install|dd|patch|ed)\b"
    r"|>>?\s*\S"
    r"|\bopen\([^)]*['\"][wa]\+?['\"]"
    r"|\.write(?:_text|_bytes)?\("
    r"|\bgit\s+(?:checkout|restore|apply)\b"
)


def violation(repo_root: Path, rel_path: str):
    if re.fullmatch(GENERATED_RE, rel_path):
        return (
            f"'{rel_path}' is auto-generated codegen output and cannot be edited directly. "
            "Update backend/api/openapi.yaml or backend/db/query/*.sql and run 'make generate'."
        )
    if re.fullmatch(MIGRATION_RE, rel_path) and is_committed_in_head(repo_root, rel_path):
        return (
            f"'{rel_path}' is an already-committed historical DB migration and must not be modified. "
            "Create a new sequential pair with 'migrate create -ext sql -dir db/migration -seq <name>'."
        )
    return None


def command_violation(repo_root: Path, command: str):
    if not MUTATION_RE.search(command):
        return None
    for match in re.finditer(f"{GENERATED_RE}|{MIGRATION_RE}", command):
        reason = violation(repo_root, match.group(0))
        if reason:
            return f"Shell command appears to modify a protected file. {reason}"
    return None


def main() -> int:
    try:
        raw = sys.stdin.read()
        if not raw.strip():
            return allow()
        payload = json.loads(raw)
    except Exception:
        return allow()

    tool_call = payload.get("toolCall") or {}
    args = tool_call.get("args") or {}
    if tool_call.get("name") == "run_command":
        command = args.get("CommandLine")
        if isinstance(command, str):
            reason = command_violation(find_repo_root(payload), command)
            if reason:
                return ask(reason)
        return allow()
    target_arg = args.get("Path") or args.get("path") or ""
    if not isinstance(target_arg, str) or not target_arg.strip():
        return allow()

    repo_root = find_repo_root(payload)
    base_dir = Path(payload["cwd"]).resolve() if isinstance(payload.get("cwd"), str) and payload.get("cwd") else repo_root

    target_path = Path(target_arg)
    if not target_path.is_absolute():
        target_path = base_dir / target_path

    try:
        rel_path = target_path.resolve().relative_to(repo_root.resolve()).as_posix()
    except ValueError:
        return allow()

    reason = violation(repo_root, rel_path)
    if reason:
        return deny(reason)

    return allow()


if __name__ == "__main__":
    sys.exit(main())
