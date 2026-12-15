package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/term"
)

type cliConfig struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".support-ctl.json")
}

func loadConfig() (cliConfig, error) {
	var cfg cliConfig
	raw, err := os.ReadFile(configPath())
	if err != nil {
		return cfg, fmt.Errorf("не найден конфиг %s. Выполните: support-ctl login --url https://support.example.com --token <ТОКЕН>", configPath())
	}
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg.URL == "" || cfg.Token == "" {
		return cfg, fmt.Errorf("некорректный конфиг %s", configPath())
	}
	cfg.URL = strings.TrimRight(cfg.URL, "/")
	return cfg, nil
}

func saveConfig(cfg cliConfig) error {
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	cfg.Token = strings.TrimSpace(cfg.Token)
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), b, 0600)
}

func doReq(cfg cliConfig, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequest(method, cfg.URL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := &http.Client{Timeout: 120 * time.Second}
	return client.Do(req)
}

func cmdLogin(args []string) error {
	var u, tok string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--url":
			if i+1 < len(args) {
				u = args[i+1]
				i++
			}
		case "--token":
			if i+1 < len(args) {
				tok = args[i+1]
				i++
			}
		}
	}
	if u == "" || tok == "" {
		return fmt.Errorf("использование: support-ctl login --url https://support.example.com --token sct_...")
	}
	cfg := cliConfig{URL: u, Token: tok}
	resp, err := doReq(cfg, http.MethodGet, "/admin/api/clients", nil, "")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ошибка авторизации: HTTP %d", resp.StatusCode)
	}
	if err := saveConfig(cfg); err != nil {
		return err
	}
	fmt.Printf("Успешно! Конфиг сохранён в %s\n", configPath())
	return nil
}

func cmdList(cfg cliConfig) error {
	resp, err := doReq(cfg, http.MethodGet, "/admin/api/clients", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	var clients []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Group    string `json:"group"`
		Online   bool   `json:"online"`
		RemoteIP string `json:"remote_ip"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&clients); err != nil {
		return err
	}
	fmt.Printf("%-20s %-8s %-18s %-16s %s\n", "NAME", "STATUS", "GROUP", "IP", "ID")
	for _, c := range clients {
		st := "offline"
		if c.Online {
			st = "ONLINE"
		}
		grp := c.Group
		if grp == "" {
			grp = "-"
		}
		fmt.Printf("%-20s %-8s %-18s %-16s %s\n", c.Name, st, grp, c.RemoteIP, c.ID)
	}
	return nil
}

func cmdExec(cfg cliConfig, target, command string) error {
	payload, _ := json.Marshal(map[string]any{
		"ids":     []string{target},
		"command": command,
	})
	resp, err := doReq(cfg, http.MethodPost, "/admin/api/bulk", bytes.NewReader(payload), "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	var res []struct {
		Output string `json:"output"`
		Error  string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return err
	}
	if len(res) == 0 {
		return nil
	}
	if res[0].Output != "" {
		fmt.Println(res[0].Output)
	}
	if res[0].Error != "" {
		return fmt.Errorf("%s", res[0].Error)
	}
	return nil
}

func cmdSSH(cfg cliConfig, target string) error {
	u, err := url.Parse(cfg.URL)
	if err != nil {
		return err
	}
	wsScheme := "ws"
	if u.Scheme == "https" {
		wsScheme = "wss"
	}
	wsURL := wsScheme + "://" + u.Host + "/admin/ws-ssh"
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+cfg.Token)

	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		if resp != nil {
			return fmt.Errorf("ws dial HTTP %d: %w", resp.StatusCode, err)
		}
		return err
	}
	defer conn.Close()

	fd := int(os.Stdin.Fd())
	cols, rows := 120, 30
	if term.IsTerminal(fd) {
		if c, r, err := term.GetSize(fd); err == nil && c > 0 && r > 0 {
			cols, rows = c, r
		}
		oldState, err := term.MakeRaw(fd)
		if err == nil {
			defer func() { _ = term.Restore(fd, oldState) }()
		}
	}

	initMsg, _ := json.Marshal(map[string]any{
		"target": target,
		"cols":   cols,
		"rows":   rows,
	})
	if err := conn.WriteMessage(websocket.TextMessage, initMsg); err != nil {
		return err
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			_, _ = os.Stdout.Write(data)
		}
	}()

	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				msg, _ := json.Marshal(map[string]any{
					"type": "input",
					"data": string(buf[:n]),
				})
				if werr := conn.WriteMessage(websocket.TextMessage, msg); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	<-done
	return nil
}

func cmdUpload(cfg cliConfig, localPath, remoteSpec string) error {
	parts := strings.SplitN(remoteSpec, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("использование: support-ctl upload <локальный_файл> <ПК>:<папка_на_ПК>")
	}
	target, remoteDir := parts[0], parts[1]
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("id", target)
	_ = mw.WriteField("path", remoteDir)
	part, err := mw.CreateFormFile("file", filepath.Base(localPath))
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, f); err != nil {
		return err
	}
	_ = mw.Close()

	resp, err := doReq(cfg, http.MethodPost, "/admin/api/files/upload", &body, mw.FormDataContentType())
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	fmt.Printf("Загружено: %s -> %s:%s\n", localPath, target, remoteDir)
	return nil
}

func cmdDownload(cfg cliConfig, remoteSpec, localPath string) error {
	parts := strings.SplitN(remoteSpec, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("использование: support-ctl download <ПК>:<путь_на_ПК> <локальный_файл>")
	}
	target, remoteFile := parts[0], parts[1]
	q := "/admin/api/files/download?id=" + url.QueryEscape(target) + "&path=" + url.QueryEscape(remoteFile)
	resp, err := doReq(cfg, http.MethodGet, q, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	out, err := os.Create(localPath)
	if err != nil {
		return err
	}
	defer out.Close()
	n, err := io.Copy(out, resp.Body)
	if err != nil {
		return err
	}
	fmt.Printf("Скачано %d байт -> %s\n", n, localPath)
	return nil
}

func printUsage() {
	fmt.Print(`support-ctl — CLI для удалённого доступа к ПК из дашборда

Команды:
  support-ctl login --url <URL> --token <TOKEN>        Сохранить доступ
  support-ctl install-mcp                              Подключить MCP для Antigravity/Claude/OpenCode/Hermes
  support-ctl mcp                                      Запустить MCP-сервер (stdio)
  support-ctl ls                                       Список ПК в дашборде
  support-ctl ssh <ИМЯ_ПК>                            Интерактивный SSH-терминал
  support-ctl exec <ИМЯ_ПК> "<КОМАНДА>"               Выполнить PowerShell-команду
  support-ctl upload <ФАЙЛ> <ИМЯ_ПК>:<ПАПКА>          Загрузить файл на ПК
  support-ctl download <ИМЯ_ПК>:<ФАЙЛ> <ЛОК_ФАЙЛ>     Скачать файл с ПК
`)
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	if cmd == "login" {
		if err := cmdLogin(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "Ошибка:", err)
			os.Exit(1)
		}
		return
	}
	if cmd == "install-mcp" {
		if err := cmdInstallMCP(); err != nil {
			fmt.Fprintln(os.Stderr, "Ошибка:", err)
			os.Exit(1)
		}
		return
	}
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
	switch cmd {
	case "mcp":
		err = serveMCP(cfg, os.Stdin, os.Stdout)
	case "ls", "list":
		err = cmdList(cfg)
	case "exec":
		if len(os.Args) < 4 {
			err = fmt.Errorf("использование: support-ctl exec <ИМЯ_ПК> \"<команда>\"")
		} else {
			err = cmdExec(cfg, os.Args[2], strings.Join(os.Args[3:], " "))
		}
	case "ssh":
		if len(os.Args) < 3 {
			err = fmt.Errorf("использование: support-ctl ssh <ИМЯ_ПК>")
		} else {
			err = cmdSSH(cfg, os.Args[2])
		}
	case "upload":
		if len(os.Args) < 4 {
			err = fmt.Errorf("использование: support-ctl upload <локальный_файл> <ПК>:<папка>")
		} else {
			err = cmdUpload(cfg, os.Args[2], os.Args[3])
		}
	case "download":
		if len(os.Args) < 4 {
			err = fmt.Errorf("использование: support-ctl download <ПК>:<путь> <локальный_файл>")
		} else {
			err = cmdDownload(cfg, os.Args[2], os.Args[3])
		}
	default:
		printUsage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}
