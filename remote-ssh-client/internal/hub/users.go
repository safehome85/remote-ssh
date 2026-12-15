package hub

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

type winUserActionReq struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Action   string `json:"action"`
}

type winUserPasswordReq struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type winUserCreateReq struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	FullName     string `json:"full_name"`
	IsAdmin      bool   `json:"is_admin"`
	IsRDP        bool   `json:"is_rdp"`
	NeverExpires bool   `json:"never_expires"`
}

type winUserResetPINReq struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

func validateWinUsername(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("имя пользователя не может быть пустым")
	}
	if utf8.RuneCountInString(name) > 20 {
		return fmt.Errorf("имя локального пользователя Windows не должно превышать 20 символов")
	}
	if strings.ContainsAny(name, "\\/\"[]:;|=,+*?<>@\r\n\t") {
		return fmt.Errorf("имя пользователя содержит недопустимые символы")
	}
	if strings.Trim(name, ". ") == "" {
		return fmt.Errorf("некорректное имя пользователя")
	}
	return nil
}

func isProtectedSystemAccount(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "defaultaccount", "wdagutilityaccount":
		return true
	default:
		return false
	}
}

func b64UTF8(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func (s *Server) ensureWindowsClient(id string) (ClientInfo, error) {
	_, _, info, ok := s.registry.LookupTarget(id)
	if !ok {
		return ClientInfo{}, fmt.Errorf("client %q is offline", id)
	}
	if info.Platform == "android" || info.Platform == "mikrotik" {
		return info, fmt.Errorf("управление учётными записями поддерживается только для ПК Windows")
	}
	return info, nil
}

// handleAPIUsers lists local Windows user accounts and Windows Hello NGC status.
func (s *Server) handleAPIUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	info, err := s.ensureWindowsClient(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	sshHint := escapePS(sshUserForClient(info))
	script := fmt.Sprintf(`
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'Stop'
function Get-GroupMembersBySID($sidStr) {
  $list = @()
  try {
    $sid = New-Object System.Security.Principal.SecurityIdentifier($sidStr)
    $nt = $sid.Translate([System.Security.Principal.NTAccount]).Value
    $gName = ($nt -split '\\')[-1]
    $grp = [ADSI]("WinNT://$env:COMPUTERNAME/$gName,group")
    foreach ($m in @($grp.Invoke('Members'))) {
      $mName = $m.GetType().InvokeMember('Name', 'GetProperty', $null, $m, $null)
      if ($mName) { $list += [string]$mName }
    }
  } catch {}
  return ,$list
}

$admins = Get-GroupMembersBySID 'S-1-5-32-544'
$rdpUsers = Get-GroupMembersBySID 'S-1-5-32-555'
$curSSH = $env:USERNAME
$sshHint = '%s'
$comp = [ADSI]"WinNT://$env:COMPUTERNAME"
$users = @()
foreach ($child in $comp.Children) {
  if ($child.SchemaClassName -ne 'User') { continue }
  $uName = [string]$child.Name
  $flags = [int]$child.UserFlags.Value
  $disabled = (($flags -band 2) -ne 0)
  $locked = (($flags -band 16) -ne 0)
  $neverExp = (($flags -band 65536) -ne 0)
  $pwdAge = 0
  try { $pwdAge = [int64]$child.PasswordAge.Value } catch {}
  $pwdSet = ''
  if ($pwdAge -gt 0) {
    $pwdSet = (Get-Date).AddSeconds(-$pwdAge).ToString('yyyy-MM-dd HH:mm')
  }
  $sidStr = ''
  try {
    $sb = $child.objectSid.Value
    if ($sb) { $sidStr = (New-Object System.Security.Principal.SecurityIdentifier($sb, 0)).Value }
  } catch {}
  $isSSH = ($uName -ieq $curSSH) -or ($sshHint -ne '' -and $uName -ieq $sshHint)
  $users += [PSCustomObject]@{
    name = $uName
    full_name = [string]$child.FullName
    description = [string]$child.Description
    enabled = (-not $disabled)
    locked = $locked
    never_expires = $neverExp
    password_set = $pwdSet
    is_admin = ($admins -contains $uName)
    is_rdp = ($rdpUsers -contains $uName)
    is_ssh_user = $isSSH
    sid = $sidStr
  }
}
$ngcPath = 'C:\Windows\ServiceProfiles\LocalService\AppData\Local\Microsoft\Ngc'
$hasNgc = $false
try {
  if (Test-Path $ngcPath) {
    $items = @(Get-ChildItem -Path $ngcPath -Force -ErrorAction SilentlyContinue)
    $hasNgc = ($items.Count -gt 0)
  }
} catch {}
[PSCustomObject]@{
  ssh_user = $curSSH
  has_ngc = $hasNgc
  users = @($users | Sort-Object -Property @{Expression={$_.is_admin};Descending=$true}, @{Expression={$_.enabled};Descending=$true}, name)
} | ConvertTo-Json -Depth 4 -Compress
`, sshHint)

	out, _, err := s.execClientPS(id, script)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

// handleAPIUserPassword sets, changes, or clears a local Windows user's password.
func (s *Server) handleAPIUserPassword(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req winUserPasswordReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ID == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	if err := validateWinUsername(req.Username); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := s.ensureWindowsClient(req.ID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	uName := strings.TrimSpace(req.Username)
	pwB64 := b64UTF8(req.Password)
	script := fmt.Sprintf(`
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'Stop'
$uName = '%s'
$pw = [System.Text.Encoding]::UTF8.GetString([System.Convert]::FromBase64String('%s'))
try {
  $u = [ADSI]("WinNT://$env:COMPUTERNAME/$uName,user")
  $null = $u.Name
  $u.SetPassword($pw)
  $u.SetInfo()
  if ($pw -eq '') { Write-Output 'Пароль очищен (вход без пароля)' } else { Write-Output 'Пароль успешно изменён' }
} catch {
  $msg = $_.Exception.Message
  if ($_.Exception.InnerException -and $_.Exception.InnerException.Message) {
    $msg = $_.Exception.InnerException.Message
  }
  Write-Error $msg
  exit 1
}
`, escapePS(uName), pwB64)

	out, info, err := s.execClientPS(req.ID, script)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}
	detail := uName + ": password changed"
	if req.Password == "" {
		detail = uName + ": password cleared"
	}
	s.registry.AddAudit("USER_PASSWORD", info.Name, clientIP(r), detail)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "output": strings.TrimSpace(out)})
}

// handleAPIUserResetPIN clears the Windows Hello NGC container so the PC falls back to password sign-in.
func (s *Server) handleAPIUserResetPIN(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req winUserResetPINReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ID == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	if _, err := s.ensureWindowsClient(req.ID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	script := `
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'Stop'
$ngc = 'C:\Windows\ServiceProfiles\LocalService\AppData\Local\Microsoft\Ngc'
$msgs = @()
try { $null = cmd /c "certutil -DeleteHelloContainer 2>nul" } catch {}
if (Test-Path $ngc) {
  try {
    Stop-Service -Name NgcSvc -Force -ErrorAction SilentlyContinue
    Stop-Service -Name NgcCtnrSvc -Force -ErrorAction SilentlyContinue
    & takeown.exe /f $ngc /r /d y 2>&1 | Out-Null
    & icacls.exe $ngc /grant '*S-1-5-32-544:F' /t /c /q 2>&1 | Out-Null
    Get-ChildItem -Path $ngc -Force -ErrorAction SilentlyContinue | Remove-Item -Recurse -Force -ErrorAction Stop
    $msgs += 'Контейнер Windows Hello PIN (NGC) очищен. Теперь вход доступен по паролю; при следующем входе Windows предложит задать новый PIN.'
  } catch {
    Write-Error ("Не удалось очистить NGC: " + $_.Exception.Message)
    exit 1
  }
} else {
  $msgs += 'Папка NGC не найдена (PIN-коды Windows Hello не настроены).'
}
Write-Output ([string]::Join([Environment]::NewLine, $msgs))
`
	out, info, err := s.execClientPS(req.ID, script)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}
	target := strings.TrimSpace(req.Username)
	if target == "" {
		target = "all/NGC"
	}
	s.registry.AddAudit("USER_RESET_PIN", info.Name, clientIP(r), target)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "output": strings.TrimSpace(out)})
}

// handleAPIUserCreate creates a new local Windows user account.
func (s *Server) handleAPIUserCreate(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req winUserCreateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ID == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	if err := validateWinUsername(req.Username); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := s.ensureWindowsClient(req.ID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	uName := strings.TrimSpace(req.Username)
	fullB64 := b64UTF8(strings.TrimSpace(req.FullName))
	pwB64 := b64UTF8(req.Password)
	isAdmin := "$false"
	if req.IsAdmin {
		isAdmin = "$true"
	}
	isRDP := "$false"
	if req.IsRDP {
		isRDP = "$true"
	}
	neverExp := "$false"
	if req.NeverExpires {
		neverExp = "$true"
	}

	script := fmt.Sprintf(`
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'Stop'
$uName = '%s'
$pw = [System.Text.Encoding]::UTF8.GetString([System.Convert]::FromBase64String('%s'))
$fullName = [System.Text.Encoding]::UTF8.GetString([System.Convert]::FromBase64String('%s'))
$isAdmin = %s
$isRDP = %s
$neverExp = %s

function Add-ToGroupBySID($sidStr, $user) {
  $sid = New-Object System.Security.Principal.SecurityIdentifier($sidStr)
  $nt = $sid.Translate([System.Security.Principal.NTAccount]).Value
  $gName = ($nt -split '\\')[-1]
  $grp = [ADSI]("WinNT://$env:COMPUTERNAME/$gName,group")
  $grp.Add("WinNT://$env:COMPUTERNAME/$user")
}

try {
  $comp = [ADSI]"WinNT://$env:COMPUTERNAME"
  $u = $comp.Create('User', $uName)
  $u.SetPassword($pw)
  if ($fullName -ne '') { $u.FullName = $fullName }
  $u.SetInfo()
  if ($neverExp) {
    $u = [ADSI]("WinNT://$env:COMPUTERNAME/$uName,user")
    $u.UserFlags = ([int]$u.UserFlags.Value -bor 65536)
    $u.SetInfo()
  }
  if ($isAdmin) { Add-ToGroupBySID 'S-1-5-32-544' $uName }
  if ($isRDP) { Add-ToGroupBySID 'S-1-5-32-555' $uName }
  Write-Output ("Пользователь $uName создан")
} catch {
  $msg = $_.Exception.Message
  if ($_.Exception.InnerException -and $_.Exception.InnerException.Message) {
    $msg = $_.Exception.InnerException.Message
  }
  Write-Error $msg
  exit 1
}
`, escapePS(uName), pwB64, fullB64, isAdmin, isRDP, neverExp)

	out, info, err := s.execClientPS(req.ID, script)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("USER_CREATE", info.Name, clientIP(r), fmt.Sprintf("%s (admin=%v, rdp=%v)", uName, req.IsAdmin, req.IsRDP))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "output": strings.TrimSpace(out)})
}

// handleAPIUserAction performs enable/disable/unlock/delete/group-membership actions on a local Windows user.
func (s *Server) handleAPIUserAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req winUserActionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.ID == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	if err := validateWinUsername(req.Username); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	info, err := s.ensureWindowsClient(req.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	uName := strings.TrimSpace(req.Username)
	switch req.Action {
	case "enable", "disable", "unlock", "delete", "add_admin", "remove_admin", "add_rdp", "remove_rdp":
	default:
		http.Error(w, "unsupported action", http.StatusBadRequest)
		return
	}

	if isProtectedSystemAccount(uName) && (req.Action == "delete" || req.Action == "enable") {
		http.Error(w, "системная учётная запись защищена от изменения", http.StatusBadRequest)
		return
	}

	sshHint := sshUserForClient(info)
	if (req.Action == "delete" || req.Action == "disable" || req.Action == "remove_admin") &&
		sshHint != "" && strings.EqualFold(uName, sshHint) {
		http.Error(w, fmt.Sprintf("нельзя выполнить действие над текущей SSH-учёткой (%s)", uName), http.StatusBadRequest)
		return
	}

	script := fmt.Sprintf(`
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$ErrorActionPreference = 'Stop'
$uName = '%s'
$action = '%s'
$sshHint = '%s'

function Get-GroupBySID($sidStr) {
  $sid = New-Object System.Security.Principal.SecurityIdentifier($sidStr)
  $nt = $sid.Translate([System.Security.Principal.NTAccount]).Value
  $gName = ($nt -split '\\')[-1]
  return [ADSI]("WinNT://$env:COMPUTERNAME/$gName,group")
}

function Count-EnabledAdmins($admGrp) {
  $cnt = 0
  foreach ($m in @($admGrp.Invoke('Members'))) {
    try {
      $cls = $m.GetType().InvokeMember('Class', 'GetProperty', $null, $m, $null)
      if ($cls -ne 'User') { continue }
      $fl = [int]$m.GetType().InvokeMember('UserFlags', 'GetProperty', $null, $m, $null)
      if (($fl -band 2) -eq 0) { $cnt++ }
    } catch {}
  }
  return $cnt
}

function Is-UserInGroup($grp, $user) {
  foreach ($m in @($grp.Invoke('Members'))) {
    $mName = $m.GetType().InvokeMember('Name', 'GetProperty', $null, $m, $null)
    if ($mName -ieq $user) { return $true }
  }
  return $false
}

try {
  if ($action -in @('delete','disable','remove_admin')) {
    if ($uName -ieq $env:USERNAME -or ($sshHint -ne '' -and $uName -ieq $sshHint)) {
      throw "Нельзя заблокировать, удалить или лишить прав текущую SSH-учётку ($uName)."
    }
    $admGrp = Get-GroupBySID 'S-1-5-32-544'
    $uObj = [ADSI]("WinNT://$env:COMPUTERNAME/$uName,user")
    $uEnabled = (([int]$uObj.UserFlags.Value -band 2) -eq 0)
    if ($uEnabled -and (Is-UserInGroup $admGrp $uName)) {
      if ((Count-EnabledAdmins $admGrp) -le 1) {
        throw "Нельзя удалить/отключить/разжаловать последнего активного администратора ($uName)."
      }
    }
  }

  $comp = [ADSI]"WinNT://$env:COMPUTERNAME"
  $u = [ADSI]("WinNT://$env:COMPUTERNAME/$uName,user")
  $null = $u.Name

  switch ($action) {
    'enable' {
      $u.UserFlags = ([int]$u.UserFlags.Value -band (-bnot 2))
      $u.SetInfo()
      Write-Output "Учётка $uName включена"
    }
    'disable' {
      $u.UserFlags = ([int]$u.UserFlags.Value -bor 2)
      $u.SetInfo()
      Write-Output "Учётка $uName отключена"
    }
    'unlock' {
      $u.UserFlags = ([int]$u.UserFlags.Value -band (-bnot 16))
      $u.SetInfo()
      Write-Output "Учётка $uName разблокирована"
    }
    'delete' {
      $comp.Delete('User', $uName)
      Write-Output "Учётка $uName удалена (папка профиля сохранена)"
    }
    'add_admin' {
      $admGrp = Get-GroupBySID 'S-1-5-32-544'
      if (-not (Is-UserInGroup $admGrp $uName)) { $admGrp.Add("WinNT://$env:COMPUTERNAME/$uName") }
      Write-Output "Пользователю $uName выданы права Администратора"
    }
    'remove_admin' {
      $admGrp = Get-GroupBySID 'S-1-5-32-544'
      if (Is-UserInGroup $admGrp $uName) { $admGrp.Remove("WinNT://$env:COMPUTERNAME/$uName") }
      Write-Output "У пользователя $uName сняты права Администратора"
    }
    'add_rdp' {
      $rdpGrp = Get-GroupBySID 'S-1-5-32-555'
      if (-not (Is-UserInGroup $rdpGrp $uName)) { $rdpGrp.Add("WinNT://$env:COMPUTERNAME/$uName") }
      Write-Output "Пользователю $uName разрешён доступ по RDP"
    }
    'remove_rdp' {
      $rdpGrp = Get-GroupBySID 'S-1-5-32-555'
      if (Is-UserInGroup $rdpGrp $uName) { $rdpGrp.Remove("WinNT://$env:COMPUTERNAME/$uName") }
      Write-Output "У пользователя $uName отозван доступ по RDP"
    }
  }
} catch {
  $msg = $_.Exception.Message
  if ($_.Exception.InnerException -and $_.Exception.InnerException.Message) {
    $msg = $_.Exception.InnerException.Message
  }
  Write-Error $msg
  exit 1
}
`, escapePS(uName), req.Action, escapePS(sshHint))

	out, _, err := s.execClientPS(req.ID, script)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("USER_"+strings.ToUpper(req.Action), info.Name, clientIP(r), uName)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "output": strings.TrimSpace(out)})
}
