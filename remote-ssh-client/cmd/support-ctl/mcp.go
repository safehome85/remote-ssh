package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

func mcpToolsSpec() []map[string]any {
	return []map[string]any{
		{
			"name":        "list_computers",
			"description": "Список всех компьютеров в дашборде (имя, группа, статус онлайн/офлайн, IP, пользователь, заметка).",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "run_powershell",
			"description": "Выполнить PowerShell-команду на выбранном онлайн-компьютере Windows по его имени (например DESKTOP-4DOACTB) или ID.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target":  map[string]any{"type": "string", "description": "Имя ПК или его ID из list_computers"},
					"command": map[string]any{"type": "string", "description": "PowerShell команда или скрипт"},
				},
				"required": []string{"target", "command"},
			},
		},
		{
			"name":        "list_files",
			"description": "Показать список файлов и папок на удалённом компьютере.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target": map[string]any{"type": "string", "description": "Имя ПК или ID"},
					"path":   map[string]any{"type": "string", "description": "Путь на ПК, например C:/ или C:/Users"},
				},
				"required": []string{"target"},
			},
		},
		{
			"name":        "read_file",
			"description": "Прочитать содержимое текстового файла с удалённого компьютера.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target": map[string]any{"type": "string", "description": "Имя ПК или ID"},
					"path":   map[string]any{"type": "string", "description": "Полный путь к файлу, например C:/Temp/log.txt"},
				},
				"required": []string{"target", "path"},
			},
		},
		{
			"name":        "write_file",
			"description": "Записать или создать текстовый файл на удалённом компьютере.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target":  map[string]any{"type": "string", "description": "Имя ПК или ID"},
					"path":    map[string]any{"type": "string", "description": "Полный путь к файлу, например C:/Temp/script.ps1"},
					"content": map[string]any{"type": "string", "description": "Содержимое файла (UTF-8)"},
				},
				"required": []string{"target", "path", "content"},
			},
		},
		{
			"name":        "android_control",
			"description": "Управление Android-устройством: получить скриншот (screenshot), нажать (tap x,y 0..1), свайп (swipe), кнопка (key: back/home/recents/dpad_up/dpad_down/dpad_left/dpad_right/dpad_center), текст (text), или действие (vol_up/vol_down/mute/lock/reboot).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target": map[string]any{"type": "string", "description": "Имя Android-устройства или ID"},
					"action": map[string]any{"type": "string", "description": "screenshot | tap | swipe | key | text | vol_up | vol_down | mute | lock | reboot"},
					"x":      map[string]any{"type": "number", "description": "Нормализованная координата X (0..1) для tap/swipe"},
					"y":      map[string]any{"type": "number", "description": "Нормализованная координата Y (0..1) для tap/swipe"},
					"x2":     map[string]any{"type": "number", "description": "Конечная X (0..1) для swipe"},
					"y2":     map[string]any{"type": "number", "description": "Конечная Y (0..1) для swipe"},
					"key":    map[string]any{"type": "string", "description": "Имя кнопки для action=key"},
					"text":   map[string]any{"type": "string", "description": "Текст для action=text"},
				},
				"required": []string{"target", "action"},
			},
		},
		{
			"name":        "android_install_apk",
			"description": "Установить APK на Android-устройство (с локального ПК по apk_path, либо обновить агент файлом с сервера при from_server=true).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target":      map[string]any{"type": "string", "description": "Имя Android-устройства или ID"},
					"apk_path":    map[string]any{"type": "string", "description": "Путь к локальному .apk файлу (если from_server=false)"},
					"from_server": map[string]any{"type": "boolean", "description": "Обновить агент актуальным support-agent.apk с сервера"},
				},
				"required": []string{"target"},
			},
		},
	}
}

func callMCPTool(cfg cliConfig, name string, args map[string]any) (string, bool) {
	str := func(k string) string {
		if v, ok := args[k].(string); ok {
			return v
		}
		return ""
	}

	switch name {
	case "list_computers":
		resp, err := doReq(cfg, http.MethodGet, "/admin/api/clients", nil, "")
		if err != nil {
			return err.Error(), true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode != http.StatusOK {
			return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b)), true
		}
		return string(b), false

	case "run_powershell":
		target, cmd := str("target"), str("command")
		if target == "" || cmd == "" {
			return "target and command are required", true
		}
		payload, _ := json.Marshal(map[string]any{"ids": []string{target}, "command": cmd})
		resp, err := doReq(cfg, http.MethodPost, "/admin/api/bulk", bytes.NewReader(payload), "application/json")
		if err != nil {
			return err.Error(), true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if resp.StatusCode != http.StatusOK {
			return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b)), true
		}
		var res []struct {
			Output string `json:"output"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal(b, &res); err == nil && len(res) > 0 {
			if res[0].Error != "" && res[0].Output == "" {
				return res[0].Error, true
			}
			if res[0].Error != "" {
				return res[0].Output + "\n[error]: " + res[0].Error, true
			}
			return res[0].Output, false
		}
		return string(b), false

	case "list_files":
		target := str("target")
		p := str("path")
		if p == "" {
			p = "C:/"
		}
		q := "/admin/api/files/list?id=" + url.QueryEscape(target) + "&path=" + url.QueryEscape(p)
		resp, err := doReq(cfg, http.MethodGet, q, nil, "")
		if err != nil {
			return err.Error(), true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode != http.StatusOK {
			return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b)), true
		}
		return string(b), false

	case "read_file":
		target, p := str("target"), str("path")
		if target == "" || p == "" {
			return "target and path are required", true
		}
		q := "/admin/api/files/download?id=" + url.QueryEscape(target) + "&path=" + url.QueryEscape(p)
		resp, err := doReq(cfg, http.MethodGet, q, nil, "")
		if err != nil {
			return err.Error(), true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
		if resp.StatusCode != http.StatusOK {
			return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b)), true
		}
		return string(b), false

	case "write_file":
		target, p, content := str("target"), str("path"), str("content")
		if target == "" || p == "" {
			return "target and path are required", true
		}
		slashPath := strings.ReplaceAll(p, `\`, "/")
		dir := path.Dir(slashPath)
		base := path.Base(slashPath)
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("id", target)
		_ = mw.WriteField("path", dir)
		part, err := mw.CreateFormFile("file", base)
		if err != nil {
			return err.Error(), true
		}
		_, _ = io.WriteString(part, content)
		_ = mw.Close()
		resp, err := doReq(cfg, http.MethodPost, "/admin/api/files/upload", &body, mw.FormDataContentType())
		if err != nil {
			return err.Error(), true
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			b, _ := io.ReadAll(resp.Body)
			return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b)), true
		}
		return "Записано: " + slashPath, false

	case "android_install_apk":
		target := str("target")
		fromSrv, _ := args["from_server"].(bool)
		apkPath := str("apk_path")
		if target == "" {
			return "target is required", true
		}
		if fromSrv || apkPath == "" {
			payload, _ := json.Marshal(map[string]any{"ids": []string{target}})
			resp, err := doReq(cfg, http.MethodPost, "/admin/api/android/update-agent", bytes.NewReader(payload), "application/json")
			if err != nil {
				return err.Error(), true
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b)), true
			}
			return string(b), false
		}
		f, err := os.Open(apkPath)
		if err != nil {
			return err.Error(), true
		}
		defer f.Close()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("id", target)
		part, err := mw.CreateFormFile("file", filepath.Base(apkPath))
		if err != nil {
			return err.Error(), true
		}
		if _, err := io.Copy(part, f); err != nil {
			return err.Error(), true
		}
		_ = mw.Close()
		resp, err := doReq(cfg, http.MethodPost, "/admin/api/android/install-apk", &body, mw.FormDataContentType())
		if err != nil {
			return err.Error(), true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			return fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b)), true
		}
		return string(b), false

	default:
		return "unknown tool: " + name, true
	}
}

func callAndroidControlMCP(cfg cliConfig, args map[string]any) ([]map[string]any, bool) {
	target, _ := args["target"].(string)
	action, _ := args["action"].(string)
	if target == "" || action == "" {
		return []map[string]any{{"type": "text", "text": "target and action are required"}}, true
	}
	if action == "screenshot" {
		resp, err := doReq(cfg, http.MethodGet, "/admin/api/android/screenshot?id="+url.QueryEscape(target), nil, "")
		if err != nil {
			return []map[string]any{{"type": "text", "text": err.Error()}}, true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if resp.StatusCode != http.StatusOK {
			return []map[string]any{{"type": "text", "text": fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(b))}}, true
		}
		var out struct {
			ImageB64 string `json:"image_b64"`
		}
		if err := json.Unmarshal(b, &out); err != nil || out.ImageB64 == "" {
			return []map[string]any{{"type": "text", "text": "invalid screenshot response"}}, true
		}
		return []map[string]any{{"type": "image", "data": out.ImageB64, "mimeType": "image/jpeg"}}, false
	}
	switch action {
	case "vol_up", "vol_down", "mute", "lock", "reboot":
		payload, _ := json.Marshal(map[string]any{"id": target, "action": action})
		resp, err := doReq(cfg, http.MethodPost, "/admin/api/android/device-action", bytes.NewReader(payload), "application/json")
		if err != nil {
			return []map[string]any{{"type": "text", "text": err.Error()}}, true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return []map[string]any{{"type": "text", "text": string(b)}}, resp.StatusCode != http.StatusOK
	default:
		body := map[string]any{"id": target, "type": action}
		for _, k := range []string{"x", "y", "x2", "y2", "key", "text"} {
			if v, ok := args[k]; ok {
				body[k] = v
			}
		}
		if action == "swipe" {
			body["x1"] = args["x"]
			body["y1"] = args["y"]
		}
		payload, _ := json.Marshal(body)
		resp, err := doReq(cfg, http.MethodPost, "/admin/api/android/input", bytes.NewReader(payload), "application/json")
		if err != nil {
			return []map[string]any{{"type": "text", "text": err.Error()}}, true
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return []map[string]any{{"type": "text", "text": string(b)}}, resp.StatusCode != http.StatusOK
	}
}

func serveMCP(cfg cliConfig, r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(w)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req mcpRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		if req.ID == nil {
			continue
		}
		switch req.Method {
		case "initialize":
			_ = enc.Encode(mcpResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"protocolVersion": "2024-11-05",
					"capabilities":    map[string]any{"tools": map[string]any{}},
					"serverInfo":      map[string]any{"name": "support-hub", "version": "1.0.0"},
				},
			})
		case "ping":
			_ = enc.Encode(mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
		case "tools/list":
			_ = enc.Encode(mcpResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result:  map[string]any{"tools": mcpToolsSpec()},
			})
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			if p.Name == "android_control" {
				content, isErr := callAndroidControlMCP(cfg, p.Arguments)
				_ = enc.Encode(mcpResponse{
					JSONRPC: "2.0",
					ID:      req.ID,
					Result:  map[string]any{"content": content, "isError": isErr},
				})
				continue
			}
			text, isErr := callMCPTool(cfg, p.Name, p.Arguments)
			_ = enc.Encode(mcpResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"content": []map[string]any{{"type": "text", "text": text}},
					"isError": isErr,
				},
			})
		default:
			_ = enc.Encode(mcpResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   map[string]any{"code": -32601, "message": "method not found"},
			})
		}
	}
	return sc.Err()
}

func upsertMCPJSON(filePath, sectionKey string, entry map[string]any) error {
	root := map[string]any{}
	if raw, err := os.ReadFile(filePath); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &root); err != nil {
			return fmt.Errorf("%s: %w", filePath, err)
		}
	}
	servers, ok := root[sectionKey].(map[string]any)
	if !ok || servers == nil {
		servers = map[string]any{}
	}
	servers["support-hub"] = entry
	root[sectionKey] = servers

	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, append(b, '\n'), 0600)
}

func upsertHermesYAML(filePath, exePath string) error {
	rawBytes, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	raw := string(rawBytes)
	if strings.Contains(raw, "support-hub:") {
		return nil
	}
	entry := fmt.Sprintf("  support-hub:\n    command: %q\n    args: [\"mcp\"]\n", exePath)
	if strings.Contains(raw, "mcp_servers:") {
		raw = strings.Replace(raw, "mcp_servers:\n", "mcp_servers:\n"+entry, 1)
	} else {
		if !strings.HasSuffix(raw, "\n") {
			raw += "\n"
		}
		raw += "mcp_servers:\n" + entry
	}
	return os.WriteFile(filePath, []byte(raw), 0600)
}

func cmdInstallMCP() error {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = "support-ctl"
	}
	home, _ := os.UserHomeDir()
	stdEntry := map[string]any{
		"command": exe,
		"args":    []string{"mcp"},
	}

	var configured []string

	// 1. Antigravity
	agDir := filepath.Join(home, ".gemini", "antigravity")
	if _, err := os.Stat(agDir); err == nil {
		p := filepath.Join(agDir, "mcp_config.json")
		if err := upsertMCPJSON(p, "mcpServers", stdEntry); err == nil {
			configured = append(configured, "Antigravity ("+p+")")
		}
	}

	// 2. Claude Code
	claudeCfg := filepath.Join(home, ".claude.json")
	if _, err := os.Stat(claudeCfg); err == nil {
		if err := upsertMCPJSON(claudeCfg, "mcpServers", stdEntry); err == nil {
			configured = append(configured, "Claude Code ("+claudeCfg+")")
		}
	} else if _, err := os.Stat(filepath.Join(home, ".claude")); err == nil {
		if err := upsertMCPJSON(claudeCfg, "mcpServers", stdEntry); err == nil {
			configured = append(configured, "Claude Code ("+claudeCfg+")")
		}
	}

	// 3. OpenCode
	ocDir := filepath.Join(home, ".config", "opencode")
	if _, err := os.Stat(ocDir); err == nil {
		p := filepath.Join(ocDir, "opencode.json")
		ocEntry := map[string]any{
			"type":    "local",
			"command": []string{exe, "mcp"},
			"enabled": true,
		}
		if err := upsertMCPJSON(p, "mcp", ocEntry); err == nil {
			configured = append(configured, "OpenCode ("+p+")")
		}
	}

	// 4. Hermes
	hermesCfg := filepath.Join(home, ".hermes", "config.yaml")
	if _, err := os.Stat(hermesCfg); err == nil {
		if err := upsertHermesYAML(hermesCfg, exe); err == nil {
			configured = append(configured, "Hermes ("+hermesCfg+")")
		}
	}

	if len(configured) == 0 {
		fmt.Println("Установленные конфиги Antigravity/Claude Code/OpenCode/Hermes не найдены автоматически.")
		fmt.Printf("Добавьте в MCP-конфиг вашего агента:\n  {\"mcpServers\":{\"support-hub\":{\"command\":%q,\"args\":[\"mcp\"]}}}\n", exe)
		return nil
	}
	fmt.Println("MCP-сервер support-hub подключён для:")
	for _, c := range configured {
		fmt.Println("  ✓", c)
	}
	return nil
}
