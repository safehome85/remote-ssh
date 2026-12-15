package hub

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

func (s *Server) handleAPIPrinters(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `
$printers = @()
if (Get-Command Get-Printer -ErrorAction SilentlyContinue) {
  $printers = @(Get-Printer | Select-Object Name,DriverName,PortName,Shared,ShareName,@{N='Status';E={$_.PrinterStatus.ToString()}},@{N='Jobs';E={@(Get-PrintJob -PrinterName $_.Name -ErrorAction SilentlyContinue).Count}})
  $drivers = @(Get-PrinterDriver | Select-Object -ExpandProperty Name | Sort-Object -Unique)
} else {
  $printers = @(Get-WmiObject Win32_Printer | Select-Object Name,DriverName,PortName,Shared,ShareName,@{N='Status';E={$_.PrinterStatus.ToString()}},@{N='Jobs';E={0}})
  $drivers = @(Get-WmiObject Win32_PrinterDriver | ForEach-Object { ($_.Name -split ',')[0] } | Sort-Object -Unique)
}
[PSCustomObject]@{ printers=$printers; drivers=$drivers } | ConvertTo-Json -Depth 4 -Compress`

	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIPrinterAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ShareName string `json:"share_name"`
		Action    string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Name == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	var script string
	n := escapePS(req.Name)
	switch req.Action {
	case "share":
		sn := strings.TrimSpace(req.ShareName)
		if sn == "" {
			sn = sanitizeName(req.Name)
		}
		script = fmt.Sprintf(`
Set-Printer -Name '%s' -Shared $true -ShareName '%s'
netsh advfirewall firewall set rule group="File and Printer Sharing" new enable=Yes | Out-Null
New-Item -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Print' -Force | Out-Null
Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Print' -Name 'RpcAuthnLevelPrivacyEnabled' -Value 0 -Type DWord -Force
Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Lsa' -Name 'LimitBlankPasswordUse' -Value 0 -Type DWord -Force
New-Item -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters' -Force | Out-Null
Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters' -Name 'AllowInsecureGuestAuth' -Value 1 -Type DWord -Force
"Принтер расшарен как '%s' (фикс рабочей группы применён)"`, n, escapePS(sn), escapePS(sn))

	case "unshare":
		script = fmt.Sprintf(`Set-Printer -Name '%s' -Shared $false; "Общий доступ отключён"`, n)

	case "clear_queue":
		script = fmt.Sprintf(`
if (Get-Command Get-PrintJob -ErrorAction SilentlyContinue) {
  Get-PrintJob -PrinterName '%s' -ErrorAction SilentlyContinue | Remove-PrintJob -ErrorAction SilentlyContinue
}
Restart-Service Spooler -Force
"Очередь печати очищена"`, n)

	case "test_page":
		script = fmt.Sprintf(`
$p = Get-WmiObject Win32_Printer -Filter "Name='%s'"
if ($p) { $r = $p.PrintTestPage(); "Пробная страница отправлена (код $($r.ReturnValue))" } else { "Принтер не найден" }`, strings.ReplaceAll(n, `\`, `\\`))

	case "set_default":
		script = fmt.Sprintf(`(New-Object -ComObject WScript.Network).SetDefaultPrinter('%s'); "Установлен по умолчанию"`, n)

	case "remove":
		script = fmt.Sprintf(`Remove-Printer -Name '%s'; "Принтер удалён"`, n)

	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}

	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("PRINTER_"+req.Action, info.Name, clientIP(r), req.Name)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

func (s *Server) handleAPIPrinterDiscover(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	host := strings.TrimSpace(r.URL.Query().Get("host"))
	if host == "" {
		http.Error(w, "host is required", http.StatusBadRequest)
		return
	}

	script := fmt.Sprintf(`
$h = '%s'
$found = @()
$lines = cmd /c "net view \\$h 2>&1"
foreach ($l in $lines) {
  if ($l -match '^\s*(.+?)\s+(Print|Печать)\s') {
    $sn = $Matches[1].Trim()
    $found += [PSCustomObject]@{ share=$sn; unc="\\$h\$sn" }
  }
}
if ($found.Count -eq 0) {
  $raw = ($lines | Out-String).Trim()
  [PSCustomObject]@{ shares=@(); raw=$raw } | ConvertTo-Json -Compress
} else {
  [PSCustomObject]@{ shares=$found; raw='' } | ConvertTo-Json -Depth 3 -Compress
}`, escapePS(host))

	out, _, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIPrinterConnect(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID          string `json:"id"`
		Mode        string `json:"mode"` // "unc" or "tcpip"
		UNC         string `json:"unc"`
		User        string `json:"user"`
		Pass        string `json:"pass"`
		IP          string `json:"ip"`
		Name        string `json:"name"`
		Driver      string `json:"driver"`
		TempDir     string `json:"temp_dir"`
		MakeDefault bool   `json:"make_default"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	var script string
	switch req.Mode {
	case "unc":
		unc := strings.TrimSpace(req.UNC)
		if unc == "" {
			http.Error(w, "unc path is required", http.StatusBadRequest)
			return
		}
		host := strings.Split(strings.TrimPrefix(unc, `\\`), `\`)[0]
		credCmd := ""
		if req.User != "" {
			credCmd = fmt.Sprintf(`cmdkey /add:%s /user:'%s' /pass:'%s' | Out-Null`, escapePS(host), escapePS(req.User), escapePS(req.Pass))
		}
		defCmd := ""
		if req.MakeDefault {
			defCmd = fmt.Sprintf(`try { (New-Object -ComObject WScript.Network).SetDefaultPrinter('%s') } catch {}`, escapePS(unc))
		}
		script = fmt.Sprintf(`
New-Item -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Print' -Force | Out-Null
Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Control\Print' -Name 'RpcAuthnLevelPrivacyEnabled' -Value 0 -Type DWord -Force
New-Item -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters' -Force | Out-Null
Set-ItemProperty -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters' -Name 'AllowInsecureGuestAuth' -Value 1 -Type DWord -Force
%s
$unc = '%s'
try { Add-Printer -ConnectionName $unc -ErrorAction Stop } catch {}
Start-Process rundll32.exe -ArgumentList ('printui.dll,PrintUIEntry /ga /n "' + $unc + '"') -Wait
Restart-Service Spooler -Force
%s
"Подключён общий принтер $unc (для всех пользователей ПК)"`, credCmd, escapePS(unc), defCmd)

	case "tcpip":
		ip := strings.TrimSpace(req.IP)
		if net.ParseIP(ip) == nil || req.Name == "" || req.Driver == "" {
			http.Error(w, "valid ip, name, and driver are required", http.StatusBadRequest)
			return
		}
		portName := "IP_" + ip
		defCmd := ""
		if req.MakeDefault {
			defCmd = fmt.Sprintf(`try { (New-Object -ComObject WScript.Network).SetDefaultPrinter('%s') } catch {}`, escapePS(req.Name))
		}
		cleanupCmd := ""
		if strings.HasPrefix(req.TempDir, `C:\Windows\Temp\prndrv-`) {
			cleanupCmd = fmt.Sprintf(`finally { Remove-Item -LiteralPath '%s' -Recurse -Force -ErrorAction SilentlyContinue }`, escapePS(req.TempDir))
		}
		script = fmt.Sprintf(`
try {
  $drv = '%s'
  $pname = '%s'
  if (-not (Get-PrinterDriver -Name $drv -ErrorAction SilentlyContinue)) {
    Add-PrinterDriver -Name $drv -ErrorAction Stop
  }
  $pn = '%s'
  $ip = '%s'
  if ($drv -eq 'Microsoft IPP Class Driver') {
    $ipp = "http://${ip}:631/ipp/print"
    try {
      Add-Printer -Name $pname -DriverName $drv -PortName $ipp -ErrorAction Stop
    } catch {
      if (-not (Get-PrinterPort -Name $pn -ErrorAction SilentlyContinue)) {
        Add-PrinterPort -Name $pn -PrinterHostAddress $ip -ErrorAction Stop
      }
      Add-Printer -Name $pname -DriverName $drv -PortName $pn -ErrorAction Stop
    }
  } else {
    if (-not (Get-PrinterPort -Name $pn -ErrorAction SilentlyContinue)) {
      Add-PrinterPort -Name $pn -PrinterHostAddress $ip -ErrorAction Stop
    }
    Add-Printer -Name $pname -DriverName $drv -PortName $pn -ErrorAction Stop
  }
  %s
  'Сетевой принтер ' + $pname + ' (' + $ip + ') установлен с драйвером ' + $drv
} catch {
  'Ошибка: ' + $_.Exception.Message
} %s`,
			escapePS(req.Driver), escapePS(req.Name), escapePS(portName), escapePS(ip),
			defCmd, cleanupCmd)

	default:
		http.Error(w, "invalid mode", http.StatusBadRequest)
		return
	}

	out, info, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("PRINTER_CONNECT_"+req.Mode, info.Name, clientIP(r), out)
	w.Header().Set("Content-Type", "application/json")
	ok := err == nil && !strings.HasPrefix(out, "Ошибка") && !strings.Contains(out, "ParserError") && !strings.Contains(out, "FullyQualifiedErrorId")
	_ = json.NewEncoder(w).Encode(map[string]any{"output": out, "ok": ok})
}


func (s *Server) handleAPIPrinterProbe(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID string `json:"id"`
		IP string `json:"ip"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ip := strings.TrimSpace(req.IP)
	if net.ParseIP(ip) == nil {
		http.Error(w, "valid ip is required", http.StatusBadRequest)
		return
	}

	script := fmt.Sprintf(`
$ip = '%s'
function Test-TcpPort([string]$h, [int]$p) {
  try {
    $c = New-Object System.Net.Sockets.TcpClient
    $ar = $c.BeginConnect($h, $p, $null, $null)
    $ok = $ar.AsyncWaitHandle.WaitOne(800, $false)
    if ($ok -and $c.Connected) { $c.EndConnect($ar); $c.Close(); return $true }
    $c.Close()
  } catch {}
  return $false
}
function Get-SnmpDescr([string]$h) {
  $oids = @(
    [byte[]](0x30,0x29,0x02,0x01,0x00,0x04,0x06,0x70,0x75,0x62,0x6c,0x69,0x63,0xa0,0x1c,0x02,0x04,0x11,0x22,0x33,0x44,0x02,0x01,0x00,0x02,0x01,0x00,0x30,0x0e,0x30,0x0c,0x06,0x08,0x2b,0x06,0x01,0x02,0x01,0x19,0x03,0x02,0x01,0x03,0x01,0x05,0x00),
    [byte[]](0x30,0x26,0x02,0x01,0x00,0x04,0x06,0x70,0x75,0x62,0x6c,0x69,0x63,0xa0,0x19,0x02,0x04,0x11,0x22,0x33,0x45,0x02,0x01,0x00,0x02,0x01,0x00,0x30,0x0b,0x30,0x09,0x06,0x05,0x2b,0x06,0x01,0x02,0x01,0x01,0x01,0x00,0x05,0x00)
  )
  $oids[0] = [byte[]](0x30,0x2c,0x02,0x01,0x00,0x04,0x06,0x70,0x75,0x62,0x6c,0x69,0x63,0xa0,0x1f,0x02,0x04,0x11,0x22,0x33,0x44,0x02,0x01,0x00,0x02,0x01,0x00,0x30,0x11,0x30,0x0f,0x06,0x0b,0x2b,0x06,0x01,0x02,0x01,0x19,0x03,0x02,0x01,0x03,0x01,0x05,0x00)
  $oids[1] = [byte[]](0x30,0x29,0x02,0x01,0x00,0x04,0x06,0x70,0x75,0x62,0x6c,0x69,0x63,0xa0,0x1c,0x02,0x04,0x11,0x22,0x33,0x45,0x02,0x01,0x00,0x02,0x01,0x00,0x30,0x0e,0x30,0x0c,0x06,0x08,0x2b,0x06,0x01,0x02,0x01,0x01,0x01,0x00,0x05,0x00)
  foreach ($pkt in $oids) {
    try {
      $u = New-Object System.Net.Sockets.UdpClient
      $u.Client.ReceiveTimeout = 800
      $ep = New-Object System.Net.IPEndPoint ([System.Net.IPAddress]::Parse($h), 161)
      [void]$u.Send($pkt, $pkt.Length, $ep)
      $rem = New-Object System.Net.IPEndPoint ([System.Net.IPAddress]::Any, 0)
      $resp = $u.Receive([ref]$rem)
      $u.Close()
      if ($resp.Length -gt 25) {
        $oidIdx = [Array]::IndexOf($resp, [byte]0x06, 20)
        if ($oidIdx -gt 0 -and $oidIdx + 2 -lt $resp.Length) {
          $valIdx = $oidIdx + 2 + $resp[$oidIdx+1]
          if ($valIdx + 2 -lt $resp.Length -and $resp[$valIdx] -eq 0x04) {
            $len = $resp[$valIdx+1]; $off = $valIdx + 2
            if ($len -eq 0x81 -and $off + 1 -lt $resp.Length) { $len = $resp[$off]; $off++ }
            if ($len -gt 2 -and $off + $len -le $resp.Length) {
              $s = ([System.Text.Encoding]::UTF8.GetString($resp, $off, $len) -replace '[^\x20-\x7E]+',' ').Trim()
              if ($s.Length -ge 3) { return $s }
            }
          }
        }
      }
    } catch {}
  }
  return ''
}
$ipp = Test-TcpPort $ip 631
$raw = Test-TcpPort $ip 9100
$model = Get-SnmpDescr $ip
if (-not $model -and (Test-TcpPort $ip 80)) {
  try {
    $wc = New-Object System.Net.WebClient
    $html = $wc.DownloadString("http://$ip/")
    if ($html -match '<title[^>]*>([^<]+)</title>') { $model = $Matches[1].Trim() }
  } catch {}
}
$drivers = @()
if (Get-Command Get-PrinterDriver -ErrorAction SilentlyContinue) {
  $drivers = @(Get-PrinterDriver | Select-Object -ExpandProperty Name | Sort-Object -Unique)
} else {
  $drivers = @(Get-WmiObject Win32_PrinterDriver | ForEach-Object { ($_.Name -split ',')[0] } | Sort-Object -Unique)
}
[PSCustomObject]@{ model=$model; ipp_open=$ipp; raw_open=$raw; drivers=$drivers } | ConvertTo-Json -Depth 3 -Compress`, escapePS(ip))

	out, _, err := s.execClientPS(req.ID, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	var probe struct {
		Model   string   `json:"model"`
		IPPOpen bool     `json:"ipp_open"`
		RAWOpen bool     `json:"raw_open"`
		Drivers []string `json:"drivers"`
	}
	if err := json.Unmarshal([]byte(out), &probe); err != nil {
		http.Error(w, "invalid probe response: "+out, http.StatusBadGateway)
		return
	}
	matched := matchPrinterDriver(probe.Model, probe.Drivers, probe.IPPOpen)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"model":          probe.Model,
		"ipp_open":       probe.IPPOpen,
		"raw_open":       probe.RAWOpen,
		"matched_driver": matched,
		"drivers":        probe.Drivers,
	})
}

func (s *Server) handleAPIPrinterDriverUpload(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 160<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := r.FormValue("id")
	model := r.FormValue("model")
	file, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	base := filepath.Base(hdr.Filename)
	ext := strings.ToLower(filepath.Ext(base))
	if ext != ".zip" && ext != ".inf" {
		http.Error(w, "only .zip or .inf driver files are supported", http.StatusBadRequest)
		return
	}

	sc, cleanup, err := s.dialSFTP(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer cleanup()

	folder := fmt.Sprintf("prndrv-%d", time.Now().UnixNano())
	sftpDir := "/C:/Windows/Temp/" + folder
	winDir := `C:\Windows\Temp\` + folder
	if err := sc.MkdirAll(sftpDir); err != nil {
		http.Error(w, "mkdir failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	sftpFile := path.Join(sftpDir, base)
	winFile := winDir + `\` + base
	dst, err := sc.Create(sftpFile)
	if err != nil {
		http.Error(w, "sftp create failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := io.Copy(dst, file); err != nil {
		_ = dst.Close()
		http.Error(w, "sftp upload failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	_ = dst.Close()

	script := fmt.Sprintf(`
$dir = '%s'
$file = '%s'
if ($file.ToLower().EndsWith('.zip')) {
  Expand-Archive -LiteralPath $file -DestinationPath $dir -Force
}
$infs = @(Get-ChildItem -LiteralPath $dir -Filter '*.inf' -Recurse -File | Select-Object -First 20)
if ($infs.Count -eq 0) {
  [PSCustomObject]@{ error='В архиве не найдены .inf файлы драйвера'; pnp=''; infs=@() } | ConvertTo-Json -Compress
  exit
}
$pnpOut = @()
$infList = @()
foreach ($inf in $infs) {
  $o = (& pnputil.exe /add-driver $inf.FullName /install 2>&1) -join "\n"
  $pnpOut += ($inf.Name + ": " + $o)
  $bytes = [System.IO.File]::ReadAllBytes($inf.FullName)
  if ($bytes.Length -gt 524288) { $bytes = $bytes[0..524287] }
  $infList += [Convert]::ToBase64String($bytes)
}
[PSCustomObject]@{ error=''; pnp=($pnpOut -join "\n---\n"); infs=$infList } | ConvertTo-Json -Depth 3 -Compress`,
		escapePS(winDir), escapePS(winFile))

	out, info, err := s.execClientPS(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	var res struct {
		Error string   `json:"error"`
		PnP   string   `json:"pnp"`
		INFs  []string `json:"infs"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		http.Error(w, "failed to parse driver upload result: "+out, http.StatusBadGateway)
		return
	}
	if res.Error != "" {
		_, _, _ = s.execClientPS(id, fmt.Sprintf(`Remove-Item -LiteralPath '%s' -Recurse -Force -ErrorAction SilentlyContinue`, escapePS(winDir)))
		http.Error(w, res.Error, http.StatusBadRequest)
		return
	}

	seen := map[string]bool{}
	var names []string
	for _, b64 := range res.INFs {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			continue
		}
		for _, n := range parseINFDrivers(decodeINFBytes(raw)) {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	recommended := matchPrinterDriver(model, names, false)
	if recommended == "" && len(names) > 0 {
		recommended = names[0]
	}

	s.registry.AddAudit("PRINTER_DRIVER_UPLOAD", info.Name, clientIP(r), fmt.Sprintf("%s (%d models)", base, len(names)))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"temp_dir":           winDir,
		"driver_names":       names,
		"recommended_driver": recommended,
		"pnputil_output":     res.PnP,
	})
}

func tokenizePrinterName(s string) []string {
	var tokens []string
	var cur strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func hasDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func matchPrinterDriver(model string, drivers []string, ippOpen bool) string {
	modelTokens := tokenizePrinterName(model)
	modelNums := make([]string, 0)
	for _, t := range modelTokens {
		if d := digitsOnly(t); len(d) >= 3 {
			modelNums = append(modelNums, d)
		}
	}

	bestDriver := ""
	bestScore := 0
	for _, d := range drivers {
		dl := strings.ToLower(d)
		if strings.Contains(dl, "print to pdf") ||
			strings.Contains(dl, "xps document writer") ||
			strings.Contains(dl, "onenote") ||
			strings.Contains(dl, "microsoft ipp class driver") ||
			dl == "fax" {
			continue
		}
		dTokens := tokenizePrinterName(d)
		if len(modelTokens) == 0 {
			continue
		}

		score := 0
		brandMatch := len(dTokens) > 0 && dTokens[0] == modelTokens[0]
		if brandMatch {
			score += 2
		}

		numMatch := false
		for _, dt := range dTokens {
			dd := digitsOnly(dt)
			for _, mn := range modelNums {
				if dd == mn || (len(dd) >= 3 && strings.Contains(mn, dd)) || (len(mn) >= 3 && strings.Contains(dd, mn)) {
					numMatch = true
					score += 10
				}
			}
			for _, mt := range modelTokens {
				if dt == mt && len(dt) >= 2 {
					score += 2
				}
			}
		}

		if numMatch && brandMatch {
			if score > bestScore {
				bestScore = score
				bestDriver = d
			}
		} else if brandMatch && strings.Contains(dl, "universal") && bestScore < 5 {
			bestScore = 5
			bestDriver = d
		}
	}

	if bestDriver != "" {
		return bestDriver
	}
	if ippOpen {
		for _, d := range drivers {
			if strings.EqualFold(d, "Microsoft IPP Class Driver") {
				return d
			}
		}
	}
	return ""
}

func decodeINFBytes(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		u16 := make([]uint16, 0, (len(b)-2)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u16 = append(u16, uint16(b[i])|uint16(b[i+1])<<8)
		}
		return string(utf16.Decode(u16))
	}
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return string(b[3:])
	}
	return string(b)
}

func stripINFComment(line string) string {
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case ';':
			if !inQuotes {
				return strings.TrimSpace(line[:i])
			}
		}
	}
	return strings.TrimSpace(line)
}

func unquoteINF(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func expandINFStrings(val string, strs map[string]string) string {
	if !strings.Contains(val, "%") {
		return unquoteINF(val)
	}
	var out strings.Builder
	for i := 0; i < len(val); i++ {
		if val[i] == '%' {
			end := strings.IndexByte(val[i+1:], '%')
			if end >= 0 {
				key := strings.ToLower(val[i+1 : i+1+end])
				if rep, ok := strs[key]; ok {
					out.WriteString(rep)
					i += end + 1
					continue
				}
			}
		}
		out.WriteByte(val[i])
	}
	return unquoteINF(out.String())
}

func parseINFDrivers(infContent string) []string {
	lines := strings.Split(strings.ReplaceAll(infContent, "\r\n", "\n"), "\n")
	strs := map[string]string{}
	curSection := ""

	for _, raw := range lines {
		line := stripINFComment(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			curSection = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if curSection == "strings" {
			if eq := strings.IndexByte(line, '='); eq > 0 {
				k := strings.ToLower(strings.TrimSpace(line[:eq]))
				v := unquoteINF(line[eq+1:])
				strs[k] = v
			}
		}
	}

	modelSections := map[string]bool{}
	curSection = ""
	for _, raw := range lines {
		line := stripINFComment(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			curSection = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if curSection == "manufacturer" {
			if eq := strings.IndexByte(line, '='); eq > 0 {
				rhs := strings.TrimSpace(line[eq+1:])
				parts := strings.Split(rhs, ",")
				base := strings.ToLower(strings.TrimSpace(parts[0]))
				if base != "" {
					modelSections[base] = true
					for _, arch := range parts[1:] {
						arch = strings.ToLower(strings.TrimSpace(arch))
						if arch != "" {
							modelSections[base+"."+arch] = true
						}
					}
				}
			}
		}
	}

	seen := map[string]bool{}
	var drivers []string
	curSection = ""
	for _, raw := range lines {
		line := stripINFComment(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			curSection = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if modelSections[curSection] {
			if eq := strings.IndexByte(line, '='); eq > 0 {
				name := expandINFStrings(strings.TrimSpace(line[:eq]), strs)
				if name != "" && !seen[name] {
					seen[name] = true
					drivers = append(drivers, name)
				}
			}
		}
	}
	return drivers
}
