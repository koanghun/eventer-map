import json
import subprocess
import sys
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("guard-immutable.py")
ROOT = Path(__file__).resolve().parents[2]
MIGRATION = "backend/db/migration/000001_init_schema.up.sql"


def decide(name, **args):
    payload = {"cwd": str(ROOT), "toolCall": {"name": name, "args": args}}
    out = subprocess.run(
        [sys.executable, str(SCRIPT)], input=json.dumps(payload), capture_output=True, text=True, check=True
    ).stdout
    return json.loads(out)["decision"]


class GuardTest(unittest.TestCase):
    def test_generated_file_edit_denied(self):
        self.assertEqual(decide("write_file", Path="frontend/src/api/generated/x.ts"), "deny")
        self.assertEqual(decide("edit_file", Path="backend/internal/handler/openapi.gen.go"), "deny")

    def test_regular_file_allowed(self):
        self.assertEqual(decide("write_file", Path="README.md"), "allow")

    def test_shell_mutation_asks(self):
        self.assertEqual(
            decide("run_command", CommandLine="sed -i s/a/b/ backend/internal/handler/openapi.gen.go"), "ask"
        )
        self.assertEqual(
            decide("run_command", CommandLine="echo x > frontend/src/api/generated/a.ts"), "ask"
        )

    def test_shell_read_and_generate_allowed(self):
        self.assertEqual(
            decide("run_command", CommandLine="cat backend/internal/handler/openapi.gen.go | head"), "allow"
        )
        self.assertEqual(decide("run_command", CommandLine="make generate"), "allow")

    def test_committed_migration_protected_new_allowed(self):
        tracked = (
            subprocess.run(
                ["git", "-C", str(ROOT), "cat-file", "-e", f"HEAD:{MIGRATION}"], capture_output=True
            ).returncode
            == 0
        )
        if tracked:
            self.assertEqual(decide("edit_file", Path=MIGRATION), "deny")
        self.assertEqual(decide("write_file", Path="backend/db/migration/999999_new.up.sql"), "allow")


if __name__ == "__main__":
    unittest.main()
