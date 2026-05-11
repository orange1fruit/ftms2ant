#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# ///

from __future__ import annotations

import os
import shlex
import subprocess
import sys
from pathlib import Path


REPO_ROOT = Path(__file__).resolve().parents[2]


def run(cmd: list[str]) -> None:
    print(f"$ {' '.join(shlex.quote(part) for part in cmd)}", flush=True)
    subprocess.run(cmd, cwd=REPO_ROOT, check=True)


def main() -> int:
    env = os.environ.copy()
    env.setdefault("GOFLAGS", "")

    run(
        [
            "go",
            "test",
            "-tags",
            "securitylab",
            "./internal/ant",
            "./internal/ble",
            "./internal/app",
            "-run",
            "TestSecurityLab",
            "-v",
        ]
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
