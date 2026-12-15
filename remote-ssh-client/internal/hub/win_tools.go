package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// handleAPIDiagnose runs a single fast PowerShell health snapshot on a Windows PC
// and returns structured metrics plus human-readable findings.
func (s *Server) handleAPIDiagnose(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}

	script := `
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$os = Get-CimInstance Win32_OperatingSystem
$cpuPct = [math]::Round((Get-CimInstance Win32_Processor | Measure-Object -Property LoadPercentage -Average).Average, 1)
$ramPct = [math]::Round((($os.TotalVisibleMemorySize - $os.FreePhysicalMemory) / $os.TotalVisibleMemorySize) * 100, 1)
$disks = @(Get-CimInstance Win32_LogicalDisk -Filter "DriveType=3" | ForEach-Object {
  [PSCustomObject]@{ name=$_.DeviceID; free_gb=[math]::Round($_.FreeSpace/1GB,1); total_gb=[math]::Round($_.Size/1GB,1) }
})
$topCPU = @(Get-Process | Sort-Object CPU -Descending | Select-Object -First 4 Id,ProcessName,@{N='CPU';E={[math]::Round($_.CPU,1)}},@{N='MemMB';E={[math]::Round($_.WorkingSet64/1MB,1)}})
$topMem = @(Get-Process | Sort-Object WorkingSet64 -Descending | Select-Object -First 4 Id,ProcessName,@{N='MemMB';E={[math]::Round($_.WorkingSet64/1MB,1)}},@{N='CPU';E={[math]::Round($_.CPU,1)}})
$gw = (Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue | Sort-Object RouteMetric | Select-Object -First 1 -ExpandProperty NextHop) + ''
$gwOk = $false; if($gw){ try { $gwOk = (Test-Connection -ComputerName $gw -Count 1 -Quiet -ErrorAction SilentlyContinue) } catch {} }
$inetOk = $false; try { $inetOk = (Test-Connection -ComputerName '1.1.1.1' -Count 1 -Quiet -ErrorAction SilentlyContinue) } catch {}
$dnsOk = $false; try { $null = [System.Net.Dns]::GetHostEntry('google.com'); $dnsOk = $true } catch {}
$sp = Get-Service -Name Spooler -ErrorAction SilentlyContinue
$spStatus = if($sp){ $sp.Status.ToString() } else { 'Missing' }
$printJobs = 0; try { $printJobs = @(Get-CimInstance Win32_PrintJob -ErrorAction SilentlyContinue).Count } catch {}
$since = (Get-Date).AddHours(-1)
$errs = @(Get-WinEvent -FilterHashtable @{LogName='System','Application'; Level=1,2; StartTime=$since} -MaxEvents 8 -ErrorAction SilentlyContinue | ForEach-Object {
  [PSCustomObject]@{ time=$_.TimeCreated.ToString('HH:mm:ss'); log=$_.LogName; source=$_.ProviderName; msg=($_.Message -replace '\s+',' ').Trim().Substring(0, [math]::Min(140, ($_.Message -replace '\s+',' ').Trim().Length)) }
})
[PSCustomObject]@{
  cpu_percent = $cpuPct
  ram_percent = $ramPct
  disks = $disks
  top_cpu = $topCPU
  top_mem = $topMem
  gateway = $gw
  gateway_ok = $gwOk
  internet_ok = $inetOk
  dns_ok = $dnsOk
  spooler = $spStatus
  print_jobs = $printJobs
  errors = $errs
} | ConvertTo-Json -Depth 4 -Compress`

	out, info, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("DIAGNOSE", info.Name, clientIP(r), "")
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

// handleAPIStartup lists Windows Startup entries (Registry Run + Startup folder) and Scheduled Tasks.
func (s *Server) handleAPIStartup(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	script := `
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$startup = @()
function Get-StartupEnabled($appPath, $itemName) {
  if(-not (Test-Path $appPath)) { return $true }
  try {
    $v = (Get-ItemProperty -Path $appPath -Name $itemName -ErrorAction SilentlyContinue).$itemName
    if($v -is [byte[]] -and $v.Length -ge 1) {
      return (($v[0] % 2) -eq 0)
    }
  } catch {}
  return $true
}
$hiveApproved = @{
  'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
  'HKLM:\Software\Microsoft\Windows\CurrentVersion\Run' = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
  'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run' = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32'
}
foreach($hive in @('HKCU:\Software\Microsoft\Windows\CurrentVersion\Run','HKLM:\Software\Microsoft\Windows\CurrentVersion\Run','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run')) {
  if(Test-Path $hive) {
    $props = Get-ItemProperty $hive -ErrorAction SilentlyContinue
    if($props) {
      foreach($p in $props.PSObject.Properties) {
        if($p.Name -notin @('PSPath','PSParentPath','PSChildName','PSDrive','PSProvider')) {
          $en = Get-StartupEnabled $hiveApproved[$hive] $p.Name
          $startup += [PSCustomObject]@{ name=$p.Name; command=($p.Value + ''); source=$hive; kind='registry'; enabled=$en }
        }
      }
    }
  }
}
$userStartup = [Environment]::GetFolderPath('Startup')
$commonStartup = [Environment]::GetFolderPath('CommonStartup')
foreach($pair in @(@{dir=$userStartup; app='HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder'}, @{dir=$commonStartup; app='HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder'})) {
  if($pair.dir -and (Test-Path $pair.dir)) {
    Get-ChildItem $pair.dir -File -ErrorAction SilentlyContinue | ForEach-Object {
      $en = Get-StartupEnabled $pair.app $_.Name
      $startup += [PSCustomObject]@{ name=$_.Name; command=$_.FullName; source=$pair.dir; kind='folder'; enabled=$en }
    }
  }
}
$tasks = @(Get-ScheduledTask -ErrorAction SilentlyContinue | Where-Object { $_.TaskPath -notlike '\Microsoft\Windows\*' } | Select-Object -First 120 | ForEach-Object {
  $ti = $_ | Get-ScheduledTaskInfo -ErrorAction SilentlyContinue
  $act = ($_.Actions | Select-Object -First 1)
  $cmd = if($act){ ($act.Execute + ' ' + $act.Arguments).Trim() } else { '' }
  [PSCustomObject]@{
    name=$_.TaskName
    path=$_.TaskPath
    state=$_.State.ToString()
    author=($_.Author + '')
    command=$cmd
    last_run=if($ti -and $ti.LastRunTime.Year -gt 1999){$ti.LastRunTime.ToString('yyyy-MM-dd HH:mm')}else{''}
  }
})
[PSCustomObject]@{ startup=$startup; tasks=$tasks } | ConvertTo-Json -Depth 4 -Compress`

	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIStartupToggle(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID      string `json:"id"`
		Kind    string `json:"kind"`
		Source  string `json:"source"`
		Name    string `json:"name"`
		Disable bool   `json:"disable"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Name == "" || req.Source == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var approvedPath string
	srcLow := strings.ToLower(req.Source)
	switch {
	case req.Kind == "folder" && strings.Contains(srcLow, "programdata"):
		approvedPath = `HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder`
	case req.Kind == "folder":
		approvedPath = `HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder`
	case strings.HasPrefix(srcLow, `hkcu:`):
		approvedPath = `HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	case strings.Contains(srcLow, "wow6432node"):
		approvedPath = `HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32`
	case strings.HasPrefix(srcLow, `hklm:`):
		approvedPath = `HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	default:
		http.Error(w, "unsupported startup source", http.StatusBadRequest)
		return
	}
	stateByte := "0x02"
	actName := "STARTUP_ENABLE"
	if req.Disable {
		stateByte = "0x03"
		actName = "STARTUP_DISABLE"
	}
	script := fmt.Sprintf(`if(-not (Test-Path '%s')){ New-Item -Path '%s' -Force | Out-Null }; $b=[byte[]](%s,0,0,0,0,0,0,0,0,0,0,0); Set-ItemProperty -Path '%s' -Name '%s' -Value $b -Type Binary -Force; "OK"`,
		approvedPath, approvedPath, stateByte, approvedPath, escapePS(req.Name))
	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit(actName, info.Name, clientIP(r), req.Name)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func startupApprovedPath(kind, source string) (string, bool) {
	srcLow := strings.ToLower(source)
	switch {
	case kind == "folder" && strings.Contains(srcLow, "programdata"):
		return `HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder`, true
	case kind == "folder":
		return `HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder`, true
	case strings.HasPrefix(srcLow, `hkcu:`):
		return `HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`, true
	case strings.Contains(srcLow, "wow6432node"):
		return `HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32`, true
	case strings.HasPrefix(srcLow, `hklm:`):
		return `HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`, true
	default:
		return "", false
	}
}

func (s *Server) handleAPIStartupBulk(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID      string `json:"id"`
		Action  string `json:"action"`
		Startup []struct {
			Kind   string `json:"kind"`
			Source string `json:"source"`
			Name   string `json:"name"`
		} `json:"startup"`
		Tasks []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"tasks"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&req); err != nil || req.ID == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Action != "enable" && req.Action != "disable" && req.Action != "delete" {
		http.Error(w, "invalid action", http.StatusBadRequest)
		return
	}

	var sb strings.Builder
	for _, st := range req.Startup {
		if st.Name == "" || st.Source == "" {
			continue
		}
		if req.Action == "delete" {
			if st.Kind == "folder" {
				sb.WriteString(fmt.Sprintf("try { Remove-Item -LiteralPath (Join-Path '%s' '%s') -Force -ErrorAction SilentlyContinue } catch {};\n", escapePS(st.Source), escapePS(st.Name)))
			} else {
				sb.WriteString(fmt.Sprintf("try { Remove-ItemProperty -Path '%s' -Name '%s' -Force -ErrorAction SilentlyContinue } catch {};\n", escapePS(st.Source), escapePS(st.Name)))
			}
			continue
		}
		approvedPath, ok := startupApprovedPath(st.Kind, st.Source)
		if !ok {
			continue
		}
		stateByte := "0x02"
		if req.Action == "disable" {
			stateByte = "0x03"
		}
		sb.WriteString(fmt.Sprintf("try { if(-not (Test-Path '%s')){ New-Item -Path '%s' -Force | Out-Null }; $b=[byte[]](%s,0,0,0,0,0,0,0,0,0,0,0); Set-ItemProperty -Path '%s' -Name '%s' -Value $b -Type Binary -Force } catch {};\n",
			approvedPath, approvedPath, stateByte, approvedPath, escapePS(st.Name)))
	}
	for _, tk := range req.Tasks {
		if tk.Name == "" {
			continue
		}
		tp := tk.Path
		if tp == "" {
			tp = `\`
		}
		switch req.Action {
		case "enable":
			sb.WriteString(fmt.Sprintf("try { Enable-ScheduledTask -TaskName '%s' -TaskPath '%s' -ErrorAction SilentlyContinue | Out-Null } catch {};\n", escapePS(tk.Name), escapePS(tp)))
		case "disable":
			sb.WriteString(fmt.Sprintf("try { Disable-ScheduledTask -TaskName '%s' -TaskPath '%s' -ErrorAction SilentlyContinue | Out-Null } catch {};\n", escapePS(tk.Name), escapePS(tp)))
		case "delete":
			sb.WriteString(fmt.Sprintf("try { Unregister-ScheduledTask -TaskName '%s' -TaskPath '%s' -Confirm:$false -ErrorAction SilentlyContinue } catch {};\n", escapePS(tk.Name), escapePS(tp)))
		}
	}
	sb.WriteString(`"OK"`)

	out, info, err := s.execClientPS(req.ID, sb.String())
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("STARTUP_BULK_"+strings.ToUpper(req.Action), info.Name, clientIP(r), fmt.Sprintf("startup:%d tasks:%d", len(req.Startup), len(req.Tasks)))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAPIStartupDelete(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Source string `json:"source"`
		Name   string `json:"name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Name == "" || req.Source == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var script string
	if req.Kind == "folder" {
		script = fmt.Sprintf(`Remove-Item -LiteralPath (Join-Path '%s' '%s') -Force; "Deleted"`, escapePS(req.Source), escapePS(req.Name))
	} else {
		script = fmt.Sprintf(`Remove-ItemProperty -Path '%s' -Name '%s' -Force; "Deleted"`, escapePS(req.Source), escapePS(req.Name))
	}
	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("STARTUP_DEL", info.Name, clientIP(r), req.Name)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAPITaskAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Path   string `json:"path"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Name == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	tp := req.Path
	if tp == "" {
		tp = `\`
	}
	var script string
	switch req.Action {
	case "enable":
		script = fmt.Sprintf(`Enable-ScheduledTask -TaskName '%s' -TaskPath '%s' | Out-Null; "Enabled"`, escapePS(req.Name), escapePS(tp))
	case "disable":
		script = fmt.Sprintf(`Disable-ScheduledTask -TaskName '%s' -TaskPath '%s' | Out-Null; "Disabled"`, escapePS(req.Name), escapePS(tp))
	case "run":
		script = fmt.Sprintf(`Start-ScheduledTask -TaskName '%s' -TaskPath '%s'; "Started"`, escapePS(req.Name), escapePS(tp))
	case "delete":
		script = fmt.Sprintf(`Unregister-ScheduledTask -TaskName '%s' -TaskPath '%s' -Confirm:$false; "Deleted"`, escapePS(req.Name), escapePS(tp))
	default:
		http.Error(w, "invalid action", http.StatusBadRequest)
		return
	}
	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("TASK_"+strings.ToUpper(req.Action), info.Name, clientIP(r), req.Name)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// handleAPINetMap returns a topology graph for a group (or all groups), combining
// MikroTik gateways, Windows/Android clients, and optional live LAN discovery from an online MikroTik/PC.
func (s *Server) handleAPINetMap(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	group := strings.TrimSpace(r.URL.Query().Get("group"))
	scan := r.URL.Query().Get("scan") == "1"

	all := s.registry.List()
	groupSet := make(map[string]bool)
	var clients []ClientInfo
	for _, c := range all {
		g := strings.TrimSpace(c.Group)
		if g == "" {
			g = "Без группы"
		}
		groupSet[g] = true
		if group == "" || strings.EqualFold(g, group) {
			clients = append(clients, c)
		}
	}
	var groups []string
	for g := range groupSet {
		groups = append(groups, g)
	}
	sort.Strings(groups)

	type lanDevice struct {
		IP       string `json:"ip"`
		MAC      string `json:"mac"`
		Hostname string `json:"hostname"`
		Vendor   string `json:"vendor,omitempty"`
		Source   string `json:"source"`
		PivotID  string `json:"pivot_id,omitempty"`
	}
	var lanDevices []lanDevice

	if scan {
		// Prefer online MikroTik in this group for instant ARP+DHCP list, fallback to online Windows PC
		var mkID, winID string
		for _, c := range clients {
			if c.Online && !c.Blocked {
				if c.Platform == "mikrotik" && mkID == "" {
					mkID = c.ID
				} else if (c.Platform == "" || c.Platform == "win") && winID == "" {
					winID = c.ID
				}
			}
		}
		if mkID != "" {
			out, _, err := s.execMikroTikSSH(mkID, "/ip dhcp-server lease print detail without-paging\n:put \"===ARP===\"\n/ip arp print detail without-paging")
			if err == nil && out != "" {
				parts := strings.SplitN(out, "===ARP===", 2)
				byIP := make(map[string]lanDevice)
				for _, l := range parseROSDetailBlocks(parts[0]) {
					ip := l["address"]
					if ip == "" {
						continue
					}
					mac := strings.ToUpper(l["mac-address"])
					byIP[ip] = lanDevice{
						IP:       ip,
						MAC:      mac,
						Hostname: l["host-name"],
						Vendor:   lookupMACVendor(mac),
						Source:   "MikroTik DHCP",
						PivotID:  mkID,
					}
				}
				if len(parts) == 2 {
					for _, a := range parseROSDetailBlocks(parts[1]) {
						ip := a["address"]
						if ip == "" {
							continue
						}
						if _, exists := byIP[ip]; !exists {
							mac := strings.ToUpper(a["mac-address"])
							byIP[ip] = lanDevice{
								IP:      ip,
								MAC:     mac,
								Vendor:  lookupMACVendor(mac),
								Source:  "MikroTik ARP",
								PivotID: mkID,
							}
						}
					}
				}
				for _, d := range byIP {
					lanDevices = append(lanDevices, d)
				}
			}
		} else if winID != "" {
			out, _, err := s.execClientPS(winID, `Get-NetNeighbor -AddressFamily IPv4 -State Reachable,Stale -ErrorAction SilentlyContinue | Where-Object { $_.IPAddress -notlike '224.*' -and $_.IPAddress -notlike '239.*' -and $_.IPAddress -ne '255.255.255.255' } | Select-Object -First 60 @{N='ip';E={$_.IPAddress}},@{N='mac';E={$_.LinkLayerAddress}} | ConvertTo-Json -Compress`)
			if err == nil && strings.HasPrefix(strings.TrimSpace(out), "[") {
				var rows []struct {
					IP  string `json:"ip"`
					MAC string `json:"mac"`
				}
				if json.Unmarshal([]byte(out), &rows) == nil {
					for _, row := range rows {
						mac := strings.ToUpper(strings.ReplaceAll(row.MAC, "-", ":"))
						lanDevices = append(lanDevices, lanDevice{
							IP:      row.IP,
							MAC:     mac,
							Vendor:  lookupMACVendor(mac),
							Source:  "Windows ARP",
							PivotID: winID,
						})
					}
				}
			}
		}
		sort.Slice(lanDevices, func(i, j int) bool { return lanDevices[i].IP < lanDevices[j].IP })
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"groups":      groups,
		"clients":     clients,
		"lan_devices": lanDevices,
		"scanned_at":  time.Now().UTC(),
	})
}
