#!/usr/bin/env python3
"""Opt-in real CLI provisioning check. Downloads/runs declared trusted packages.

Usage: python3 7d-run.py /absolute/openlune /absolute/evidence.json
Temporary repositories and a fake home are removed after the run. No AI client.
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
    result = {}
    for path in root.rglob('*'):
        if path.is_symlink():
            result[str(path.relative_to(root))] = ('link', str(path.readlink()))
        elif path.is_file():
            info = path.stat()
            result[str(path.relative_to(root))] = (hashlib.sha256(path.read_bytes()).hexdigest(), info.st_mode, info.st_mtime_ns)
    return result


def main():
    binary = Path(sys.argv[1]).resolve(strict=True)
    evidence_path = Path(sys.argv[2]).resolve()
    evidence = {'checkedAtUTC': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                'host': f'{platform.system()}/{platform.machine()}',
                'binarySHA256': hashlib.sha256(binary.read_bytes()).hexdigest(),
                'runs': [], 'assertions': [], 'recipes': {}}
    def check(condition, text):
        assert condition, text
        evidence['assertions'].append(text)
    with tempfile.TemporaryDirectory(prefix='openlune-installation-') as temporary:
        sandbox = Path(temporary).resolve()
        home = sandbox / 'home'
        home.mkdir()
        environment = {'HOME': str(home), 'PATH': '/usr/bin:/bin:/usr/sbin:/sbin'}
        def redact(value):
            return value.replace(str(sandbox), '$SANDBOX').replace(str(binary), '$OPENLUNE')
        def run(root, *args, expected=0):
            command = [str(binary), *args]
            if args[0] != 'mcp':
                command += ['--plain']
            completed = subprocess.run(command, cwd=root, env=environment, capture_output=True, text=True, timeout=1200)
            evidence['runs'].append({'repository': root.name, 'command': ['$OPENLUNE', *command[1:]],
                                     'exit': completed.returncode, 'stdout': redact(completed.stdout), 'stderr': redact(completed.stderr)})
            evidence_path.write_text(json.dumps(evidence, indent=2) + '\n')
            assert completed.returncode == expected, completed.stderr
            return completed
        def manifest(root, tools, command, args, initializer=None, name='tool'):
            text = 'version: "0.1"\nmcp:\n  tool:\n    name: ' + name + '\n    transport: stdio\n'
            text += '    command: ' + command + '\n    args: ' + json.dumps(args) + '\n    install:\n      tools:\n'
            for tool, version in tools:
                text += '        - tool: ' + json.dumps(tool) + '\n          version: ' + json.dumps(version) + '\n'
            if initializer:
                text += '    initialize:\n      command: tsc\n      args: ' + json.dumps(initializer) + '\n'
            path = root / 'openlune/manifest.yaml'
            path.parent.mkdir(exist_ok=True)
            path.write_text(text)
        recipes = {
            'python-uv': ([('python', '3.13.9'), ('uv', '0.12.10'), ('pypi:httpie', '3.2.4')], 'http', ['--version']),
            'npm': ([('node', '24.22.3'), ('npm:typescript', '5.9.3')], 'node', ['--version']),
            'native': ([('jq', '1.8.1')], 'jq', ['--version']),
        }
        for label, (tools, command, args) in recipes.items():
            print('Qualifying', label, flush=True)
            root = sandbox / label
            root.mkdir()
            manifest(root, tools, command, args, ['--init'] if label == 'npm' else None)
            # Old shared locks are no longer an input, even when malformed.
            old_lock = root / 'openlune/openlune.lock'
            old_lock.write_bytes(b'old malformed dependency lock\n')
            old_bytes = old_lock.read_bytes()
            run(root, 'plan', '--client', 'copilot-cli')
            check(not (root / '.openlune/provision').exists(), label + ': plan stays offline')
            run(root, 'apply', '--client', 'copilot-cli', '--yes')
            paths = list((root / '.openlune/provision/installations').glob('*/launch.json'))
            check(len(paths) == 1, label + ': one saved launch record')
            record = json.loads(paths[0].read_text())
            check(record['version'] == 5 and 'lock' not in record, label + ': local record contains no portable dependency lock')
            evidence['recipes'][label] = {'tools': tools, 'observedInstallations': record['installations'],
                                         'miseVersion': record['installation']['miseVersion']}
            # Save all paths redacted before the temporary directory is removed.
            evidence['recipes'][label] = json.loads(redact(json.dumps(evidence['recipes'][label])))
            if label == 'npm':
                check((root / 'tsconfig.json').is_file(), 'npm: separate managed tsc initializer creates tsconfig.json')
            launched = run(root, 'mcp', 'run', '--server', 'tool')
            expected_version = {'python-uv': '3.2.4', 'npm': 'v24.22.3', 'native': 'jq-1.8.1'}[label]
            check(launched.stdout.strip() == expected_version, label + ': saved direct launch returns requested version ' + expected_version)
            before = snapshot(root)
            run(root, 'verify', '--client', 'copilot-cli')
            check(snapshot(root) == before, label + ': verify performs zero writes')
            # Losing managed mise cannot turn unchanged apply into an install.
            mise = root / '.openlune/provision/mise'
            mise.rename(mise.with_name('mise.unavailable'))
            before = snapshot(root)
            run(root, 'apply', '--client', 'copilot-cli', '--yes')
            check(snapshot(root) == before, label + ': unchanged apply performs zero writes without mise')
            run(root, 'mcp', 'run', '--server', 'tool')
            check(snapshot(root) == before, label + ': saved launch performs zero writes without mise')
            check(old_lock.read_bytes() == old_bytes, label + ': obsolete shared lock stays unchanged')
            executable = Path(record['command'])
            executable.rename(executable.with_name(executable.name + '.hidden'))
            before = snapshot(root)
            run(root, 'mcp', 'run', '--server', 'tool', expected=1)
            run(root, 'verify', '--client', 'copilot-cli', expected=1)
            check(snapshot(root) == before, label + ': missing executable fails offline without writes')
    evidence['cleanup'] = 'Temporary repositories, private installations and fake home removed.'
    evidence['result'] = 'PASS: uv-backed Python, npm managed initialization and native jq; fresh apply, saved launch, verify and unchanged zero-write apply'
    evidence_path.write_text(json.dumps(evidence, indent=2) + '\n')
    print(evidence['result'])

if __name__ == '__main__':
    main()
