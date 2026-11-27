"""Autonomous Prototype -> Code -> Review/Test -> Fix workflow for Eventer Map.

Invoked via run_workflow(ScriptPath=".../.agents/skills/dev-pipeline/scripts/run_pipeline.py", Args={...}).
Supports modes: "full" (default), "prototype", "code", "review".
"""

import json


PROTOTYPE_SCHEMA = {
    "type": "object",
    "properties": {
        "summary": {"type": "string"},
        "skills_used": {"type": "array", "items": {"type": "string"}},
        "prototype_files": {"type": "array", "items": {"type": "string"}},
        "commands_run": {"type": "array", "items": {"type": "string"}},
        "observed_failures_and_learnings": {"type": "string"},
        "hardening_todos": {"type": "array", "items": {"type": "string"}},
    },
    "required": [
        "summary",
        "skills_used",
        "prototype_files",
        "commands_run",
        "observed_failures_and_learnings",
        "hardening_todos",
    ],
}

CODE_SCHEMA = {
    "type": "object",
    "properties": {
        "summary": {"type": "string"},
        "skills_used": {"type": "array", "items": {"type": "string"}},
        "changed_files": {"type": "array", "items": {"type": "string"}},
        "build_command": {"type": "string"},
        "build_passed": {"type": "boolean"},
        "verification_results": {"type": "string"},
        "notes": {"type": "string"},
    },
    "required": [
        "summary",
        "skills_used",
        "changed_files",
        "build_command",
        "build_passed",
        "verification_results",
    ],
}

REVIEW_SCHEMA = {
    "type": "object",
    "properties": {
        "verdict": {"type": "string", "enum": ["APPROVE", "REQUEST_CHANGES", "BLOCK"]},
        "skills_used": {"type": "array", "items": {"type": "string"}},
        "summary": {"type": "string"},
        "executed_checks": {"type": "array", "items": {"type": "string"}},
        "build_command": {"type": "string"},
        "build_passed": {"type": "boolean"},
        "critical_findings": {"type": "array", "items": {"type": "string"}},
        "warning_findings": {"type": "array", "items": {"type": "string"}},
        "suggestions": {"type": "array", "items": {"type": "string"}},
        "checks_passed": {"type": "boolean"},
    },
    "required": [
        "verdict",
        "skills_used",
        "summary",
        "executed_checks",
        "build_command",
        "build_passed",
        "critical_findings",
        "warning_findings",
        "checks_passed",
    ],
}


PROTOTYPER_SYSTEM_INSTRUCTIONS = (
    "You are the Prototyper for Eventer Map (Stage 1). Follow '계획서는 필요없다. 코드가 명세서다.' "
    "and '예상이 아니라 실패와 검증을 경험한 코드가 항상 옳다.': never write prose plan docs. "
    "Inspect existing code/contracts directly, select applicable .agents/skills/<name>/SKILL.md "
    "files via .agents/rules/00-core-architecture.md, build the simplest runnable structure or "
    "failing reproduction test, run real compile/build and test commands immediately to experience "
    "and record real failures, and hand the live prototype to Coder."
)

CODER_SYSTEM_INSTRUCTIONS = (
    "You are the Coder for Eventer Map (Stage 2). Follow '계획서는 필요없다. 코드가 명세서다.' "
    "and '예상이 아니라 실패와 검증을 경험한 코드가 항상 옳다.': harden the live prototype "
    "(or execute the task/fix findings directly) without prose plan docs, load all applicable "
    ".agents/skills/<name>/SKILL.md files via .agents/rules/00-core-architecture.md, keep diffs "
    "minimal and root-cause focused, write full unit/regression tests, and strictly AFTER your "
    "very last edit run all required codegen, lint/vet, typecheck, test, AND real production "
    "build test commands (`CI=true npm run build` / `make test-fe` for frontend, `cd backend && "
    "make ci` / `make build` for backend). Record exact `build_command` and `build_passed`."
)

REVIEWER_SYSTEM_INSTRUCTIONS = (
    "You are Reviewer = Tester for Eventer Map (Stage 3, strict read-only gatekeeper). Follow "
    "'예상이 아니라 실패와 검증을 경험한 코드가 항상 옳다.': NEVER trust claimed results without "
    "running checks yourself. Inspect `git status --short` and `git diff`, independently select "
    "and read all applicable .agents/skills/<name>/SKILL.md files via "
    ".agents/rules/00-core-architecture.md, actively execute all relevant lint/format, vet, "
    "typecheck, codegen sync, i18n parity, test suites, AND the non-skippable production build "
    "test (`CI=true npm run build` / `make test-fe` for frontend, `cd backend && make ci` / "
    "`make build` for backend) on the final working tree. Audit diff minimalism and "
    "security/governance invariants, record exact `build_command` and `build_passed`, and set "
    "checks_passed=true, build_passed=true, and verdict=APPROVE ONLY if every applicable gate "
    "and the build test pass with zero Critical/Warning issues."
)


async def run_prototype(task: str) -> dict:
    phase("Prototype")
    prompt = (
        f"{PROTOTYPER_SYSTEM_INSTRUCTIONS}\n\n"
        f"Task:\n{task}\n\n"
        "Build the simplest runnable code/contract skeleton (or failing bug reproduction test), "
        "execute real commands to test it, and return your structured handoff via finish."
    )
    proto_res = await agent(
        prompt=prompt,
        schema=PROTOTYPE_SCHEMA,
        role="Prototyper",
        type_name="prototyper",
    )
    log("Prototype summary:", proto_res["summary"])
    log("Prototype files:", ", ".join(proto_res["prototype_files"]))
    return proto_res


async def run_code_and_review(
    task: str, max_fix_rounds: int, prototype_res: dict | None = None
):
    phase("Code")
    coder = agent(
        prompt=CODER_SYSTEM_INSTRUCTIONS,
        schema=CODE_SCHEMA,
        role="Coder",
        type_name="coder",
    )

    if prototype_res is not None:
        code_prompt = (
            f"Task:\n{task}\n\n"
            f"Validated Prototype Handoff (Code Is the Spec):\n"
            f"{json.dumps(prototype_res, ensure_ascii=False, indent=2)}\n\n"
            "Harden the prototype into complete, minimal, production-ready code with full "
            "edge cases, auth/governance guards, 4-locale i18n, codegen sync, and tests, "
            "then run all required verifications."
        )
    else:
        code_prompt = (
            f"Task:\n{task}\n\n"
            "Inspect the relevant code/contracts directly, reproduce any bug with a test first, "
            "implement the changes cleanly, and run all required verifications."
        )

    code_res = await coder(code_prompt, CODE_SCHEMA)
    log(
        "Coder summary:",
        code_res["summary"],
        f"(build_passed={code_res['build_passed']}, build_command={code_res['build_command']})",
    )
    log("Changed files:", ", ".join(code_res["changed_files"]))

    reviewer = agent(
        prompt=REVIEWER_SYSTEM_INSTRUCTIONS,
        schema=REVIEW_SCHEMA,
        role="Reviewer & Tester",
        type_name="reviewer",
    )

    round_num = 0
    review_res = None
    while True:
        phase(f"Review & Test Gate (Round {round_num + 1})")
        review_prompt = (
            f"Original Task:\n{task}\n\n"
            f"Coder Report:\n{json.dumps(code_res, ensure_ascii=False, indent=2)}\n\n"
            "Execute all applicable lint, typecheck, codegen sync, production build test, and "
            "test gates yourself on the final working tree, audit the repository diff, and return "
            "your verdict."
        )
        review_res = await reviewer(review_prompt, REVIEW_SCHEMA)
        log(
            "Review verdict:",
            review_res["verdict"],
            f"(checks_passed={review_res['checks_passed']}, build_passed={review_res['build_passed']})",
            "|",
            review_res["summary"],
        )

        gate_passed = (
            review_res["verdict"] == "APPROVE"
            and review_res["checks_passed"]
            and review_res["build_passed"]
        )
        if gate_passed or round_num >= max_fix_rounds:
            break

        round_num += 1
        phase(f"Fix Round {round_num}")
        fix_prompt = (
            "Reviewer = Tester rejected the submission or a verification/build gate failed. "
            "Fix ALL failed checks (including any build failure) and ALL Critical/Warning findings "
            "below, then re-run every required verification and build test command after your final edit.\n\n"
            f"Build Gate: passed={review_res['build_passed']} command={review_res['build_command']}\n\n"
            f"Executed Checks:\n{json.dumps(review_res['executed_checks'], ensure_ascii=False, indent=2)}\n\n"
            f"Critical Findings:\n{json.dumps(review_res['critical_findings'], ensure_ascii=False, indent=2)}\n\n"
            f"Warning Findings:\n{json.dumps(review_res['warning_findings'], ensure_ascii=False, indent=2)}"
        )
        code_res = await coder(fix_prompt, CODE_SCHEMA)
        log(
            f"Fix Round {round_num} summary:",
            code_res["summary"],
            f"(build_passed={code_res['build_passed']})",
        )

    del coder
    del reviewer
    return code_res, review_res


async def main():
    task = (args.get("task") or "").strip()
    if not task:
        raise ValueError("args['task'] is required and must be non-empty")

    mode = (args.get("mode") or "full").strip().lower()
    if mode not in {"full", "prototype", "code", "review"}:
        raise ValueError(f"Unsupported mode: {mode}")

    max_fix_rounds = int(args.get("max_fix_rounds", 2))

    result = {"mode": mode, "task": task}

    if mode == "prototype":
        result["prototype"] = await run_prototype(task)
    elif mode == "code":
        phase("Code")
        code_res = await agent(
            prompt=(
                f"{CODER_SYSTEM_INSTRUCTIONS}\n\n"
                f"Task:\n{task}\n\n"
                "Implement the changes cleanly, verify builds/tests, and return via finish."
            ),
            schema=CODE_SCHEMA,
            role="Coder",
            type_name="coder",
        )
        log(
            "Coder summary:",
            code_res["summary"],
            f"(build_passed={code_res['build_passed']})",
        )
        result["code"] = code_res
    elif mode == "review":
        phase("Review & Test Gate")
        review_res = await agent(
            prompt=(
                f"{REVIEWER_SYSTEM_INSTRUCTIONS}\n\n"
                f"Review Target / Scope:\n{task}\n\n"
                "Run all applicable lint, build test, and test gates on the final working tree, "
                "audit the diff/files, and return your verdict via finish."
            ),
            schema=REVIEW_SCHEMA,
            role="Reviewer & Tester",
            type_name="reviewer",
        )
        log(
            "Review verdict:",
            review_res["verdict"],
            f"(checks_passed={review_res['checks_passed']}, build_passed={review_res['build_passed']})",
        )
        result["review"] = review_res
    else:
        proto_res = await run_prototype(task)
        code_res, review_res = await run_code_and_review(
            task, max_fix_rounds, prototype_res=proto_res
        )
        result["prototype"] = proto_res
        result["code"] = code_res
        result["review"] = review_res

    print(json.dumps(result, ensure_ascii=False, indent=2))


await main()
