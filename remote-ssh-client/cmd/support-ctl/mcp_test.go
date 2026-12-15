package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPInitializeAndToolsList(t *testing.T) {
	in := strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n",
	)
	var out bytes.Buffer
	if err := serveMCP(cliConfig{URL: "http://127.0.0.1:1", Token: "sct_test"}, in, &out); err != nil {
		t.Fatalf("serveMCP failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON-RPC responses, got %d: %s", len(lines), out.String())
	}
	var resp2 struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &resp2); err != nil {
		t.Fatalf("unmarshal tools/list: %v", err)
	}
	if len(resp2.Result.Tools) != 7 {
		t.Fatalf("expected 7 tools, got %d", len(resp2.Result.Tools))
	}
}

func TestMCPListComputersCall(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sct_abc" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`[{"id":"id1","name":"DESKTOP-4DOACTB","online":true,"group":"Office"}]`))
	}))
	defer ts.Close()

	in := strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_computers","arguments":{}}}` + "\n")
	var out bytes.Buffer
	if err := serveMCP(cliConfig{URL: ts.URL, Token: "sct_abc"}, in, &out); err != nil {
		t.Fatalf("serveMCP failed: %v", err)
	}
	if !strings.Contains(out.String(), "DESKTOP-4DOACTB") {
		t.Fatalf("expected DESKTOP-4DOACTB in output, got: %s", out.String())
	}
}

func TestUpsertMCPJSONPreservesExistingKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mcp_config.json")
	if err := os.WriteFile(p, []byte(`{"otherKey":123,"mcpServers":{"existing":{"command":"echo"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := upsertMCPJSON(p, "mcpServers", map[string]any{
		"command": "/usr/local/bin/support-ctl",
		"args":    []string{"mcp"},
	}); err != nil {
		t.Fatalf("upsertMCPJSON failed: %v", err)
	}
	raw, _ := os.ReadFile(p)
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["otherKey"] != float64(123) {
		t.Fatalf("otherKey lost: %v", parsed)
	}
	servers := parsed["mcpServers"].(map[string]any)
	if servers["existing"] == nil || servers["support-hub"] == nil {
		t.Fatalf("expected both existing and support-hub in mcpServers: %v", servers)
	}
}
