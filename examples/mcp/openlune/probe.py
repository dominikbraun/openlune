"""Small manual stdio MCP fixture, not a production server framework."""

import json
import sys

print("runtime-probe")

for line in sys.stdin:
    request = json.loads(line)
    if "id" not in request:
        continue

    method = request.get("method")
    if method == "initialize":
        result = {
            "protocolVersion": request["params"]["protocolVersion"],
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "openlune-runtime-probe", "version": "1"},
        }
    elif method == "ping":
        result = {}
    elif method == "tools/list":
        result = {
            "tools": [{
                "name": "runtime",
                "description": "Report the Python executable and version.",
                "inputSchema": {"type": "object", "properties": {}},
            }]
        }
    elif method == "tools/call" and request.get("params", {}).get("name") == "runtime":
        result = {
            "content": [{"type": "text", "text": f"{sys.executable}\n{sys.version}"}]
        }
    else:
        print(json.dumps({
            "jsonrpc": "2.0",
            "id": request["id"],
            "error": {"code": -32601, "message": "Unsupported fixture method or tool"},
        }), flush=True)
        continue

    print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "result": result}), flush=True)
