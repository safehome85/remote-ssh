package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const psWifiSnippet = `
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$wifiSsid = ''; $wifiPass = ''; $wifiProfiles = @()
try {
  $wi = (& cmd /c "chcp 65001 >nul & netsh wlan show interfaces" 2>$null) | Out-String
  if ($wi -match '(?m)^\s*SSID\s*:\s*(.+)$') { $wifiSsid = $Matches[1].Trim() }
  $profs = @((& cmd /c "chcp 65001 >nul & netsh wlan show profiles" 2>$null) | ForEach-Object { if ($_ -match '^\s*(?:All User Profile|Все профили пользователей)\s*:\s*(.+)$') { $Matches[1].Trim() } } | Select-Object -Unique)
  if (-not $wifiSsid) {
    $ncp = (Get-NetConnectionProfile -ErrorAction SilentlyContinue | Where-Object { $_.InterfaceAlias -match 'Wi-Fi|Беспровод|WLAN|Wireless' } | Select-Object -First 1 -ExpandProperty Name) + ''
    $ncpBase = ($ncp -replace '\s+\d+$','').Trim()
    if ($profs -contains $ncp) { $wifiSsid = $ncp }
    elseif ($profs -contains $ncpBase) { $wifiSsid = $ncpBase }
    elseif ($profs.Count -gt 0 -and $ncp) { $wifiSsid = $profs[0] }
  }
  foreach ($p in $profs) {
    $safeP = $p -replace '"',''
    $wp = (& cmd /c ("chcp 65001 >nul & netsh wlan show profile name=""" + $safeP + """ key=clear") 2>$null) | Out-String
    $pass = ''
    if ($wp -match '(?m)^\s*(?:Key Content|Содержимое ключа)\s*:\s*(.+)$') { $pass = $Matches[1].Trim() }
    $wifiProfiles += [PSCustomObject]@{ ssid = $p; password = $pass }
    if ($p -eq $wifiSsid -and $pass) { $wifiPass = $pass }
  }
  if ($wifiSsid -and -not $wifiPass) {
    $safeSsid = $wifiSsid -replace '"',''
    $wp = (& cmd /c ("chcp 65001 >nul & netsh wlan show profile name=""" + $safeSsid + """ key=clear") 2>$null) | Out-String
    if ($wp -match '(?m)^\s*(?:Key Content|Содержимое ключа)\s*:\s*(.+)$') { $wifiPass = $Matches[1].Trim() }
  }
} catch {}
`

func (s *Server) handleAPIAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	var script string
	switch req.Action {
	case "anydesk_id":
		script = `$id = ''; $f = 'C:\ProgramData\AnyDesk\ad_svc.trace'; if(Test-Path $f){ $m = Select-String -Path $f -Pattern 'Client-ID:\s*(\d+)' | Select-Object -Last 1; if($m){ $id = $m.Matches[0].Groups[1].Value } }; if(-not $id){ $p='C:\Program Files (x86)\AnyDesk\AnyDesk.exe'; if(Test-Path $p){ $id = (& $p --get-id) -join '' } }; if($id){ "AnyDesk ID: $id" } else { "AnyDesk не найден или ID не определён" }`
	case "restart_spooler":
		script = `Restart-Service Spooler -Force; (Get-Service Spooler).Status.ToString()`
	case "clear_temp":
		script = `$c = 0; Get-ChildItem "$env:TEMP\*","C:\Windows\Temp\*" -ErrorAction SilentlyContinue | ForEach-Object { try { Remove-Item $_.FullName -Recurse -Force -ErrorAction Stop; $c++ } catch {} }; "Удалено объектов Temp: $c"`
	case "reboot":
		script = `shutdown.exe /r /t 5 /f; "Перезагрузка запущена (через 5 сек)"`
	case "uninstall_agent":
		script = `Start-Process cmd.exe -ArgumentList '/c timeout /t 2 & sc stop SupportAgent & sc delete SupportAgent & rmdir /s /q "C:\ProgramData\SupportAgent"' -WindowStyle Hidden; "Запущено удаление агента SupportAgent"`
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}

	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("ACTION_"+req.Action, info.Name, clientIP(r), out)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

func (s *Server) handleAPIBulk(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		IDs     []string `json:"ids"`
		Command string   `json:"command"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32768)).Decode(&req); err != nil || len(req.IDs) == 0 || req.Command == "" {
		http.Error(w, "ids and command are required", http.StatusBadRequest)
		return
	}

	type bulkResult struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Output string `json:"output"`
		Error  string `json:"error,omitempty"`
	}

	results := make([]bulkResult, len(req.IDs))
	var wg sync.WaitGroup
	for i, id := range req.IDs {
		wg.Add(1)
		go func(idx int, targetID string) {
			defer wg.Done()
			if sess, info, ok := s.lookupAndroid(targetID); ok {
				out, err := sess.call("exec", map[string]any{"command": req.Command}, 30*time.Second)
				errMsg := ""
				if err != nil {
					errMsg = err.Error()
				}
				results[idx] = bulkResult{ID: targetID, Name: info.Name, Output: out, Error: errMsg}
				return
			}
			if _, _, info, ok := s.registry.LookupTarget(targetID); ok && info.Platform == "mikrotik" {
				out, minfo, err := s.execMikroTikSSH(targetID, req.Command)
				name := minfo.Name
				if name == "" {
					name = targetID
				}
				errMsg := ""
				if err != nil {
					errMsg = err.Error()
				}
				results[idx] = bulkResult{ID: targetID, Name: name, Output: out, Error: errMsg}
				return
			}
			out, info, err := s.execClientPS(targetID, req.Command)
			name := info.Name
			if name == "" {
				name = targetID
			}
			errMsg := ""
			if err != nil {
				errMsg = err.Error()
			}
			results[idx] = bulkResult{ID: targetID, Name: name, Output: out, Error: errMsg}
		}(i, id)
	}
	wg.Wait()

	s.registry.AddAudit("BULK_EXEC", fmt.Sprintf("%d hosts", len(req.IDs)), clientIP(r), req.Command)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

func (s *Server) handleAPIInventory(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	if r.URL.Query().Get("refresh") != "1" {
		for _, c := range s.registry.List() {
			if c.ID == id && !c.Inventory.UpdatedAt.IsZero() {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(c.Inventory)
				return
			}
		}
	}

	script := `
$cpu = (Get-CimInstance Win32_Processor | Select-Object -First 1 -ExpandProperty Name).Trim()
$cs = Get-CimInstance Win32_ComputerSystem
$bios = Get-CimInstance Win32_BIOS
$ram = [math]::Round($cs.TotalPhysicalMemory / 1GB, 1)
$ips = (Get-NetIPAddress -AddressFamily IPv4 | Where-Object { $_.InterfaceAlias -notlike '*Loopback*' -and $_.IPAddress -notlike '169.254.*' } | Select-Object -ExpandProperty IPAddress) -join ', '
$nets = @(Get-CimInstance Win32_NetworkAdapterConfiguration -Filter "IPEnabled=True" -ErrorAction SilentlyContinue | ForEach-Object {
  $ipv4 = @($_.IPAddress | Where-Object { $_ -match '^\d+\.\d+\.\d+\.\d+$' })
  [PSCustomObject]@{
    name    = ($_.Description + '')
    ip      = ($ipv4 -join ', ')
    mask    = ($(if($_.IPSubnet){$_.IPSubnet[0]}else{''}))
    gateway = ($(if($_.DefaultIPGateway){$_.DefaultIPGateway -join ', '}else{''}))
    dns     = ($(if($_.DNSServerSearchOrder){$_.DNSServerSearchOrder -join ', '}else{''}))
    mac     = ($_.MACAddress + '')
    dhcp    = [bool]$_.DHCPEnabled
  }
})
$sw = @('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*') | ForEach-Object { Get-ItemProperty $_ -ErrorAction SilentlyContinue } | Where-Object { $_.DisplayName } | Select-Object -ExpandProperty DisplayName -Unique | Sort-Object
` + psWifiSnippet + `
[PSCustomObject]@{
  cpu = $cpu
  ram_gb = $ram
  model = ($cs.Manufacturer + ' ' + $cs.Model).Trim()
  serial = ($bios.SerialNumber).Trim()
  local_ips = $ips
  wifi_ssid = $wifiSsid
  wifi_pass = $wifiPass
  wifi_profiles = @($wifiProfiles)
  network_adapters = $nets
  software = @($sw)
} | ConvertTo-Json -Depth 4 -Compress`

	out, info, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	var inv Inventory
	if err := json.Unmarshal([]byte(out), &inv); err != nil {
		http.Error(w, "parse inventory error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.registry.UpdateInventory(id, inv)
	s.recordClientWifi(info.Name, inv.WifiSSID, inv.WifiPass, inv.WifiProfiles)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(inv)
}

func (s *Server) handleAPIServices(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `Get-Service | Sort-Object Status,DisplayName | Select-Object Name,DisplayName,@{N='Status';E={$_.Status.ToString()}},@{N='StartType';E={$_.StartType.ToString()}} | ConvertTo-Json -Compress`
	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIServiceAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Name == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var verb string
	switch req.Action {
	case "start":
		verb = "Start-Service"
	case "stop":
		verb = "Stop-Service -Force"
	case "restart":
		verb = "Restart-Service -Force"
	default:
		http.Error(w, "invalid action", http.StatusBadRequest)
		return
	}
	script := fmt.Sprintf(`%s -Name '%s'; (Get-Service -Name '%s').Status.ToString()`, verb, escapePS(req.Name), escapePS(req.Name))
	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("SVC_"+req.Action, info.Name, clientIP(r), req.Name+" -> "+out)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": out})
}

func (s *Server) handleAPIProcesses(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `Get-Process | Sort-Object WorkingSet64 -Descending | Select-Object -First 80 Id,ProcessName,@{N='MemMB';E={[math]::Round($_.WorkingSet64/1MB,1)}},@{N='CPU';E={[math]::Round($_.CPU,1)}} | ConvertTo-Json -Compress`
	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIProcessKill(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID  string `json:"id"`
		PID int    `json:"pid"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.PID <= 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	script := fmt.Sprintf(`Stop-Process -Id %d -Force; "Killed PID %d"`, req.PID, req.PID)
	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("PROC_KILL", info.Name, clientIP(r), fmt.Sprintf("PID %d", req.PID))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

func (s *Server) handleAPILANScan(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `
$ipObj = Get-NetIPAddress -AddressFamily IPv4 | Where-Object { $_.InterfaceAlias -notlike '*Loopback*' -and $_.InterfaceAlias -notlike '*ZeroTier*' -and $_.IPAddress -notlike '169.254.*' } | Select-Object -First 1
$prefix = ($ipObj.IPAddress -split '\.')[0..2] -join '.'

# 1. DHCP Discover probe
$dhcp = @()
try {
  $u = New-Object System.Net.Sockets.UdpClient
  $u.Client.SetSocketOption([System.Net.Sockets.SocketOptionLevel]::Socket, [System.Net.Sockets.SocketOptionName]::ReuseAddress, $true)
  $u.Client.Bind((New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Any, 68)))
  $u.EnableBroadcast = $true
  $u.Client.ReceiveTimeout = 2000
  $pkt = New-Object byte[] 300
  $pkt[0]=1; $pkt[1]=1; $pkt[2]=6; $pkt[4]=0x12; $pkt[5]=0x34; $pkt[6]=0x56; $pkt[7]=0x78; $pkt[10]=0x80
  $pkt[28]=0xAA; $pkt[29]=0xBB; $pkt[30]=0xCC; $pkt[31]=0xDD; $pkt[32]=0xEE; $pkt[33]=0xFF
  $pkt[236]=99; $pkt[237]=130; $pkt[238]=83; $pkt[239]=99; $pkt[240]=53; $pkt[241]=1; $pkt[242]=1; $pkt[243]=255
  [void]$u.Send($pkt, $pkt.Length, (New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Broadcast, 67)))
  $end = (Get-Date).AddSeconds(2)
  $seen = @{}
  while((Get-Date) -lt $end) {
    try {
      $rEP = New-Object System.Net.IPEndPoint([System.Net.IPAddress]::Any, 0)
      $rx = $u.Receive([ref]$rEP)
      $si = $rEP.Address.ToString()
      $yi = "$($rx[16]).$($rx[17]).$($rx[18]).$($rx[19])"
      if(-not $seen[$si]) { $seen[$si]=$true; $dhcp += [PSCustomObject]@{ server=$si; offered_ip=$yi } }
    } catch { break }
  }
  $u.Close()
} catch {}

# 2. Subnet ping + parallel DNS + ports + HTTP title
$tasks = 1..254 | ForEach-Object { $ip = "$prefix.$_"; [PSCustomObject]@{ IP=$ip; Ping=(New-Object System.Net.NetworkInformation.Ping).SendPingAsync($ip, 250) } }
[System.Threading.Tasks.Task]::WaitAll($tasks.Ping)
$alive = @($tasks | Where-Object { $_.Ping.Result.Status -eq 'Success' } | Select-Object -ExpandProperty IP)

$dnsMap = @{}
$dnsTasks = $alive | ForEach-Object { $ip = $_; [PSCustomObject]@{ IP=$ip; Task=[System.Net.Dns]::GetHostEntryAsync($ip) } }
$deadline = (Get-Date).AddMilliseconds(1500)
while((Get-Date) -lt $deadline -and ($dnsTasks | Where-Object { -not $_.Task.IsCompleted }).Count -gt 0) { Start-Sleep -Milliseconds 50 }
foreach($dt in $dnsTasks) {
  if($dt.Task.Status -eq 'RanToCompletion' -and $dt.Task.Result.HostName) { $dnsMap[$dt.IP] = $dt.Task.Result.HostName }
}

# 3. Parallel TCP port scan across all alive hosts (300ms total wait)
$portTasks = @()
foreach($ip in $alive) {
  foreach($p in @(22,80,443,445,554,3389,7070,8291,9100)) {
    $tc = New-Object System.Net.Sockets.TcpClient
    try {
      $ar = $tc.BeginConnect($ip, $p, $null, $null)
      $portTasks += [PSCustomObject]@{ IP=$ip; Port=$p; TC=$tc; AR=$ar }
    } catch { $tc.Close() }
  }
}
Start-Sleep -Milliseconds 320
$portMap = @{}
foreach($pt in $portTasks) {
  try {
    if($pt.AR.IsCompleted -and $pt.TC.Connected) {
      if(-not $portMap[$pt.IP]) { $portMap[$pt.IP] = @() }
      $portMap[$pt.IP] += $pt.Port
    }
  } catch {} finally { $pt.TC.Close() }
}

$macMap = @{}
Get-NetNeighbor -AddressFamily IPv4 -ErrorAction SilentlyContinue | ForEach-Object {
  if($_.IPAddress -and $_.LinkLayerAddress -and -not $macMap[$_.IPAddress]) { $macMap[$_.IPAddress] = $_.LinkLayerAddress }
}

$hosts = foreach($ip in $alive) {
  $mac = $macMap[$ip]
  $ports = @($portMap[$ip])
  $title = ''
  if(($ports -contains 80) -or ($ports -contains 443)) {
    $sch = if($ports -contains 80){'http'}else{'https'}
    try {
      $req = [System.Net.HttpWebRequest]::Create($sch + '://' + $ip + '/')
      $req.Timeout = 400
      $req.ReadWriteTimeout = 400
      $req.AllowAutoRedirect = $false
      $resp = $req.GetResponse()
      $sr = New-Object System.IO.StreamReader($resp.GetResponseStream())
      $buf = New-Object char[] 4096
      $n = $sr.Read($buf, 0, $buf.Length)
      $html = -join $buf[0..($n-1)]
      $resp.Close()
      if($html -match '<title[^>]*>\s*([^<]{1,80})\s*</title>') { $title = $Matches[1].Trim() }
    } catch {}
  }
  [PSCustomObject]@{ ip=$ip; hostname=$dnsMap[$ip]; mac=$mac; title=$title; ports=@($ports) }
}
[PSCustomObject]@{ subnet="$prefix.0/24"; dhcp_servers=@($dhcp); hosts=@($hosts) } | ConvertTo-Json -Depth 4 -Compress`

	out, info, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	var scanRes struct {
		Subnet      string `json:"subnet"`
		DHCPServers []any  `json:"dhcp_servers"`
		Hosts       []struct {
			IP       string `json:"ip"`
			Hostname string `json:"hostname"`
			MAC      string `json:"mac"`
			Title    string `json:"title"`
			Ports    []int  `json:"ports"`
			Vendor   string `json:"vendor"`
			Kind     string `json:"kind"`
		} `json:"hosts"`
	}
	if json.Unmarshal([]byte(out), &scanRes) == nil {
		for i := range scanRes.Hosts {
			h := &scanRes.Hosts[i]
			h.Vendor = lookupMACVendor(h.MAC)
			h.Kind = guessDeviceType(h.IP, h.Hostname, h.Vendor, h.Title, h.Ports)
		}
		if enriched, err := json.Marshal(scanRes); err == nil {
			out = string(enriched)
		}
	}

	s.registry.AddAudit("LAN_SCAN", info.Name, clientIP(r), "")
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func (s *Server) handleAPIEvents(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	logName := r.URL.Query().Get("log")
	if logName != "Application" {
		logName = "System"
	}
	script := fmt.Sprintf(`
$ev = Get-WinEvent -FilterHashtable @{LogName='%s'; Level=1,2,3} -MaxEvents 40 -ErrorAction SilentlyContinue | Select-Object @{N='Time';E={$_.TimeCreated.ToString('yyyy-MM-dd HH:mm:ss')}},@{N='Level';E={$_.LevelDisplayName}},@{N='Source';E={$_.ProviderName}},Id,@{N='Message';E={($_.Message -replace '\s+',' ').Trim()}}
if(-not $ev){ '[]' } else { @($ev) | ConvertTo-Json -Compress }`, logName)

	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	pts, ok := s.registry.GetMetrics(id)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(pts)
}

func (s *Server) handleAPINetwork(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	if r.URL.Query().Get("refresh") != "1" {
		for _, c := range s.registry.List() {
			if c.ID == id && len(c.Inventory.NetworkAdapters) > 0 {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(c.Inventory)
				return
			}
		}
	}

	script := `
$ips = (Get-NetIPAddress -AddressFamily IPv4 | Where-Object { $_.InterfaceAlias -notlike '*Loopback*' -and $_.IPAddress -notlike '169.254.*' } | Select-Object -ExpandProperty IPAddress) -join ', '
$nets = @(Get-CimInstance Win32_NetworkAdapterConfiguration -Filter "IPEnabled=True" -ErrorAction SilentlyContinue | ForEach-Object {
  $ipv4 = @($_.IPAddress | Where-Object { $_ -match '^\d+\.\d+\.\d+\.\d+$' })
  [PSCustomObject]@{
    name    = ($_.Description + '')
    ip      = ($ipv4 -join ', ')
    mask    = ($(if($_.IPSubnet){$_.IPSubnet[0]}else{''}))
    gateway = ($(if($_.DefaultIPGateway){$_.DefaultIPGateway -join ', '}else{''}))
    dns     = ($(if($_.DNSServerSearchOrder){$_.DNSServerSearchOrder -join ', '}else{''}))
    mac     = ($_.MACAddress + '')
    dhcp    = [bool]$_.DHCPEnabled
  }
})
` + psWifiSnippet + `
[PSCustomObject]@{
  local_ips = $ips
  wifi_ssid = $wifiSsid
  wifi_pass = $wifiPass
  wifi_profiles = @($wifiProfiles)
  network_adapters = $nets
} | ConvertTo-Json -Depth 4 -Compress`

	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	var res Inventory
	if json.Unmarshal([]byte(out), &res) == nil {
		for _, c := range s.registry.List() {
			if c.ID == id {
				inv := c.Inventory
				inv.LocalIPs = res.LocalIPs
				inv.WifiSSID = res.WifiSSID
				inv.WifiPass = res.WifiPass
				inv.WifiProfiles = res.WifiProfiles
				inv.NetworkAdapters = res.NetworkAdapters
				inv.UpdatedAt = time.Now().UTC()
				s.registry.UpdateInventory(id, inv)
				s.recordClientWifi(c.Name, res.WifiSSID, res.WifiPass, res.WifiProfiles)
				break
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}
