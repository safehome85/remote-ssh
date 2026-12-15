# Remote Support SSH Hub (`support-hub` & `support-ctl`)

[![CI](https://github.com/safehome85/remote-ssh/actions/workflows/ci.yml/badge.svg)](https://github.com/safehome85/remote-ssh/actions/workflows/ci.yml)
![Go Version](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)
![Platforms](https://img.shields.io/badge/Platforms-Windows%20%7C%20Android%20%7C%20MikroTik%20%7C%20Linux%20%7C%20macOS-475569)
![License](https://img.shields.io/badge/License-MIT-green.svg)

A self-hosted, zero-port-forwarding Remote Monitoring & Management (RMM) platform for administering **Windows workstations**, **Android devices**, and **MikroTik routers** behind NAT/CGNAT and corporate firewalls. Combines reverse WebSocket/SSH tunneling, a single-binary Web Admin Dashboard, **noVNC**, **Web-SSH**, **SFTP**, **local account & Windows Hello PIN management**, **printer/driver automation**, and an **MCP Server** for AI-assisted operations.

---

## Architecture

```mermaid
flowchart LR
    subgraph Clients["Managed Fleet (Behind NAT / Firewall)"]
        W["Windows PCs\n(OpenSSH + Reverse Tunnel)"]
        A["Android Devices\n(Device Owner APK)"]
        M["MikroTik Routers\n(Provisioned SSH / VPN)"]
    end

    subgraph Server["Control Plane (Cloud / VPS)"]
        RP["Reverse Proxy\n(Caddy / Nginx TLS)"]
        HUB["support-hub\n(Go Binary + Web UI + API)"]
    end

    subgraph Operators["Operators & Automation"]
        WEB["Web Dashboard\n(/admin, noVNC, Web-SSH)"]
        CTL["support-ctl CLI\n(macOS / Windows / Linux)"]
        MCP["MCP Server\n(AI Agents via stdio JSON-RPC)"]
    end

    W -- "WSS / Reverse SSH (yamux)" --> RP
    A -- "WSS (/ws)" --> RP
    M -- "SSH / Tunnel" --> HUB
    RP --> HUB
    WEB -- "HTTPS / WSS" --> RP
    CTL -- "HTTPS / Bearer sct_..." --> RP
    MCP -- "HTTPS / Bearer sct_..." --> RP
```

---

## Key Features

### Core Tunneling & Fleet Registry
- **Zero-Port-Forwarding Connectivity:** Managed endpoints initiate outbound TLS/WebSocket (`wss://.../ws`) or reverse SSH connections to `support-hub`, traversing NAT, CGNAT, and restrictive firewalls.
- **Auto-Grouping & Telemetry:** Automatically groups devices by external IP / site, tracks online/offline state, CPU/RAM/disk metrics, and 24-hour history charts, with optional Telegram notifications.

### Windows Workstation Management
- **Browser Terminal & Remote Screen:** Built-in **Web-SSH** terminal (`xterm.js`) and **noVNC** remote desktop (with automated TightVNC setup).
- **SFTP File Manager:** Browse, upload, download, and delete files directly from the dashboard.
- **Local Accounts & Windows Hello PIN Reset:**
  - List local Windows accounts (status, lockout state, password last set, `Administrators` and `Remote Desktop Users` memberships via locale-independent SIDs `S-1-5-32-544` / `S-1-5-32-555`, compatible with Windows 7 through Windows 11).
  - Change, reset, or clear local account passwords (UTF-8 Base64-safe).
  - Reset **Windows Hello PIN** (clears the NGC container so Windows falls back to password sign-in).
  - Create/delete accounts, enable/disable/unlock accounts, and manage Admin/RDP group memberships—with backend safeguards preventing lockout of the active SSH account or the last active administrator.
- **Printer & Driver Automation:** Discover network printers (ports `631`/`9100`, SNMP, HTTP), connect shared UNC printers, upload `.zip`/`.inf` drivers over SFTP, and install via `pnputil`.
- **Services, Processes, Startup & Diagnostics:** 1-click system health diagnostics, service control, process termination, Windows Startup / Scheduled Tasks manager, Event Log viewer, LAN/DHCP scanner, and **LAN Pivot** HTTP proxy.
- **Bulk Operations & Snippets:** Execute PowerShell commands across multiple selected PCs simultaneously and save reusable command snippets.

### Android & MikroTik Support
- **Android Agent (`android-agent/`):** Device-Owner APK supporting remote screen/input, APK installation & bulk updates, package management, `logcat` viewer, and LAN scanning.
- **MikroTik Management:** Automated `.rsc` provisioning script generator, interface/Wi-Fi/firewall/client management, diagnostics, and backups.

### CLI (`support-ctl`) & AI Agent MCP Integration
- **Revocable Device Tokens (`sct_...`):** Issue, list, and revoke SHA-256 hashed Bearer tokens from the Web UI.
- **MCP Server:** Built-in `support-ctl mcp` (`stdio` JSON-RPC 2.0) and standalone `support_hub_mcp.py` exposing `list_computers`, `run_powershell`, `list_files`, `read_file`, `write_file`, and more for AI coding assistants.

---

## Repository Structure

```text
.
├── remote-ssh-client/
│   ├── cmd/
│   │   ├── hub/                  # support-hub server entrypoint
│   │   ├── support-ctl/          # Cross-platform CLI & stdio MCP server
│   │   └── agent/                # Legacy/alternative Go Windows agent
│   ├── internal/
│   │   ├── hub/                  # HTTP/WS server, registry, SSH/SFTP, noVNC, Windows tools, UI
│   │   ├── protocol/             # WebSocket-over-yamux connection framing
│   │   ├── sshd/                 # Embedded SSH server helpers
│   │   ├── telemetry/            # Host telemetry collectors
│   │   ├── updater/              # Self-update helpers
│   │   └── installer/            # Windows service installer helpers
│   ├── android-agent/            # Android Device-Owner agent (Gradle project)
│   ├── docs/                     # Design & implementation plans
│   ├── build.sh                  # Cross-compilation build script
│   ├── gen_installer.py          # Windows install.cmd generator
│   ├── spec.md                   # Technical architecture specification
│   └── .env.example              # Example server environment configuration
├── support_hub_mcp.py            # Standalone Python stdio MCP server
├── CONTRIBUTING.md
└── LICENSE
```

---

## Quick Start (Self-Hosting)

### Prerequisites
- **Go 1.27+** (to build `support-hub` and `support-ctl`)
- A Linux/macOS/Windows server behind a TLS reverse proxy (e.g., **Caddy** or **Nginx**)
- An Ed25519 SSH keypair on the hub server (`HUB_WEB_SSH_KEY`) for authenticating to enrolled Windows OpenSSH clients

### 1. Configure Environment

Copy `remote-ssh-client/.env.example` to `/etc/support-hub.env` (or `.env`) and customize all secrets:

| Variable | Required | Description |
| --- | --- | --- |
| `HUB_LISTEN_ADDR` | Yes | Bind address for HTTP/API/UI (e.g. `127.0.0.1:8098`) |
| `HUB_WS_ADDR` | No | Optional secondary bind address for WebSocket traffic |
| `HUB_ENROLL_TOKEN` | Yes | Shared secret token for agent enrollment (`openssl rand -hex 24`) |
| `HUB_ADMIN_USER` | Yes | Web dashboard admin username |
| `HUB_ADMIN_PASS` | Yes | Web dashboard admin password |
| `HUB_WEB_SSH_KEY` | Yes | Path to private SSH key used by hub to connect to Windows clients |
| `HUB_PUBLIC_HOST` | No | Public domain fallback for generated MikroTik scripts (defaults to request `Host`) |
| `HUB_STATE_PATH` | No | Path to persist client registry JSON |
| `HUB_SNIPPETS_PATH` | No | Path to persist PowerShell command snippets JSON |
| `HUB_AUTH_LOG` | No | Path to failed authentication log |
| `HUB_INSTALL_CMD` | No | Path to served Windows `install.cmd` |
| `HUB_AGENT_PATH` | No | Path to served `support-agent.apk` / binary |
| `TELEGRAM_BOT_TOKEN` | No | Optional Telegram bot token for online/offline alerts |
| `TELEGRAM_CHAT_ID` | No | Optional Telegram chat ID for alerts |

### 2. Build from Source

```bash
cd remote-ssh-client

# Run test suite
go test ./...

# Build support-hub (example: linux/amd64 or linux/arm64)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o dist/support-hub ./cmd/hub

# Build support-ctl CLI for operators
GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "-s -w" -o dist/cli-bin/support-ctl-darwin-arm64 ./cmd/support-ctl
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o dist/cli-bin/support-ctl-windows-amd64.exe ./cmd/support-ctl
```

### 3. Run Behind Caddy (TLS Reverse Proxy)

```caddyfile
support.example.com {
    reverse_proxy 127.0.0.1:8098
}
```

Start the hub:

```bash
set -a && source /etc/support-hub.env && set +a
./dist/support-hub serve
```

Access the dashboard at `https://support.example.com/admin`.

---

## CLI & MCP Usage

1. Log in to the web dashboard and open **CLI / SSH Access** to generate a revocable `sct_...` token.
2. Authenticate `support-ctl`:
   ```bash
   support-ctl login --url https://support.example.com --token sct_your_token_here
   support-ctl ls
   support-ctl exec <computer-name> "hostname"
   ```
3. Configure as an MCP server for AI assistants:
   ```bash
   support-ctl install-mcp
   ```

---

## Security Model

- **Authentication & Rate Limiting:** Admin UI uses HMAC-SHA256 signed `HttpOnly` cookies (`Secure` over HTTPS) or BasicAuth; CLI/MCP uses SHA-256 hashed `sct_...` Bearer tokens. Failed logins trigger automatic IP rate-limiting.
- **WebSocket Origin Enforcement:** `CheckOrigin` blocks cross-origin browser requests while permitting non-browser agent/CLI clients.
- **Least-Privilege Token Scope:** `Bearer` tokens (`sct_...`) are blocked from managing or minting other CLI tokens (`403 Forbidden`).
- **Audit Trail:** Administrative actions (file transfers, commands, account/password/PIN operations) are recorded in the in-memory audit log without logging plaintext passwords.

---

## Development & Testing

```bash
cd remote-ssh-client
go vet ./...
go test -v ./...
```

---

## License

Licensed under the [MIT License](LICENSE).
