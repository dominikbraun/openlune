#!/usr/bin/env python3
"""Run disposable increment 8 checks; downloads and executes declared packages.

Usage: run.py NEW_BINARY OLD_BINARY EVIDENCE_JSON [SIMULATED_UPGRADE_BINARY]
The old binary must implement the version-5, installation-version-1 workflow.
No AI client or model call is made. All projects and homes are temporary.
"""
import datetime
import hashlib
import json
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile


def snapshot(root):
    result = {}
    for path in root.rglob("*"):
        if path.is_symlink():
            result[str(path.relative_to(root))] = ["link", str(path.readlink())]
        elif path.is_file():
            info = path.stat()
            result[str(path.relative_to(root))] = [
                hashlib.sha256(path.read_bytes()).hexdigest(), info.st_mode, info.st_mtime_ns,
            ]
    return result


def manifest(root, tools, command, args, initializer=None, env=None):
    server = {"transport": "stdio", "command": command, "args": args}
    if tools:
        server["install"] = {"tools": [{"tool": tool, "version": version} for tool, version in tools]}
    if initializer:
        server["initialize"] = initializer
    if env:
        server["env"] = env
    path = root / "openlune/manifest.yaml"
    path.parent.mkdir(parents=True, exist_ok=True)
    # JSON is also valid YAML; values remain literal without custom escaping.
    path.write_text(json.dumps({"version": "0.1", "mcp": {"tool": server}}, indent=2) + "\n")


def main():
    binary, old_binary, evidence_path = [Path(value).resolve() for value in sys.argv[1:4]]
    upgrade = Path(sys.argv[4]).resolve() if len(sys.argv) > 4 else None
    evidence = {
        "checkedAtUTC": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "host": f"{platform.system()}/{platform.machine()}",
        "binarySHA256": hashlib.sha256(binary.read_bytes()).hexdigest(),
        "oldBinarySHA256": hashlib.sha256(old_binary.read_bytes()).hexdigest(),
        "runs": [], "assertions": [],
    }
    with tempfile.TemporaryDirectory(prefix="openlune-increment8-") as temporary:
        sandbox = Path(temporary).resolve()
        home = sandbox / "home"
        home.mkdir()
        environment = {"HOME": str(home), "PATH": "/usr/bin:/bin:/usr/sbin:/sbin"}

        def redact(value):
            return value.replace(str(sandbox), "$SANDBOX").replace(str(old_binary), "$OLD_OPENLUNE").replace(str(binary), "$OPENLUNE")

        def save():
            evidence_path.write_text(json.dumps(evidence, indent=2) + "\n")

        def check(condition, description):
            if not condition:
                raise AssertionError(description)
            evidence["assertions"].append(description)
            save()

        def run(root, *args, executable=binary, expected=0, extra_env=None):
            command = [str(executable), *args]
            if executable in (binary, old_binary) and args[0] != "mcp":
                command.append("--plain")
            completed = subprocess.run(command, cwd=root, env={**environment, **(extra_env or {})},
                                       capture_output=True, text=True, timeout=1200)
            evidence["runs"].append({"project": root.name, "command": [redact(value) for value in command],
                                     "exit": completed.returncode, "stdout": redact(completed.stdout),
                                     "stderr": redact(completed.stderr)})
            save()
            check(completed.returncode == expected, f"{root.name}: {' '.join(args[:2])} exits {expected}")
            return completed

        def apply(root, **options):
            return run(root, "apply", "--client", "copilot-cli", "--yes", **options)

        def records(root):
            return sorted((root / ".openlune/provision/installations").glob("*/launch.json"))

        # Upgrade an actual prior installation and successful version-2 attempt.
        print("Checking legacy transition and launch-only changes", flush=True)
        root = sandbox / "legacy"
        root.mkdir()
        initializer = {"command": "jq", "args": ["--version"], "env": {"MODE": "initializer"}}
        manifest(root, [("jq", "1.8.1")], "jq", ["--version"], initializer, {"MODE": "old"})
        apply(root, executable=old_binary)
        original_records = {str(path): path.read_bytes() for path in records(root)}
        attempt = root / ".openlune/initialization/tool.json"
        manifest(root, [("jq", "1.8.1")], "jq", ["-n", '"launch-only"'], initializer, {"MODE": "shadowed change"})
        result = apply(root)
        check("Initialized 1" not in result.stdout, "legacy: launch-only and shadowed changes do not execute initialization")
        check({str(path): path.read_bytes() for path in records(root)} == original_records,
              "legacy: transition retains installed record bytes and directory")
        check(run(root, "mcp", "run", "--server", "tool").stdout.strip() == '"launch-only"',
              "legacy: saved launch uses changed literal arguments")
        before_attempt = snapshot(root)[str(attempt.relative_to(root))]
        run(root, "apply", "--client", "claude-code", "--yes")
        check(snapshot(root)[str(attempt.relative_to(root))] == before_attempt,
              "legacy: same-manifest second client preserves successful attempt")
        apply(root)
        # Reuse needs neither the acquisition binary nor disposable mise scaffolding.
        shutil.rmtree(root / ".openlune/provision/mise")
        installation = records(root)[0].parent
        for name in ("cache", "state"):
            shutil.rmtree(installation / name)
        (installation / "empty.toml").unlink()
        if upgrade:
            evidence["simulatedUpgradeSHA256"] = hashlib.sha256(upgrade.read_bytes()).hexdigest()
            before_attempt = snapshot(root)[str(attempt.relative_to(root))]
            apply(root, executable=upgrade)
            check(run(root, "mcp", "run", "--server", "tool", executable=upgrade).stdout.strip() == '"launch-only"',
                  "upgrade: changed acquisition pin and revision still launch existing packages without mise")
            check(snapshot(root)[str(attempt.relative_to(root))] == before_attempt,
                  "upgrade: changed provenance constants preserve successful initialization")
            check({str(path): path.read_bytes() for path in records(root)} == original_records,
                  "upgrade: changed provenance constants preserve installed record bytes and directory")
            apply(root)
        before = snapshot(root)
        apply(root)
        run(root, "verify", "--client", "copilot-cli")
        run(root, "mcp", "run", "--server", "tool")
        check(snapshot(root) == before, "legacy: launch, verify and repeat apply preserve all files without mise/cache/state/config")

        # A failed acquisition leaves no uncertain installation, so plain retry works.
        print("Checking acquisition failure and retry", flush=True)
        root = sandbox / "retry"
        root.mkdir()
        manifest(root, [("jq", "1.8.1")], "jq", ["--version"])
        apply(root, expected=1, extra_env={"HTTPS_PROXY": "http://127.0.0.1:1"})
        check(not list((root / ".openlune/provision/installations").glob("*")),
              "retry: acquisition failure creates no installation directory")
        apply(root)
        check(run(root, "mcp", "run", "--server", "tool").stdout.strip() == "jq-1.8.1",
              "retry: plain repeated apply succeeds after acquisition failure")

        # A separate initializer command exercises mise lookup metadata recovery.
        print("Checking npm initialization and command changes", flush=True)
        root = sandbox / "npm"
        root.mkdir()
        tools = [("node", "24.22.3"), ("npm:typescript", "5.9.3")]
        initializer = {"command": "tsc", "args": ["--init"]}
        manifest(root, tools, "node", ["--version"], initializer)
        apply(root)
        before_attempt = snapshot(root)[".openlune/initialization/tool.json"]
        before_config = snapshot(root)["tsconfig.json"]
        for path in records(root)[0].parent.glob("commands/*.json"):
            path.unlink()
        apply(root)
        check(snapshot(root)[".openlune/initialization/tool.json"] == before_attempt,
              "npm: missing lookup recovery preserves successful attempt")
        check(snapshot(root)["tsconfig.json"] == before_config, "npm: lookup recovery does not repeat initializer effects")
        original_records = {str(path): path.read_bytes() for path in records(root)}
        manifest(root, tools, "tsc", ["--version"], initializer)
        apply(root)
        check({str(path): path.read_bytes() for path in records(root)} == original_records,
              "npm: changing command reuses installed tools")
        check(run(root, "mcp", "run", "--server", "tool").stdout.strip() == "Version 5.9.3",
              "npm: changed command launches saved checked executable")
        run(root, "apply", "--client", "claude-code", "--yes")

        print("Checking fresh Python/uv/HTTPie and direct mise", flush=True)
        root = sandbox / "python"
        root.mkdir()
        tools = [("python", "3.13.9"), ("uv", "0.12.10"), ("pypi:httpie", "3.2.4")]
        manifest(root, tools, "http", ["--version"])
        apply(root)
        check(run(root, "mcp", "run", "--server", "tool").stdout.strip() == "3.2.4",
              "python: cold Python/uv/HTTPie installation launches requested version")
        record = json.loads(records(root)[0].read_text())
        mise = next((root / ".openlune/provision/mise").glob("*/*/mise"))
        direct = sandbox / "direct-mise"
        direct.mkdir()
        (direct / "mise.toml").write_text("[tools]\n" + "".join(f'{json.dumps(tool)} = {json.dumps(version)}\n' for tool, version in tools))
        direct_env = {"HOME": str(direct / "home"), "MISE_DATA_DIR": str(direct / "data"),
                      "MISE_CACHE_DIR": str(direct / "cache"), "MISE_STATE_DIR": str(direct / "state"),
                      "MISE_CONFIG_DIR": str(direct / "config"), "MISE_SYSTEM_CONFIG_DIR": str(direct / "system"),
                      "MISE_TRUSTED_CONFIG_PATHS": str(direct), "MISE_YES": "1"}
        run(direct, "install", executable=mise, extra_env=direct_env)
        check(run(direct, "exec", "--", "http", "--version", executable=mise, extra_env=direct_env).stdout.strip() == "3.2.4",
              "python: normal direct mise installs and launches the same cold recipe")
        evidence["miseVersion"] = record["installation"]["miseVersion"]

        # Explicit paths and literal arguments work under -C without changing PATH.
        root = sandbox / "relative"
        root.mkdir()
        script = root / "scripts with spaces/server"
        script.parent.mkdir()
        script.write_text('#!/bin/sh\nprintf "%s\\n" "$1"\n')
        script.chmod(0o700)
        manifest(root, [], "./scripts with spaces/server", ["literal $VALUE"])
        run(sandbox, "apply", "-C", str(root), "--client", "copilot-cli", "--yes")
        check(run(sandbox, "mcp", "run", "-C", str(root), "--server", "tool").stdout.strip() == "literal $VALUE",
              "relative: -C resolves explicit path with spaces and preserves literal arguments")

    evidence["cleanup"] = "Temporary repositories, downloads, installations and fake homes removed."
    evidence["result"] = "PASS"
    evidence_path.write_text(json.dumps(evidence, indent=2) + "\n")
    print("PASS", flush=True)


if __name__ == "__main__":
    main()
