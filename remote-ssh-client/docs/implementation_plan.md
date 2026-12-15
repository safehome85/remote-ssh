# Implementation Plan: TCP/IP Printer Auto-Detection & Driver Upload

## Overview
Enhance "2. Подключить сетевой принтер по IP (TCP/IP)" in `support-hub` so that when an admin connects a network printer by IP:
1. The target Windows PC automatically probes the printer IP (TCP 631 IPP, TCP 9100 RAW, HTTP/SNMP model detection) and searches for a matching driver among already-installed `Get-PrinterDriver` entries or built-in IPP (`Microsoft IPP Class Driver`).
2. If no suitable driver is found automatically, the UI prompts the admin to upload a `.zip` or `.inf` driver package (streamed directly to a temporary folder on the target Windows PC via SFTP without storing on the Hub) or manually select from installed drivers.
3. On the target PC, `.zip` is extracted, `.inf` files are added to Windows DriverStore via `pnputil /add-driver ... /install`, and all printer driver model names are parsed from the `.inf` files. If multiple models exist, the UI displays them (auto-selecting the closest match to the probed printer model) for confirmation before calling `Add-PrinterDriver` + `Add-PrinterPort` + `Add-Printer`.

## Waves & Tasks

### Wave 1: Tests & Backend Helpers (`internal/hub/printers.go`, `internal/hub/printers_test.go`, `internal/hub/server.go`)
- **Task 1.1:** Write unit tests in `internal/hub/printers_test.go` for:
  - `matchPrinterDriver(model string, drivers []string)` fuzzy matching (brand/model tokens, case-insensitive, fallback to `Microsoft IPP Class Driver` when `ippOpen` is true).
  - `parseINFDrivers(infContent string)` extracting driver display names from `[Manufacturer]` / model sections (handling quoted names, `%StringKey%` substitution from `[Strings]`, multiple models, comments).
- **Task 1.2:** Add `POST /admin/api/printers/probe` (`handleAPIPrinterProbe`):
  - Runs PowerShell on target PC to check TCP 631 (IPP), TCP 9100, and query SNMP `hrDeviceDescr` / `sysDescr` (UDP 161) or HTTP title/IPP attributes to get printer `model`.
  - Fetches installed `Get-PrinterDriver` list and runs `matchPrinterDriver`.
  - Returns `{ model, ipp_open, raw_open, matched_driver, drivers }`.
- **Task 1.3:** Add `POST /admin/api/printers/driver-upload` (`handleAPIPrinterDriverUpload`):
  - Accepts multipart form (`id`, `file` `.zip` or `.inf`, optional `model`).
  - Streams file directly via `s.dialSFTP(id)` into `/C:/Windows/Temp/prndrv-<ts>/` (never stored on Hub).
  - Runs PowerShell to extract `.zip` (if zip), run `pnputil.exe /add-driver <inf> /install` on `.inf` files, parse driver names from `.inf` (or return parsed list via PowerShell / Go), and return `{ temp_dir, driver_names, recommended_driver, pnputil_output }`.
- **Task 1.4:** Update `handleAPIPrinterConnect` (`mode == "tcpip"`):
  - Support optional `ipp_mode` (when using `Microsoft IPP Class Driver` and IPP port `http://<ip>:631/ipp/print` or standard `IP_<ip>`).
  - Support `temp_dir` + `inf_install`: ensure `Add-PrinterDriver -Name '<driver>'` is called if not yet registered in spooler, then `Add-PrinterPort` + `Add-Printer`, and clean up `temp_dir` in `finally`.
- **Definition of Done:** `go test -v ./internal/hub/...` passes.

### Wave 2: Frontend UI (`internal/hub/ui.go`)
- **Task 2.1:** Update section `2. Подключить сетевой принтер по IP (TCP/IP)` in `loadPrinters()`:
  - Make driver selection optional on initial click: **"Установить по IP"** first calls `/admin/api/printers/probe` (unless the user already picked a specific driver manually or uploaded one).
  - If `matched_driver` is found (installed match or `Microsoft IPP Class Driver` when IPP is open), proceed with installation (auto-filling printer name from detected model if blank).
  - If no driver is found, reveal an inline upload & manual selection panel right inside card #2: file input for `.zip` / `.inf`, status/progress, and after upload: if 1 driver is found in `.inf`, auto-install; if multiple drivers are found, show a `<select>` of extracted driver names (pre-selecting `recommended_driver`) with a **"Подтвердить и установить"** button.
- **Definition of Done:** UI compiles into `support-hub`, all Go tests pass, `support-hub` cross-compiled for `linux/arm64` and deployed cleanly to Oracle (`active`).

---

# Implementation Plan: Cross-Platform CLI & SSH Access (`support-ctl`)

## Overview
Enable macOS and Windows workstations (including Google Antigravity 2 CLI) to connect via SSH, execute commands, list PCs, and transfer files to any PC in the dashboard over HTTPS/WebSocket (`https://support.example.com`) using revocable per-device API tokens.

## Waves & Tasks
- **Wave 1 (`internal/hub/tokens.go`, `tokens_test.go`, `server.go`):**
  - Token store (`cli_tokens.json` alongside `StatePath`) storing SHA-256 hashes, IDs, names, created/last-used timestamps.
  - `requireAdmin` accepts `Authorization: Bearer <token>` (using `cliTokens.Verify`).
  - `/admin/api/cli-tokens` (`GET` list, `POST` create returning raw token once, `DELETE` revoke by `?id=`).
  - `/admin/api/cli-download?target=darwin-arm64|darwin-amd64|windows-amd64` serving prebuilt `support-ctl` binaries from `CLIBinDir`.
- **Wave 2 (`cmd/support-ctl/main.go`):**
  - Subcommands: `login`, `ls`, `exec`, `ssh`, `upload`, `download`.
  - Uses `~/.support-ctl.json` (`0600`).
- **Wave 3 (`internal/hub/ui.go`):**
  - Add **"🔑 CLI / SSH-доступ"** button and modal in admin header to create/revoke tokens and copy 1-line macOS / Windows install commands.

---

# Implementation Plan: Native MCP Server (`support-ctl mcp`) & Agent Auto-Config

## Overview
Add a built-in stdio MCP (JSON-RPC 2.0) server to `support-ctl` (`support-ctl mcp`) and an auto-configuration command (`support-ctl install-mcp`) for Antigravity, Claude Code, OpenCode, and Hermes.

## Tasks
- **Task 1:** Write unit tests in `cmd/support-ctl/mcp_test.go` for MCP `initialize`, `tools/list`, `tools/call` (`list_computers`), and JSON config merging (`upsertMCPJSON`).
- **Task 2:** Implement `cmd/support-ctl/mcp.go`:
  - `runMCPServer(cfg)`: stdio JSON-RPC 2.0 loop (`initialize`, `notifications/initialized`, `tools/list`, `tools/call` for `list_computers`, `run_powershell`, `list_files`, `read_file`, `write_file`).
  - `cmdInstallMCP()`: resolves `support-ctl` executable path and updates `~/.gemini/antigravity/mcp_config.json`, `~/.claude.json`, `~/.config/opencode/opencode.json`, and `~/.hermes/config.yaml` (if present) without clobbering existing settings.
- **Task 3:** Update `internal/hub/ui.go`:
  - Append `&& support-ctl install-mcp` to macOS and Windows install commands in `createCLIToken()`.
  - Update `#help-modal` with clear instructions for native MCP usage in Antigravity, Claude Code, OpenCode, and Hermes.
- **Task 4:** Run `go test -v ./...`, cross-compile `support-hub` + `support-ctl` (`darwin/arm64`, `darwin/amd64`, `windows/amd64`), and deploy to Oracle.

---

# Implementation Plan: Autonomous Android Device Support (`support-agent.apk`)

## Overview
Add first-class support for unattended Android devices (TV boxes, kiosks, handhelds/TSD) configured once via ADB, with live screen streaming & remote touch/D-Pad input, `/sdcard` file manager, shell commands, package list, and remote APK installation.

## Waves & Tasks
- **Wave 1 (Build Environment):**
  - Install `gradle` and `android-commandlinetools` (`platforms;android-34`, `build-tools;34.0.0`) on macOS.
- **Wave 2 (Hub Backend — `internal/hub/android.go`, `android_test.go`, `registry.go`, `server.go`):**
  - Add `Platform` field to `ClientInfo` (`"android"`).
  - `/ws-android`: authenticated WebSocket bridge for Android agents (telemetry, JSON RPC, binary screen frames).
  - `/admin/ws-android-screen`: browser WebSocket for live JPEG frames + touch/swipe/key/text input.
  - `/admin/api/android/packages`, `/admin/api/android/install-apk`, and `/download/support-agent.apk`, `/download/setup-android.sh`, `/download/setup-android.cmd`.
  - Reuse `/admin/api/files/*` and `/admin/api/bulk` (or `exec`) seamlessly for `platform == "android"`.
- **Wave 3 (Android Agent — `android-agent/`):**
  - `SupportService` (ForegroundService + `BOOT_COMPLETED` receiver + OkHttp WebSocket client with auto-reconnect).
  - `ScreenStreamer` (`MediaProjection` + `ImageReader` → JPEG frames over WebSocket).
  - `RemoteAccessibilityService` (tap, swipe, Back/Home/Recents/D-Pad, text input).
  - File manager (`/sdcard`), shell exec, package listing, APK installer.
  - `setup-android.sh` & `setup-android.cmd` for 1-step ADB provisioning (`PROJECT_MEDIA`, `AccessibilityService`, `MANAGE_EXTERNAL_STORAGE`, battery whitelist).
- **Wave 4 (Dashboard UI — `internal/hub/ui.go`):**
  - `📱 Android` badge in client table, Android Screen modal (click/swipe + Back/Home/Recents/D-Pad/Text), Android Panel (info, packages, APK upload/install, shell).
- **Wave 5 (Verify & Deploy):**
  - `go test -v ./...`, build `support-agent.apk` + `support-hub`, deploy to Oracle (`active`).

---

# Implementation Plan: Extended Android Management & Setup UI

## Tasks
- **Task 1 (`internal/hub/android_test.go`):** Add unit tests for `/admin/api/android/app-action`, `/admin/api/android/device-action`, `/admin/api/android/logcat`, and `/admin/api/android/bulk-apk`.
- **Task 2 (`internal/hub/android.go`, `server.go`):** Implement `app-action` (`launch`, `stop`, `uninstall`), `device-action` (`vol_up`, `vol_down`, `mute`, `lock`, `reboot`, `wakelock_on`, `wakelock_off`), `logcat`, and `bulk-apk`, plus forwarding `screen_config` in `/admin/ws-android-screen`.
- **Task 3 (`android-agent/`):**
  - `MainActivity.java`: Show clean config/status/permissions UI when opened manually without ADB extras; remain headless when launched via `setup-android.sh` (`--es url` / `--es token`).
  - `RemoteAccessibilityService.java`: Add `GLOBAL_ACTION_LOCK_SCREEN` (API 28+) and `GLOBAL_ACTION_POWER_DIALOG`.
  - `SupportService.java`: Add `app_action`, `device_action`, `logcat`, `screen_config` (dynamic FPS, JPEG quality, rotation), `AudioManager` volume control, `PowerManager.WakeLock`, and `isConnected()` status helper.
- **Task 4 (`internal/hub/ui.go`):**
  - Android Screen modal: quality/FPS preset selector, rotation button, Volume +/–/Mute, Lock Screen, Keep Awake toggle.
  - Android Panel modal: quick device action buttons, `logcat` viewer, and Launch / Stop / Uninstall buttons per app.
  - Bulk modal / toolbar: "📱 Массово установить APK" when Android devices are selected.
- **Task 5:** Run `go test -v ./...`, build `support-agent.apk` + `support-hub`, deploy to Oracle (`active`).

---

# Implementation Plan: Android Auto-Install, Network/TV Telemetry, and MCP Tools

## Tasks
- **Task 1 (Tests):** Update `internal/hub/android_test.go` (screenshot, input, telemetry) and `cmd/support-ctl/mcp_test.go` (7 tools including `android_control` and `android_install_apk`).
- **Task 2 (Hub Backend):** Add `WifiSSID`, `WifiRSSI`, `MacAddr`, `ForegroundApp` to `Telemetry`; add `/admin/api/android/screenshot` and `/admin/api/android/input`.
- **Task 3 (Android Agent):** Add `MY_PACKAGE_REPLACED` to `BootReceiver`, auto-confirm package installer in `RemoteAccessibilityService`, `screenshot` + `clear_cache` + Wi-Fi/foreground app telemetry in `SupportService`.
- **Task 4 (MCP):** Add `android_control` and `android_install_apk` in `cmd/support-ctl/mcp.go`.
- **Task 5 (UI):** Display Wi-Fi/foreground app in client list and add `🧹 Кэш` button in Android Panel.
- **Task 6 (Verify & Deploy):** `go test -v ./...`, build APK + hub + `support-ctl`, deploy to Oracle and update local Mac `support-ctl`.
