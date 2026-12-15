#!/usr/bin/env python3
"""Stdio MCP server for support-hub."""

import base64
import json
import os
import sys
from typing import Any

import requests

DEFAULT_ENV_FILE = os.path.expanduser("~/.config/support-hub-mcp.env")
PROTOCOL_VERSION = "2024-11-05"


def load_config() -> tuple[str, str]:
    """Load SUPPORT_HUB_URL and SUPPORT_HUB_TOKEN from env or config file."""
    url = os.environ.get("SUPPORT_HUB_URL", "").strip().rstrip("/")
    token = os.environ.get("SUPPORT_HUB_TOKEN", "").strip()
    if (not url or not token) and os.path.exists(DEFAULT_ENV_FILE):
        with open(DEFAULT_ENV_FILE, "r", encoding="utf-8") as fh:
            for line in fh:
                line = line.strip()
                if not line or line.startswith("#") or "=" not in line:
                    continue
                k, v = line.split("=", 1)
                k, v = k.strip(), v.strip()
                if k == "SUPPORT_HUB_URL" and not url:
                    url = v.rstrip("/")
                elif k == "SUPPORT_HUB_TOKEN" and not token:
                    token = v
    if not url:
        url = "http://127.0.0.1:8098"
    if not token:
        raise RuntimeError(
            f"SUPPORT_HUB_TOKEN is not set and not found in {DEFAULT_ENV_FILE}"
        )
    return url, token


class SupportHubClient:
    """Thin HTTP client for support-hub admin API using Bearer CLI token."""

    def __init__(self, base_url: str, token: str) -> None:
        self.base_url = base_url
        self.session = requests.Session()
        self.session.headers.update({"Authorization": f"Bearer {token}"})

    def get_clients(self) -> list[dict[str, Any]]:
        resp = self.session.get(f"{self.base_url}/admin/api/clients", timeout=15)
        resp.raise_for_status()
        return resp.json()

    def resolve_id(self, target: str) -> str:
        target = target.strip()
        clients = self.get_clients()
        for c in clients:
            if c.get("id") == target:
                return target
        low = target.lower()
        for c in clients:
            if (c.get("name") or "").lower() == low:
                return c["id"]
        for c in clients:
            if (c.get("hostname") or "").lower() == low:
                return c["id"]
        raise ValueError(f"Client not found: {target}")

    def exec_command(
        self, targets: list[str], command: str, timeout_sec: int = 60
    ) -> Any:
        ids = [self.resolve_id(t) for t in targets]
        resp = self.session.post(
            f"{self.base_url}/admin/api/bulk",
            json={"ids": ids, "command": command},
            timeout=max(10, timeout_sec),
        )
        resp.raise_for_status()
        return resp.json()

    def list_files(self, target: str, path: str) -> Any:
        cid = self.resolve_id(target)
        resp = self.session.get(
            f"{self.base_url}/admin/api/files/list",
            params={"id": cid, "path": path},
            timeout=30,
        )
        resp.raise_for_status()
        return resp.json()

    def download_file(self, target: str, path: str, max_bytes: int = 131072) -> dict[str, Any]:
        cid = self.resolve_id(target)
        resp = self.session.get(
            f"{self.base_url}/admin/api/files/download",
            params={"id": cid, "path": path},
            timeout=60,
        )
        resp.raise_for_status()
        raw = resp.content
        truncated = len(raw) > max_bytes
        if truncated:
            raw = raw[:max_bytes]
        try:
            text = raw.decode("utf-8")
            return {"encoding": "utf-8", "truncated": truncated, "size": len(resp.content), "content": text}
        except UnicodeDecodeError:
            return {
                "encoding": "base64",
                "truncated": truncated,
                "size": len(resp.content),
                "content": base64.b64encode(raw).decode("ascii"),
            }

    def upload_file(
        self, target: str, path: str, content: str, is_base64: bool = False
    ) -> dict[str, Any]:
        cid = self.resolve_id(target)
        raw = base64.b64decode(content) if is_base64 else content.encode("utf-8")
        filename = os.path.basename(path.replace("\\", "/")) or "upload.bin"
        resp = self.session.post(
            f"{self.base_url}/admin/api/files/upload",
            data={"id": cid, "path": path},
            files={"file": (filename, raw)},
            timeout=60,
        )
        resp.raise_for_status()
        try:
            return resp.json()
        except ValueError:
            return {"status": "ok", "body": resp.text}

    def get_json(self, endpoint: str, target: str) -> Any:
        cid = self.resolve_id(target)
        resp = self.session.get(
            f"{self.base_url}{endpoint}",
            params={"id": cid},
            timeout=30,
        )
        resp.raise_for_status()
        return resp.json()


TOOLS = [
    {
        "name": "list_clients",
        "description": (
            "List computers and devices registered in support-hub with "
            "online/offline status, ID, name, hostname, username, platform, group, note, and telemetry."
        ),
        "inputSchema": {
            "type": "object",
            "properties": {
                "online_only": {
                    "type": "boolean",
                    "description": "Return only currently online clients.",
                    "default": False,
                },
                "group": {
                    "type": "string",
                    "description": "Optional group name filter (case-insensitive).",
                },
            },
        },
    },
    {
        "name": "exec_command",
        "description": (
            "Execute a shell/cmd/PowerShell command via SSH on one or more online computers "
            "registered in support-hub. Target can be client ID, name, or hostname."
        ),
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {
                    "type": "string",
                    "description": "Client ID, name, or hostname (or comma-separated list).",
                },
                "command": {
                    "type": "string",
                    "description": "Command to execute on the remote computer.",
                },
                "timeout_sec": {
                    "type": "integer",
                    "description": "HTTP timeout in seconds (default 60).",
                    "default": 60,
                },
            },
            "required": ["target", "command"],
        },
    },
    {
        "name": "list_files",
        "description": "List files and directories on a remote computer.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {"type": "string", "description": "Client ID, name, or hostname."},
                "path": {"type": "string", "description": "Directory path (e.g. C:/ or C:/Users).", "default": "C:/"},
            },
            "required": ["target"],
        },
    },
    {
        "name": "download_file",
        "description": "Read/download a file from a remote computer.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {"type": "string", "description": "Client ID, name, or hostname."},
                "path": {"type": "string", "description": "Full file path on the remote computer."},
                "max_bytes": {"type": "integer", "description": "Max bytes to return (default 131072).", "default": 131072},
            },
            "required": ["target", "path"],
        },
    },
    {
        "name": "upload_file",
        "description": "Upload a text or base64-encoded file to a remote computer.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {"type": "string", "description": "Client ID, name, or hostname."},
                "path": {"type": "string", "description": "Destination file path on the remote computer."},
                "content": {"type": "string", "description": "File content (UTF-8 text or base64)."},
                "is_base64": {"type": "boolean", "description": "Set true if content is base64.", "default": False},
            },
            "required": ["target", "path", "content"],
        },
    },
    {
        "name": "get_processes",
        "description": "List running processes on a remote computer.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {"type": "string", "description": "Client ID, name, or hostname."},
            },
            "required": ["target"],
        },
    },
    {
        "name": "get_services",
        "description": "List services on a remote computer.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {"type": "string", "description": "Client ID, name, or hostname."},
            },
            "required": ["target"],
        },
    },
    {
        "name": "get_inventory",
        "description": "Get hardware, network, and installed software inventory for a remote computer.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {"type": "string", "description": "Client ID, name, or hostname."},
            },
            "required": ["target"],
        },
    },
    {
        "name": "mikrotik_info",
        "description": "Get structured MikroTik router info: overview, interfaces, clients (DHCP/ARP/Wi-Fi), wifi, or firewall.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "target": {"type": "string", "description": "MikroTik ID or name."},
                "section": {
                    "type": "string",
                    "description": "overview | interfaces | clients | wifi | firewall",
                    "default": "overview",
                },
            },
            "required": ["target"],
        },
    },
]


def call_tool(client: SupportHubClient, name: str, args: dict[str, Any]) -> Any:
    if name == "list_clients":
        online_only = bool(args.get("online_only", False))
        group_filter = (args.get("group") or "").strip().lower()
        result = []
        for c in client.get_clients():
            if online_only and not c.get("online"):
                continue
            if group_filter and (c.get("group") or "").lower() != group_filter:
                continue
            tel = c.get("telemetry") or {}
            result.append(
                {
                    "id": c.get("id"),
                    "name": c.get("name"),
                    "hostname": c.get("hostname"),
                    "username": c.get("username"),
                    "platform": c.get("platform", "win"),
                    "online": c.get("online"),
                    "group": c.get("group"),
                    "note": c.get("note"),
                    "remote_ip": c.get("remote_ip"),
                    "os_version": tel.get("os_version"),
                    "cpu_percent": tel.get("cpu_percent"),
                    "ram_percent": tel.get("ram_percent"),
                    "disk_free_gb": tel.get("disk_free_gb"),
                    "latency_ms": tel.get("latency_ms"),
                }
            )
        return result
    if name == "exec_command":
        targets = [t.strip() for t in args["target"].split(",") if t.strip()]
        return client.exec_command(targets, args["command"], int(args.get("timeout_sec", 60)))
    if name == "list_files":
        return client.list_files(args["target"], args.get("path", "C:/"))
    if name == "download_file":
        return client.download_file(args["target"], args["path"], int(args.get("max_bytes", 131072)))
    if name == "upload_file":
        return client.upload_file(args["target"], args["path"], args["content"], bool(args.get("is_base64", False)))
    if name == "get_processes":
        return client.get_json("/admin/api/processes", args["target"])
    if name == "get_services":
        return client.get_json("/admin/api/services", args["target"])
    if name == "get_inventory":
        return client.get_json("/admin/api/inventory", args["target"])
    if name == "mikrotik_info":
        sec = (args.get("section") or "overview").strip().lower()
        ep_map = {
            "overview": "/admin/api/mikrotik/overview",
            "interfaces": "/admin/api/mikrotik/interfaces",
            "clients": "/admin/api/mikrotik/clients",
            "wifi": "/admin/api/mikrotik/wifi",
            "firewall": "/admin/api/mikrotik/firewall",
        }
        if sec not in ep_map:
            raise ValueError(f"Unknown MikroTik section: {sec}")
        return client.get_json(ep_map[sec], args["target"])
    raise ValueError(f"Unknown tool: {name}")


def send_response(msg: dict[str, Any]) -> None:
    sys.stdout.write(json.dumps(msg, ensure_ascii=False) + "\n")
    sys.stdout.flush()


def main() -> None:
    url, token = load_config()
    client = SupportHubClient(url, token)

    for raw_line in sys.stdin:
        line = raw_line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
        except json.JSONDecodeError as exc:
            send_response({"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": str(exc)}})
            continue

        req_id = req.get("id")
        method = req.get("method")
        params = req.get("params") or {}

        if req_id is None:
            continue

        try:
            if method == "initialize":
                result = {
                    "protocolVersion": PROTOCOL_VERSION,
                    "capabilities": {"tools": {}},
                    "serverInfo": {"name": "support-hub-mcp", "version": "1.0.0"},
                }
            elif method == "ping":
                result = {}
            elif method == "tools/list":
                result = {"tools": TOOLS}
            elif method == "tools/call":
                tool_name = params.get("name", "")
                tool_args = params.get("arguments") or {}
                try:
                    data = call_tool(client, tool_name, tool_args)
                    result = {
                        "content": [{"type": "text", "text": json.dumps(data, ensure_ascii=False, indent=2)}],
                        "isError": False,
                    }
                except Exception as exc:
                    result = {
                        "content": [{"type": "text", "text": f"Error: {exc}"}],
                        "isError": True,
                    }
            else:
                send_response(
                    {"jsonrpc": "2.0", "id": req_id, "error": {"code": -32601, "message": f"Method not found: {method}"}}
                )
                continue

            send_response({"jsonrpc": "2.0", "id": req_id, "result": result})
        except Exception as exc:
            send_response({"jsonrpc": "2.0", "id": req_id, "error": {"code": -32603, "message": str(exc)}})


if __name__ == "__main__":
    main()
