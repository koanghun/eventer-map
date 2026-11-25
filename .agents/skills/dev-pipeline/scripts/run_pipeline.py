"""Autonomous Plan -> Code -> Review workflow for Eventer Map.

Invoked via run_workflow(ScriptPath=".../run_pipeline.py", Args={...}).
Supports modes: "full" (default), "plan", "code", "review".
"""

import json


PLAN_SCHEMA = {
    "type": "object",
    "properties": {
        "summary": {"type": "string"},
        "skills": {"type": "array", "items": {"type": "string"}},
        "plan_markdown": {"type": "string"},
        "verification_commands": {"type": "array", "items": {"type": "string"}},
    },
    "required": ["summary", "skills", "plan_markdown", "verification_commands"],
}

CODE_SCHEMA = {
    "type": "object",
    "properties": {
        "summary": {"type": "string"},
        "skills_used": {"type": "array", "items": {"type": "string"}},
        "changed_files": {"type": "array", "items": {"type": "string"}},
        "verification_results": {"type": "string"},
        "notes": {"type": "string"},
    },
    "required": ["summary", "skills_used", "changed_files", "verification_results"],
}

REVIEW_SCHEMA = {
    "type": "object",
    "properties": {
        "verdict": {"type": "string", "enum": ["APPROVE", "REQUEST_CHANGES", "BLOCK"]},
        "skills_used": {"type": "array", "items": {"type": "string"}},
        "summary": {"type": "string"},
        "critical_findings": {"type": "array", "items": {"type": "string"}},
        "warning_findings": {"type": "array", "items": {"type": "string"}},
        "suggestions": {"type": "array", "items": {"type": "string"}},
        "checks_passed": {"type": "boolean"},
    },
    "required": [
        "verdict",
        "skills_used",
        "summary",
        "critical_findings",
        "warning_findings",
        "checks_passed",
    ],
}


async def run_plan(task: str):
    phase("Plan")
    prompt = (
        f"Task:\n{task}\n\n"
        "Instructions:\n"
        "1. Inspect relevant workspace files (read-only).\n"
        "2. Select and read every applicable .agents/skills/<name>/SKILL.md.\n"
        "3. Produce a concrete step-by-step plan and exact verification commands.\n"
        "4. Return the structured result via finish."
    )
    plan_res = await agent(
        prompt=prompt,
        schema=PLAN_SCHEMA,
        role="Planner",
        type_name="planner",
    )
    log("Plan summary:", plan_res["summary"])
    log("Planned skills:", ", ".join(plan_res["skills"]))
    return plan_res


async def run_code_and_review(task: str, plan_text: str, max_fix_rounds: int):
    phase("Code")
    coder = agent(
        prompt=(
            "You are the Coder for Eventer Map. Follow the plan and all applicable "
            ".agents/skills/<name>/SKILL.md instructions. Run all required codegen, "
            "typecheck, lint/vet, test, and build checks after your final edit."
        ),
        schema=CODE_SCHEMA,
        role="Coder",
        type_name="coder",
    )

    code_res = await coder(
        f"Task:\n{task}\n\nImplementation Plan:\n{plan_text}\n\n"
        "Implement the changes cleanly and run all required verifications.",
        CODE_SCHEMA,
    )
    log("Coder summary:", code_res["summary"])
    log("Changed files:", ", ".join(code_res["changed_files"]))

    reviewer = agent(
        prompt=(
            "You are the strict read-only Reviewer for Eventer Map. Always inspect "
            "`git status --short` and `git diff`, independently select and read all "
            "applicable .agents/skills/<name>/SKILL.md files, and run non-destructive "
            "verification checks before returning your verdict."
        ),
        schema=REVIEW_SCHEMA,
        role="Reviewer",
        type_name="reviewer",
    )

    round_num = 0
    review_res = None
    while True:
        phase(f"Review (Round {round_num + 1})")
        review_prompt = (
            f"Original Task:\n{task}\n\n"
            f"Coder Report:\n{json.dumps(code_res, ensure_ascii=False, indent=2)}\n\n"
            "Audit the actual repository diff, verify checks, and return your verdict."
        )
        review_res = await reviewer(review_prompt, REVIEW_SCHEMA)
        log("Review verdict:", review_res["verdict"], "|", review_res["summary"])

        if review_res["verdict"] == "APPROVE" or round_num >= max_fix_rounds:
            break

        round_num += 1
        phase(f"Fix Round {round_num}")
        fix_prompt = (
            "The Reviewer requested changes. Fix ALL Critical and Warning findings "
            "below, then re-run all required verification commands.\n\n"
            f"Critical Findings:\n{json.dumps(review_res['critical_findings'], ensure_ascii=False, indent=2)}\n\n"
            f"Warning Findings:\n{json.dumps(review_res['warning_findings'], ensure_ascii=False, indent=2)}"
        )
        code_res = await coder(fix_prompt, CODE_SCHEMA)
        log(f"Fix Round {round_num} summary:", code_res["summary"])

    del coder
    del reviewer
    return code_res, review_res


async def main():
    task = (args.get("task") or "").strip()
    if not task:
        raise ValueError("args['task'] is required and must be non-empty")

    mode = (args.get("mode") or "full").strip().lower()
    if mode not in {"full", "plan", "code", "review"}:
        raise ValueError(f"Unsupported mode: {mode}")

    max_fix_rounds = int(args.get("max_fix_rounds", 2))

    result = {"mode": mode, "task": task}

    if mode == "plan":
        result["plan"] = await run_plan(task)
    elif mode == "code":
        plan_context = (args.get("plan_context") or "No prior plan provided; self-select skills and implement directly.").strip()
        phase("Code")
        code_res = await agent(
            prompt=(
                f"Task:\n{task}\n\nPlan Context:\n{plan_context}\n\n"
                "Select and read all applicable .agents/skills/<name>/SKILL.md files, "
                "implement the changes, verify builds/tests, and return via finish."
            ),
            schema=CODE_SCHEMA,
            role="Coder",
            type_name="coder",
        )
        log("Coder summary:", code_res["summary"])
        result["code"] = code_res
    elif mode == "review":
        phase("Review")
        review_res = await agent(
            prompt=(
                f"Review Target / Scope:\n{task}\n\n"
                "Inspect git status/diff or specified files (read-only), independently "
                "select and read all applicable .agents/skills/<name>/SKILL.md files, "
                "run non-destructive checks, and return your verdict via finish."
            ),
            schema=REVIEW_SCHEMA,
            role="Reviewer",
            type_name="reviewer",
        )
        log("Review verdict:", review_res["verdict"])
        result["review"] = review_res
    else:
        plan_res = await run_plan(task)
        code_res, review_res = await run_code_and_review(
            task, plan_res["plan_markdown"], max_fix_rounds
        )
        result["plan"] = plan_res
        result["code"] = code_res
        result["review"] = review_res

    print(json.dumps(result, ensure_ascii=False, indent=2))


await main()
