#!/usr/bin/env python3
"""Qualify real managed initialization; downloads and executes trusted packages.

Usage: python3 run.py /absolute/path/to/openlune /path/to/evidence.json
Uses temporary repositories and an empty home; removes them even on failure.
No AI client, model call or MCP protocol exchange is involved.
"""

import datetime
import hashlib
import json
from pathlib import Path
import platform
import subprocess
import sys
import tempfile


def snapshot(root):
    """Compare regular files' bytes, modes and modification times, plus links."""
    result = {}
    for path in root.rglob("*"):
        if path.is_symlink():
            result[str(path.relative_to(root))] = ("link", str(path.readlink()))
        elif path.is_file():
            result[str(path.relative_to(root))] = (
                hashlib.sha256(path.read_bytes()).hexdigest(),
                path.stat().st_mtime_ns,
                path.stat().st_mode,
            )
    return result


def manifest(root, path, name, arguments):
    target = root / path
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(
        'version: "0.1"\nmcp:\n  typescript:\n'
        f'    name: {name}\n    transport: stdio\n'
        '    command: node\n    args: [--version]\n'
        '    install:\n      tools:\n'
        '        - tool: node\n          version: "24.22.3"\n'
        '        - tool: npm:typescript\n          version: "5.9.3"\n'
        '    initialize:\n      command: tsc\n'
        f'      args: {json.dumps(arguments)}\n'
    )


def main():
    binary = Path(sys.argv[1]).resolve(strict=True)
    evidence_path = Path(sys.argv[2]).resolve()
    evidence = {
        "checkedAtUTC": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "host": f"{platform.system()}/{platform.machine()}",
        "binarySHA256": hashlib.sha256(binary.read_bytes()).hexdigest(),
        "recipe": {"node": "24.22.3", "npm:typescript": "5.9.3"},
        "initializer": ["tsc", "--init"],
        "serverPlaceholder": ["node", "--version"],
        "runs": [],
        "assertions": [],
    }

    with tempfile.TemporaryDirectory(prefix="openlune-managed-init-") as directory:
        sandbox = Path(directory).resolve()
        home = sandbox / "home"
        home.mkdir()
        environment = {"HOME": str(home), "PATH": "/usr/bin:/bin:/usr/sbin:/sbin"}
        evidence["cliEnvironment"] = {**environment, "HOME": "$SANDBOX/home"}

        def redact(value):
            return value.replace(str(sandbox), "$SANDBOX").replace(str(binary), "$OPENLUNE")

        def run(root, *options, expected=0):
            command = [str(binary), *options, "--plain"]
            completed = subprocess.run(
                command, cwd=root, env=environment, capture_output=True,
                text=True, timeout=1200,
            )
            evidence["runs"].append({
                "repository": root.name,
                "command": ["$OPENLUNE", *options, "--plain"],
                "exit": completed.returncode,
                "stdout": redact(completed.stdout),
                "stderr": redact(completed.stderr),
            })
            evidence_path.write_text(json.dumps(evidence, indent=2) + "\n")
            assert completed.returncode == expected, completed.stderr
            return completed

        def check(condition, description):
            assert condition, description
            evidence["assertions"].append(description)

        attempt_path = ".openlune/initialization/typescript.json"
        root = sandbox / "success"
        root.mkdir()
        manifest(root, "openlune/manifest.yaml", "copilot-typescript", ["--init"])
        run(root, "plan", "--client", "copilot-cli")
        check(not (root / "tsconfig.json").exists(), "plan executes no initializer")
        check(not (root / ".openlune/provision").exists(), "plan acquires no mise or packages")
        run(root, "apply", "--client", "copilot-cli", "--yes")
        check((root / "tsconfig.json").is_file(), "fresh initialization creates tsconfig.json")
        check(json.loads((root / attempt_path).read_text())["status"] == "succeeded",
              "fresh managed initialization saves success")

        installations = root / ".openlune/provision/installations"
        launch_paths = list(installations.glob("*/launch.json"))
        check(len(launch_paths) == 1, "fresh apply publishes one managed launch record")
        launch = json.loads(launch_paths[0].read_text())
        lookups = list(launch_paths[0].parent.glob("commands/*.json"))
        check(len(lookups) == 1, "initializer uses a separately prepared managed command lookup")
        lookup = json.loads(lookups[0].read_text())
        check(lookup["name"] == "tsc" and lookup["executable"] != launch["command"],
              "initializer tsc differs from saved server node command")
        managed_environment = dict(item.split("=", 1) for item in launch["environment"])
        versions = {}
        for name, executable in [("node", launch["command"]), ("typescript", lookup["executable"])]:
            versions[name] = subprocess.check_output(
                [executable, "--version"], cwd=root, env=managed_environment, text=True,
                timeout=30,
            ).strip()
        evidence["observedVersions"] = versions
        evidence["miseVersion"] = launch["lock"]["miseVersion"]
        evidence["installations"] = json.loads(redact(json.dumps(launch["installations"])))
        evidence["nativeLockFiles"] = [
            {key: value for key, value in item.items() if key != "content"}
            for item in launch["lock"]["nativeFiles"]
        ]
        evidence["managedLookup"] = json.loads(redact(json.dumps(lookup)))
        evidence["tsconfigSHA256"] = hashlib.sha256((root / "tsconfig.json").read_bytes()).hexdigest()
        before = snapshot(root)
        run(root, "apply", "--client", "copilot-cli", "--yes")
        check(snapshot(root) == before, "unchanged apply preserves every file hash, mode and mtime and every link")
        run(root, "verify", "--client", "copilot-cli")
        check(snapshot(root) == before, "verify preserves every file hash, mode and mtime and every link")

        manifest(root, "openlune/manifest.yaml", "copilot-typescript", ["--init", "--strict"])
        before = snapshot(root)
        run(root, "apply", "--client", "copilot-cli", "--yes", expected=1)
        check(snapshot(root) == before, "changed successful inputs require explicit rerun and make no writes")
        (root / "tsconfig.json").unlink()
        run(root, "apply", "--client", "copilot-cli", "--rerun-init", "typescript", "--yes")
        check((root / "tsconfig.json").is_file(), "explicit changed-input rerun creates tsconfig.json after manual cleanup")

        manifest(root, "openlune/claude.yaml", "claude-typescript", ["--init", "--strict"])
        before_attempt = snapshot(root)[attempt_path]
        before_config = snapshot(root)["tsconfig.json"]
        run(root, "apply", "--client", "claude-code", "--manifest", "openlune/claude.yaml", "--yes")
        check(snapshot(root)[attempt_path] == before_attempt,
              "second client reuses attempt bytes, mode and mtime")
        check(snapshot(root)["tsconfig.json"] == before_config,
              "second client preserves initializer output bytes, mode and mtime")
        run(root, "verify", "--client", "claude-code", "--manifest", "openlune/claude.yaml")

        (root / "tsconfig.json").unlink()
        run(root, "apply", "--client", "copilot-cli", "--manifest", "openlune/manifest.yaml", "--yes")
        check(not (root / "tsconfig.json").exists(), "reuse does not audit or recreate initializer effects")
        run(root, "apply", "--client", "copilot-cli", "--rerun-init", "typescript", "--yes")
        check((root / "tsconfig.json").is_file(), "explicit unchanged-input rerun recreates removed tsconfig.json")

        root = sandbox / "failure"
        root.mkdir()
        manifest(root, "openlune/manifest.yaml", "copilot-typescript", ["--init", "--openlune-deliberate-invalid-option"])
        run(root, "apply", "--client", "copilot-cli", "--yes", expected=1)
        for path in [".mcp.json", ".openlune/mcp.json", ".openlune/ownership.json", "openlune/openlune.lock"]:
            check(not (root / path).exists(), f"initializer failure publishes no {path}")
        check(json.loads((root / attempt_path).read_text())["status"] == "failed",
              "nonzero managed initializer saves failed attempt")
        check(not (root / "tsconfig.json").exists(), "invalid TypeScript option creates no tsconfig.json")
        before = snapshot(root)
        run(root, "apply", "--client", "copilot-cli", "--yes", expected=1)
        check(snapshot(root) == before, "ordinary apply after failure makes no writes and requires explicit retry")
        manifest(root, "openlune/manifest.yaml", "copilot-typescript", ["--init"])
        run(root, "apply", "--client", "copilot-cli", "--retry-init", "typescript", "--yes")
        check(json.loads((root / attempt_path).read_text())["status"] == "succeeded",
              "explicit retry saves success after correcting arguments")
        check((root / "tsconfig.json").is_file(), "explicit retry creates tsconfig.json")
        run(root, "verify", "--client", "copilot-cli")

    evidence["cleanup"] = "Temporary repositories, managed installations, downloaded mise and fake home removed."
    evidence["result"] = "PASS: fresh locked install/init, unchanged and second-client reuse, failure, explicit retry/rerun"
    evidence_path.write_text(json.dumps(evidence, indent=2) + "\n")
    print(evidence["result"])


if __name__ == "__main__":
    main()
