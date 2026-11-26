#!/usr/bin/env python3
"""Antigravity PreToolUse guardrail for generated codegen files and historical migrations."""

import json
import subprocess
import sys
from pathlib import Path


def allow():
    print(json.dumps({"decision": "allow"}))
    return 0


def deny(reason: str):
    print(json.dumps({"decision": "deny", "reason": reason}, ensure_ascii=False))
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

    if (
        rel_path == "backend/internal/handler/openapi.gen.go"
        or (rel_path.startswith("backend/internal/repository/") and rel_path.endswith(".go"))
        or rel_path.startswith("frontend/src/api/generated/")
    ):
        return deny(
            f"'{rel_path}' is auto-generated codegen output and cannot be edited directly. "
            "Update backend/api/openapi.yaml or backend/db/query/*.sql and run 'make generate'."
        )

    if rel_path.startswith("backend/db/migration/") and rel_path.endswith(".sql"):
        if is_committed_in_head(repo_root, rel_path):
            return deny(
                f"'{rel_path}' is an already-committed historical DB migration and must not be modified. "
                "Create a new sequential pair with 'migrate create -ext sql -dir db/migration -seq <name>'."
            )

    return allow()


if __name__ == "__main__":
    sys.exit(main())
