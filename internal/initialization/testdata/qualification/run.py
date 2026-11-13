#!/usr/bin/env python3
"""Qualify initialization with an installed OpenLune binary and real local Git.

Usage: python3 run.py /absolute/path/to/openlune
Uses temporary repositories and an empty home. No client, network or model call.
"""

import hashlib
import json
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile


def snapshot(root):
    return {
        str(path.relative_to(root)): (
            hashlib.sha256(path.read_bytes()).hexdigest(),
            path.stat().st_mtime_ns,
            path.stat().st_mode,
        )
        for path in root.rglob("*") if path.is_file()
    }


def manifest(root, path, name, git, arguments):
    target = root / path
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(
        'version: "0.1"\nmcp:\n  repository:\n'
        f'    name: {name}\n    transport: stdio\n    command: /bin/cat\n'
        f'    initialize:\n      command: {json.dumps(git)}\n'
        f'      args: {json.dumps(arguments)}\n'
    )


def main():
    binary = Path(sys.argv[1]).resolve(strict=True)
    git = shutil.which("git")
    assert git, "git must be installed"
    evidence = {
        "host": f"{platform.system()}/{platform.machine()}",
        "binarySHA256": hashlib.sha256(binary.read_bytes()).hexdigest(),
        "git": subprocess.check_output([git, "--version"], text=True).strip(),
        "runs": [],
    }

    with tempfile.TemporaryDirectory(prefix="openlune-4c-") as directory:
        sandbox = Path(directory).resolve()
        home = sandbox / "home"
        home.mkdir()
        environment = {
            "HOME": str(home),
            "PATH": "/usr/bin:/bin:/usr/sbin:/sbin",
            "GIT_CONFIG_NOSYSTEM": "1",
        }
        arguments = ["init", "--bare", "--initial-branch=main", "index.git"]
        evidence["environment"] = {**environment, "HOME": "$SANDBOX/home"}
        evidence["initializer"] = [git, *arguments]

        def run(root, *options, expected=0):
            completed = subprocess.run(
                [str(binary), *options, "--plain"], cwd=root,
                env=environment, capture_output=True, text=True, timeout=30,
            )
            evidence["runs"].append({
                "command": ["openlune", *options, "--plain"],
                "exit": completed.returncode,
                "outcome": [line for line in completed.stdout.splitlines()
                            if line.startswith(("Applied ", "Initialized ", "Managed configuration"))],
                "initializerReportedGitCreation": "Initialized empty Git repository" in completed.stderr,
                "error": completed.stderr.replace(str(sandbox), "$SANDBOX")
                         if completed.returncode else "",
            })
            assert completed.returncode == expected, completed.stderr
            return completed

        root = sandbox / "success"
        root.mkdir()
        manifest(root, "openlune/manifest.yaml", "copilot-repository", git, arguments)
        run(root, "plan", "--client", "copilot-cli")
        assert not (root / "index.git").exists(), "plan ran initialization"
        fresh = run(root, "apply", "--client", "copilot-cli", "--yes")
        assert "Initialized 1 MCP server(s)" in fresh.stdout
        assert (root / "index.git/HEAD").read_text() == "ref: refs/heads/main\n"
        before = snapshot(root)
        repeat = run(root, "apply", "--client", "copilot-cli", "--yes")
        assert "reused 1 successful initialization(s)" in repeat.stdout
        assert snapshot(root) == before, "repeat apply rewrote files"
        run(root, "verify", "--client", "copilot-cli")
        assert snapshot(root) == before, "verify rewrote files"

        manifest(root, "openlune/claude.yaml", "claude-repository", git, arguments)
        attempt_path = ".openlune/initialization/repository.json"
        before_attempt = snapshot(root)[attempt_path]
        second = run(root, "apply", "--client", "claude-code",
                     "--manifest", "openlune/claude.yaml", "--yes")
        assert "reused 1 successful initialization(s)" in second.stdout
        assert snapshot(root)[attempt_path] == before_attempt
        run(root, "verify", "--client", "claude-code", "--manifest", "openlune/claude.yaml")

        root = sandbox / "failure"
        root.mkdir()
        manifest(root, "openlune/manifest.yaml", "copilot-repository", git,
                 ["openlune-deliberate-invalid-command"])
        run(root, "apply", "--client", "copilot-cli", "--yes", expected=1)
        for path in [".mcp.json", ".openlune/mcp.json", ".openlune/ownership.json",
                     "openlune/openlune.lock"]:
            assert not (root / path).exists(), f"failure published {path}"
        assert json.loads((root / attempt_path).read_text())["status"] == "failed"
        before = snapshot(root)
        run(root, "apply", "--client", "copilot-cli", "--yes", expected=1)
        assert snapshot(root) == before, "implicit retry changed files"
        manifest(root, "openlune/manifest.yaml", "copilot-repository", git, arguments)
        run(root, "apply", "--client", "copilot-cli", "--retry-init",
            "repository", "--yes")
        assert json.loads((root / attempt_path).read_text())["status"] == "succeeded"
        assert (root / "index.git/HEAD").exists()
        run(root, "verify", "--client", "copilot-cli")

    evidence["result"] = "PASS: fresh, unchanged, second client, failure, explicit retry"
    print(json.dumps(evidence, indent=2))


if __name__ == "__main__":
    main()
