package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

func (s *Server) handleWebVNC(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	port := r.URL.Query().Get("port")
	if port == "" {
		port = "5900"
	}

	sshCli, info, err := s.dialClientSSH(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer sshCli.Close()

	vncConn, err := sshCli.Dial("tcp", "127.0.0.1:"+port)
	if err != nil {
		http.Error(w, fmt.Sprintf("VNC on 127.0.0.1:%s unreachable: %v", port, err), http.StatusBadGateway)
		return
	}
	defer vncConn.Close()

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()

	s.registry.AddAudit("WEB_VNC", info.Name, clientIP(r), "127.0.0.1:"+port)

	var wsMu sync.Mutex
	done := make(chan struct{}, 2)

	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := vncConn.Read(buf)
			if n > 0 {
				wsMu.Lock()
				werr := ws.WriteMessage(websocket.BinaryMessage, buf[:n])
				wsMu.Unlock()
				if werr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		done <- struct{}{}
	}()

	go func() {
		for {
			msgType, data, err := ws.ReadMessage()
			if err != nil {
				break
			}
			if msgType == websocket.BinaryMessage || msgType == websocket.TextMessage {
				if _, err := vncConn.Write(data); err != nil {
					break
				}
			}
		}
		done <- struct{}{}
	}()

	<-done
}

func (s *Server) handleAPIVNCStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `
$listening = $false
try {
  $tc = New-Object System.Net.Sockets.TcpClient
  $ar = $tc.BeginConnect('127.0.0.1', 5900, $null, $null)
  if($ar.AsyncWaitHandle.WaitOne(300, $false) -and $tc.Connected){ $listening = $true }
  $tc.Close()
} catch {}
[PSCustomObject]@{ listening=$listening } | ConvertTo-Json -Compress`

	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIVNCInstall(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID       string `json:"id"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.ID == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(req.Password) < 6 {
		req.Password = "SupportVnc1"
	}
	if len(req.Password) > 8 {
		req.Password = req.Password[:8]
	}

	script := fmt.Sprintf(`
try { [Net.ServicePointManager]::SecurityProtocol = 3072 } catch {}
$msi = "$env:TEMP\tightvnc.msi"
(New-Object System.Net.WebClient).DownloadFile('https://www.tightvnc.com/download/2.8.85/tightvnc-2.8.85-gpl-setup-64bit.msi', $msi)
$args = '/i "' + $msi + '" /quiet /norestart ADDLOCAL="Server" SERVER_REGISTER_AS_SERVICE=1 SERVER_ADD_FIREWALL_EXCEPTION=0 SET_LOOPBACKONLY=1 VALUE_OF_LOOPBACKONLY=1 SET_ALLOWLOOPBACK=1 VALUE_OF_ALLOWLOOPBACK=1 SET_REMOVEWALLPAPER=1 VALUE_OF_REMOVEWALLPAPER=0 SET_USEVNCAUTHENTICATION=1 VALUE_OF_USEVNCAUTHENTICATION=1 SET_PASSWORD=1 VALUE_OF_PASSWORD=%s'
$p = Start-Process msiexec.exe -ArgumentList $args -Wait -PassThru
if (Test-Path 'HKLM:\SOFTWARE\TightVNC\Server') { Set-ItemProperty -Path 'HKLM:\SOFTWARE\TightVNC\Server' -Name 'RemoveWallpaper' -Value 0 -Type DWord -ErrorAction SilentlyContinue }
Start-Service tvnserver -ErrorAction SilentlyContinue
"ExitCode: $($p.ExitCode)"`, escapePS(req.Password))

	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("VNC_INSTALL", info.Name, clientIP(r), out)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}
