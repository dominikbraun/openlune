#!/usr/bin/env python3
"""Native Windows Claude managed MCP probe; no model call or MCP tool call.

From the repository root after building openlune.exe:
  python internal/provision/testdata/qualification/windows/claude-run.py OPENLUNE_EXE EVIDENCE_DIR
Requires native Windows amd64, Python, and claude.exe or its standard .cmd wrapper
on PATH. Uses temporary project and client homes; downloads managed Python.
"""
import datetime
import hashlib
import json
import os
import platform
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile


def snapshot(root):
    result = {}
    for path in root.rglob("*"):
        if path.is_file():
            info = path.stat()
            result[str(path.relative_to(root))] = [hashlib.sha256(path.read_bytes()).hexdigest(), info.st_mode, info.st_mtime_ns]
    return result


def main():
    assert sys.platform == "win32" and platform.machine().lower() in {"amd64", "x86_64"}, "native Windows amd64 required"
    binary = Path(sys.argv[1]).resolve()
    evidence_dir = Path(sys.argv[2]).resolve()
    evidence_dir.mkdir(parents=True, exist_ok=True)
    claude = shutil.which("claude")
    assert claude, "claude must be installed on PATH"
    source = Path("internal/cli/mcp_integration_test.go").read_text()
    smoke = re.search(r"const smokeMCPServer = `(.*?)`", source, re.S).group(1)
    evidence = {"checkedAtUTC": datetime.datetime.now(datetime.timezone.utc).isoformat(),
                "binarySHA256": hashlib.sha256(binary.read_bytes()).hexdigest(), "runs": [], "assertions": []}

    with tempfile.TemporaryDirectory(prefix="openlune-windows-claude-") as temporary:
        sandbox = Path(temporary)
        root = sandbox / "project with spaces"
        home = sandbox / "home"
        config = sandbox / "claude"
        for directory in [root / "openlune", home, config]:
            directory.mkdir(parents=True)
        (root / "smoke.py").write_text(smoke)
        server = {"transport": "stdio", "command": "python", "args": [str(root / "smoke.py")],
                  "env": {"PYTHONDONTWRITEBYTECODE": "1"},
                  "install": {"tools": [{"tool": "python", "version": "3.13.9"}]},
                  "initialize": {"command": "python", "args": ["--version"]}}
        (root / "openlune/manifest.yaml").write_text(json.dumps({"version": "0.1", "mcp": {"smoke": server}}, indent=2) + "\n")
        environment = {"HOME": str(home), "PATH": os.environ["PATH"], "CLAUDE_CONFIG_DIR": str(config),
                       "DISABLE_AUTOUPDATER": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
                       "DISABLE_TELEMETRY": "1", "DISABLE_ERROR_REPORTING": "1",
                       "USERPROFILE": str(home), "APPDATA": str(home / "AppData/Roaming"),
                       "LOCALAPPDATA": str(home / "AppData/Local"),
                       "TEMP": str(sandbox), "TMP": str(sandbox)}
        for key in ["SystemRoot", "WINDIR", "COMSPEC", "PATHEXT"]:
            if key in os.environ:
                environment[key] = os.environ[key]

        def redact(text):
            return text.replace(str(sandbox), "$SANDBOX").replace(str(binary), "$OPENLUNE")

        def save():
            (evidence_dir / "claude-result.json").write_text(json.dumps(evidence, indent=2) + "\n")

        def check(condition, description):
            assert condition, description
            evidence["assertions"].append(description)
            save()

        def run(executable, *args):
            command = [str(executable), *args]
            if Path(executable).suffix.lower() in {".cmd", ".bat"}:
                # Only fixed fixture client arguments pass through this wrapper.
                assert all(re.fullmatch(r"[a-zA-Z0-9-]+", arg) for arg in args), "unexpected client fixture argument"
                assert not any(character in str(executable) for character in '%"^\r\n'), "client wrapper path contains command syntax; use claude.exe"
                # A raw Windows command line avoids Python's CRT list quoting
                # around cmd.exe's /c command string.
                interpreter = Path(os.environ["SystemRoot"]) / "System32/cmd.exe"
                command = ('"' + str(interpreter) + '" /d /e:on /v:off /s /c ""'
                           + str(executable) + '" ' + " ".join(args) + '"')
            completed = subprocess.run(command, cwd=root, env=environment,
                                       capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=600)
            evidence["runs"].append({"command": [redact(str(executable)), *args], "exit": completed.returncode,
                                     "stdout": redact(completed.stdout), "stderr": redact(completed.stderr)})
            save()
            check(completed.returncode == 0, f"{' '.join(args[:2])} exited successfully")
            return completed.stdout + completed.stderr

        evidence["clientVersion"] = run(claude, "--version").strip()
        run(binary, "plan", "--client", "claude-code", "--plain")
        fresh = run(binary, "apply", "--yes", "--plain")
        check("Initialized 1 MCP server(s)" in fresh, "fresh apply ran managed initializer")
        entry = json.loads((root / ".mcp.json").read_text())["mcpServers"]["smoke"]
        check(entry["tools"] == ["*"] and entry["command"] == str(binary), "shared entry uses OpenLune saved launch and inherited exposure")
        run(binary, "verify", "--plain")
        shutil.rmtree(root / ".openlune/provision/mise")
        (root / ".claude").mkdir(exist_ok=True)
        (root / ".claude/settings.local.json").write_text(json.dumps({"enableAllProjectMcpServers": True}))
        # Trust only this disposable project; no contributor config is read.
        (config / ".claude.json").write_text(json.dumps({"projects": {str(root): {"hasTrustDialogAccepted": True, "enabledMcpjsonServers": ["smoke"]}}}))
        connected = run(claude, "mcp", "get", "smoke")
        check("Connected" in connected, "Claude connected to managed MCP without mise")
        transcript = (root / "client-evidence.jsonl").read_text()
        check('"method": "initialize"' in transcript and '"method": "tools/list"' in transcript,
              "Claude sent actual initialize and tools/list")
        check(any("/.openlune/provision/installations/" in event.get("executable", "").replace("\\", "/") for event in map(json.loads, transcript.splitlines())) and "3.13.9" in transcript,
              "server reported managed Python 3.13.9")
        check('"method": "tools/call"' not in transcript, "no MCP tool invocation")
        (evidence_dir / "claude-transcript.jsonl").write_text(redact(transcript))
        before = snapshot(root)
        repeat = run(binary, "apply", "--yes", "--plain")
        check("Initialized 0 MCP server(s); reused 1" in repeat, "unchanged apply reused initializer")
        check(snapshot(root) == before, "unchanged apply made no project or installation writes")
        run(binary, "verify", "--plain")
        evidence["result"] = "PASS"
        save()
        print(json.dumps({"result": "PASS", "client": evidence["clientVersion"], "assertions": evidence["assertions"]}, indent=2))


if __name__ == "__main__":
    main()
