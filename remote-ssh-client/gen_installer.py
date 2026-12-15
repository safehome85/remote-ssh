import base64
import subprocess

tk = subprocess.check_output(["ssh", "-o", "BatchMode=yes", "Oracle", "sudo cat /opt/support-hub/tunnel_key"])
wk = subprocess.check_output(["ssh", "-o", "BatchMode=yes", "Oracle", "sudo cat /opt/support-hub/web_ssh_key.pub"])
mk = open("/Users/m.iurev/.ssh/id_ed25519.pub", "rb").read()
auth = mk.strip() + b"\n" + wk.strip() + b"\n"

tk_b64 = base64.b64encode(tk).decode()
auth_b64 = base64.b64encode(auth).decode()

ws_proxy_ps1 = """$ErrorActionPreference = 'Stop'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 -bor 3072 } catch { [Net.ServicePointManager]::SecurityProtocol = 3072 }
$ws = New-Object System.Net.WebSockets.ClientWebSocket
$ws.Options.SetRequestHeader('Authorization', 'Bearer __ENROLL_TOKEN__')
$ct = [System.Threading.CancellationToken]::None
$ws.ConnectAsync([Uri]'wss://support.example.com/ssh-ws', $ct).GetAwaiter().GetResult()
$stdin = [Console]::OpenStandardInput()
$stdout = [Console]::OpenStandardOutput()
$inBuf = New-Object byte[] 16384
$wsBuf = New-Object byte[] 16384
$wsSeg = New-Object System.ArraySegment[byte] -ArgumentList (,$wsBuf)
$inTask = $stdin.ReadAsync($inBuf, 0, $inBuf.Length)
$wsTask = $ws.ReceiveAsync($wsSeg, $ct)
while ($ws.State -eq [System.Net.WebSockets.WebSocketState]::Open) {
  $idx = [System.Threading.Tasks.Task]::WaitAny($inTask, $wsTask)
  if ($idx -eq 0) {
    $n = $inTask.Result
    if ($n -le 0) { break }
    $sendSeg = New-Object System.ArraySegment[byte] -ArgumentList $inBuf, 0, $n
    $ws.SendAsync($sendSeg, [System.Net.WebSockets.WebSocketMessageType]::Binary, $true, $ct).GetAwaiter().GetResult()
    $inTask = $stdin.ReadAsync($inBuf, 0, $inBuf.Length)
  } else {
    $res = $wsTask.Result
    if ($res.MessageType -eq [System.Net.WebSockets.WebSocketMessageType]::Close -or $res.Count -eq 0) { break }
    $stdout.Write($wsBuf, 0, $res.Count)
    $stdout.Flush()
    $wsTask = $ws.ReceiveAsync($wsSeg, $ct)
  }
}
try { $ws.Dispose() } catch {}
"""
ws_proxy_ps1 = ws_proxy_ps1.replace("__ENROLL_TOKEN__", open(".env").read().split("HUB_ENROLL_TOKEN=")[1].splitlines()[0].strip())
ws_proxy_b64 = base64.b64encode(ws_proxy_ps1.encode("utf-8")).decode()

run_tunnel_tpl = (
    "@echo off\r\n"
    "chcp 65001 >nul\r\n"
    "powershell -NoProfile -Command \"$t=New-Object Net.Sockets.TcpClient; $a=$t.BeginConnect('ssh.support.example.com',22,$null,$null); $ok=$a.AsyncWaitHandle.WaitOne(2000,$false) -and $t.Connected; $t.Close(); exit ([int](-not $ok))\" >nul 2>&1\r\n"
    "if errorlevel 1 goto ws443\r\n"
    "\"__SSH_EXE__\" __SSH_ARGS__\r\n"
    "if not errorlevel 1 exit /b 0\r\n"
    ":ws443\r\n"
    "\"__SSH_EXE__\" -o \"ProxyCommand=powershell.exe -NoProfile -ExecutionPolicy Bypass -File __DIR__\\ws_proxy.ps1\" __SSH_ARGS__\r\n"
)
run_tunnel_b64 = base64.b64encode(run_tunnel_tpl.encode("utf-8")).decode()

cmd = """@echo off
setlocal
net session >nul 2>&1
if %errorlevel% neq 0 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
echo Installing Microsoft OpenSSH Support Client...
set "PS_FILE=%TEMP%\\support_inst.ps1"
> "%PS_FILE%" (
  echo $ErrorActionPreference = 'Stop'
  echo trap ^{ Write-Host "ERROR: $_" -ForegroundColor Red; exit 1 ^}
  echo try ^{ [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 -bor 3072 ^} catch ^{ [Net.ServicePointManager]::SecurityProtocol = 3072 ^}
  echo Write-Host '[1/5] Preparing directory and keys...'
  echo $dir = 'C:\\ProgramData\\SupportOpenSSH'
  echo New-Item -ItemType Directory -Force -Path $dir ^| Out-Null
  echo [System.IO.File]::WriteAllBytes^("$dir\\tunnel_key", [Convert]::FromBase64String^('__TK_B64__'^)^)
  echo icacls "$dir\\tunnel_key" /inheritance:r /grant '*S-1-5-32-544:F' /grant '*S-1-5-18:F' ^| Out-Null
  echo if ^(-not ^(Get-Service sshd -ErrorAction SilentlyContinue^)^) ^{
  echo   Write-Host '[2/5] Downloading OpenSSH-Win64.zip...'
  echo   $zip = "$env:TEMP\\OpenSSH-Win64.zip"
  echo   ^(New-Object System.Net.WebClient^).DownloadFile^('https://support.example.com/download/OpenSSH-Win64.zip', $zip^)
  echo   $dest = 'C:\\Program Files\\OpenSSH'
  echo   if ^(Test-Path 'C:\\Program Files\\OpenSSH-Win64'^) ^{ Remove-Item 'C:\\Program Files\\OpenSSH-Win64' -Recurse -Force ^}
  echo   Add-Type -AssemblyName System.IO.Compression.FileSystem
  echo   [System.IO.Compression.ZipFile]::ExtractToDirectory^($zip, 'C:\\Program Files'^)
  echo   if ^(Test-Path 'C:\\Program Files\\OpenSSH-Win64'^) ^{
  echo     if ^(Test-Path $dest^) ^{ Remove-Item $dest -Recurse -Force ^}
  echo     Rename-Item 'C:\\Program Files\\OpenSSH-Win64' 'OpenSSH'
  echo   ^}
  echo   Write-Host '[3/5] Installing sshd service...'
  echo   ^& "$dest\\install-sshd.ps1"
  echo   Remove-Item $zip -Force -ErrorAction SilentlyContinue
  echo ^}
  echo Write-Host '[4/5] Starting sshd and configuring firewall...'
  echo Start-Service sshd
  echo Set-Service -Name sshd -StartupType Automatic
  echo netsh advfirewall firewall add rule name='OpenSSH-Server-In-TCP' dir=in action=allow protocol=TCP localport=22 profile=any ^| Out-Null
  echo $adminAuth = 'C:\\ProgramData\\ssh\\administrators_authorized_keys'
  echo New-Item -ItemType Directory -Force -Path 'C:\\ProgramData\\ssh' ^| Out-Null
  echo [System.IO.File]::WriteAllBytes^($adminAuth, [Convert]::FromBase64String^('__AUTH_B64__'^)^)
  echo icacls $adminAuth /inheritance:r /grant '*S-1-5-32-544:F' /grant '*S-1-5-18:F' ^| Out-Null
  echo $idFile = "$dir\\client_id.txt"
  echo if ^(-not ^(Test-Path $idFile^)^) ^{ [System.IO.File]::WriteAllText^($idFile, [guid]::NewGuid^(^).ToString^('N'^).Substring^(0,16^)^) ^}
  echo $cid = ^(Get-Content $idFile -Raw^).Trim^(^)
  echo $portFile = "$dir\\port.txt"
  echo if ^(-not ^(Test-Path $portFile^)^) ^{ [System.IO.File]::WriteAllText^($portFile, ^(Get-Random -Minimum 30000 -Maximum 49999^).ToString^(^)^) ^}
  echo $port = ^(Get-Content $portFile -Raw^).Trim^(^)
  echo $hn = ^($env:COMPUTERNAME -replace '\s+', '_'^)
  echo $un = $env:USERNAME
  echo if ^($un -like '*$'^) ^{ try ^{ $cu = ^(Get-CimInstance Win32_ComputerSystem^).UserName; if ^($cu^) ^{ $un = $cu -replace '^.*\\', '' ^} ^} catch ^{^} ^}
  echo if ^(-not $un -or $un -like '*$'^) ^{ $un = 'User' ^}
  echo $sshExe = 'C:\\Windows\\System32\\OpenSSH\\ssh.exe'
  echo if ^(-not ^(Test-Path $sshExe^)^) ^{ $sshExe = 'C:\\Program Files\\OpenSSH\\ssh.exe' ^}
  echo [System.IO.File]::WriteAllBytes^("$dir\\ws_proxy.ps1", [Convert]::FromBase64String^('__WS_PROXY_B64__'^)^)
  echo $sshArgs = "-R 127.0.0.1:$port`:127.0.0.1:22 -o ServerAliveInterval=20 -o ServerAliveCountMax=3 -o ExitOnForwardFailure=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=NUL -i `"$dir\\tunnel_key`" tunnel@ssh.support.example.com `"$cid $hn $un $port`""
  echo $runTpl = [System.Text.Encoding]::UTF8.GetString^([Convert]::FromBase64String^('__RUN_TUNNEL_B64__'^)^)
  echo $runBody = $runTpl.Replace^('__SSH_EXE__', $sshExe^).Replace^('__SSH_ARGS__', $sshArgs^).Replace^('__DIR__', $dir^)
  echo [System.IO.File]::WriteAllText^("$dir\\run_tunnel.cmd", $runBody^)
  echo Write-Host '[5/5] Registering tunnel task...'
  echo try ^{
  echo   $action = New-ScheduledTaskAction -Execute "$dir\\run_tunnel.cmd"
  echo   $trig1 = New-ScheduledTaskTrigger -AtStartup
  echo   $trig2 = New-ScheduledTaskTrigger -Once -At ^(Get-Date^).AddMinutes^(1^) -RepetitionInterval ^(New-TimeSpan -Minutes 1^) -RepetitionDuration ^(New-TimeSpan -Days 3650^)
  echo   $settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ^(New-TimeSpan -Days 0^)
  echo   $principal = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
  echo   Register-ScheduledTask -TaskName 'SupportOpenSSHTunnel' -Action $action -Trigger @^($trig1,$trig2^) -Settings $settings -Principal $principal -Force ^| Out-Null
  echo   Start-ScheduledTask -TaskName 'SupportOpenSSHTunnel'
  echo ^} catch ^{
  echo   schtasks.exe /Create /TN 'SupportOpenSSHTunnel' /SC MINUTE /MO 1 /RU SYSTEM /RL HIGHEST /F /TR "`"$dir\\run_tunnel.cmd`""
  echo   if ^($LASTEXITCODE -ne 0^) ^{ throw "schtasks Create failed: $LASTEXITCODE" ^}
  echo   schtasks.exe /Run /TN 'SupportOpenSSHTunnel'
  echo ^}
)
powershell -NoProfile -ExecutionPolicy Bypass -File "%PS_FILE%"
set "RC=%errorlevel%"
del /f /q "%PS_FILE%" >nul 2>&1
if %RC% neq 0 (
  echo Installation failed with code %RC%!
  pause
  exit /b %RC%
)
echo Done! Computer is connected.
pause
"""

cmd = cmd.replace("__TK_B64__", tk_b64).replace("__AUTH_B64__", auth_b64).replace("__WS_PROXY_B64__", ws_proxy_b64).replace("__RUN_TUNNEL_B64__", run_tunnel_b64)
with open("dist/install.cmd", "wb") as f:
    f.write(cmd.replace("\n", "\r\n").encode("ascii"))
print("Generated dist/install.cmd:", len(cmd), "bytes")
