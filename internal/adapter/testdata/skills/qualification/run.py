#!/usr/bin/env python3
"""Check real Copilot skill discovery and invocation with an isolated local stub.

Run explicitly, never as part of ordinary tests. Output and all client settings
stay in the supplied temporary directory. No credentials or paid model are used.
"""

import argparse
import hashlib
import http.server
import json
import os
import pathlib
import platform
import shutil
import subprocess
import threading
from datetime import datetime
from zoneinfo import ZoneInfo


def snapshot(root):
    files = {}
    for path in sorted(root.rglob("*")):
        if path.is_file():
            info = path.stat()
            files[str(path.relative_to(root))] = {
                "sha256": hashlib.sha256(path.read_bytes()).hexdigest(),
                "mode": info.st_mode,
                "modifiedNS": info.st_mtime_ns,
            }
    return files


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=pathlib.Path, required=True)
    args = parser.parse_args()
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    repository = pathlib.Path(__file__).resolve().parents[5]
    project, home = output / "project", output / "home"
    if project.exists() or home.exists():
        parser.error("use a fresh output directory; project or home already exists")

    shutil.copytree(repository / "example/openlune", project / "openlune")
    home.mkdir()
    binary = output / "openlune"
    environment = {
        "HOME": str(home),
        "PATH": "/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin",
        "TMPDIR": str(output),
        "GIT_CONFIG_NOSYSTEM": "1",
        "COPILOT_HOME": str(home / ".copilot"),
        "COPILOT_OFFLINE": "true",
        "COPILOT_AUTO_UPDATE": "false",
        "COPILOT_TELEMETRY_DISABLED": "true",
        "USE_TGREP": "false",
    }
    copilot = shutil.which("copilot")
    if copilot is None:
        parser.error("Copilot CLI is not installed")

    evidence = {
        "checkedOn": str(datetime.now(ZoneInfo("Europe/Berlin")).date()),
        "host": {"os": platform.system(), "arch": platform.machine()},
        "client": "copilot-cli",
        "status": "failed",
        "executionContext": "temporary Git repository and fake home; local OpenAI-compatible model stub; no credentials or paid model call",
        "checks": {},
        "commands": [],
    }

    def run(executable, arguments, client_environment=None):
        command = [str(executable), *arguments]
        evidence["commands"].append(command)
        result = subprocess.run(
            command,
            cwd=project,
            env=client_environment or environment,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            timeout=60,
        )
        if result.returncode != 0:
            raise RuntimeError(f"{pathlib.Path(executable).name} exited {result.returncode}: {result.stdout}")
        return result.stdout

    try:
        subprocess.run(
            ["go", "build", "-buildvcs=false", "-o", str(binary), "./cmd/openlune"],
            cwd=repository,
            check=True,
            timeout=60,
        )
        evidence["clientVersion"] = run(copilot, ["--no-auto-update", "--version"]).strip()
        run("/usr/bin/git", ["init", "-q"])
        config = home / ".copilot"
        config.mkdir(exist_ok=True)
        (config / "config.json").write_text(json.dumps({"trustedFolders": [str(project)]}))
        run(binary, ["plan", "--client", "copilot-cli", "--manifest", "openlune/skills-only.yaml"])
        run(binary, ["apply", "--yes"])
        run(binary, ["verify"])
        evidence["checks"]["freshApplyAndVerify"] = True

        discovery = json.loads(run(copilot, ["--no-auto-update", "skill", "list", "--json"]))
        (output / "discovery.json").write_text(json.dumps(discovery, indent=2) + "\n")
        rows = discovery if isinstance(discovery, list) else discovery.get("skills", [])
        discovered = [row for row in rows if row.get("name") == "repository-notes"]
        assert discovered, "Copilot did not discover the generated skill"
        evidence["discoveredSkill"] = discovered[0]
        evidence["checks"]["nativeDiscovery"] = True

        requests = []
        body = "Summarize repository changes using the three-part outline: scope, behavior, checks."

        class Provider(http.server.BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_GET(self):
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(b'{"object":"list","data":[{"id":"gpt-4o","object":"model","owned_by":"local"}]}')

            def do_POST(self):
                content = self.rfile.read(int(self.headers.get("Content-Length", "0")))
                requests.append(json.loads(content))
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.end_headers()
                if len(requests) == 1 and body not in json.dumps(requests[0]):
                    # Use the tool and argument schema advertised by this
                    # installed client, rather than guessing a private format.
                    tools = [tool["function"] for tool in requests[0].get("tools", []) if tool.get("type") == "function"]
                    skill_tool = next(tool for tool in tools if tool["name"] == "skill")
                    assert skill_tool["parameters"]["properties"]["skill"]["type"] == "string"
                    chunk = {
                        "id": "skill-smoke", "object": "chat.completion.chunk", "model": "gpt-4o",
                        "choices": [{"index": 0, "delta": {"role": "assistant", "tool_calls": [{
                            "index": 0, "id": "load-repository-notes", "type": "function",
                            "function": {"name": "skill", "arguments": json.dumps({"skill": "repository-notes"})},
                        }]}, "finish_reason": None}],
                    }
                    self.wfile.write(("data: " + json.dumps(chunk) + "\n\n").encode())
                    self.wfile.write(b'data: {"id":"skill-smoke","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}\n\ndata: [DONE]\n\n')
                    return

                self.wfile.write(b'data: {"id":"skill-smoke","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"OpenLune skill smoke complete."},"finish_reason":null}]}\n\n')
                self.wfile.write(b'data: {"id":"skill-smoke","object":"chat.completion.chunk","model":"gpt-4o","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}\n\ndata: [DONE]\n\n')

        provider = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Provider)
        thread = threading.Thread(target=provider.serve_forever, daemon=True)
        thread.start()
        try:
            client_environment = environment | {
                "COPILOT_PROVIDER_BASE_URL": f"http://127.0.0.1:{provider.server_port}/v1",
                "COPILOT_PROVIDER_TYPE": "openai",
                "COPILOT_PROVIDER_WIRE_API": "completions",
                "COPILOT_MODEL": "gpt-4o",
            }
            invocation = run(copilot, [
                "--no-auto-update", "--disable-builtin-mcps", "--no-custom-instructions",
                "--no-ask-user", "-p", "Invoke the repository-notes skill, then reply with the smoke result. Do not use shell or run scripts.",
            ], client_environment)
            (output / "invocation.txt").write_text(invocation)
        finally:
            provider.shutdown()
            provider.server_close()
            thread.join()
            (output / "provider-requests.json").write_text(json.dumps(requests, indent=2) + "\n")

        evidence["providerRequestCount"] = len(requests)
        evidence["invocationMethod"] = "client-advertised skill tool requested by the local model stub"
        assert "OpenLune skill smoke complete." in invocation, "client did not complete against local stub"
        assert body in json.dumps(requests), "invocation did not load the authored skill body into the model request"
        evidence["checks"]["nativeInvocationLoadedBody"] = True

        before = snapshot(project)
        run(binary, ["apply", "--yes"])
        run(binary, ["verify"])
        assert snapshot(project) == before, "unchanged apply or verify wrote project files"
        evidence["checks"]["unchangedApplyAndVerifyZeroWrites"] = True
        evidence["status"] = "passed"
    finally:
        (output / "evidence.json").write_text(json.dumps(evidence, indent=2) + "\n")
        print(json.dumps(evidence, indent=2))


if __name__ == "__main__":
    main()
