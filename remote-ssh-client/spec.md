# Спецификация: Remote SSH Client (Windows → Oracle Hub → Mac)

## 1. Цель и бизнес-логика
Обеспечить мгновенный доступ по SSH к удалённым компьютерам на Windows за NAT без ручной настройки, без AnyDesk/TeamViewer и без зависимости от Windows Update.
Конечный пользователь получает один `.exe`-файл, запускает его (тихо, без окон и уведомлений), после чего компьютер регистрируется на Oracle-сервере и доступен администратору с Mac по имени ПК.

## 2. Стек и компоненты
* **Язык:** Go (`go 1.27+`, кросс-компиляция в статические бинарники для `windows/amd64` и `linux/*`).
* **Протокол туннелирования:** WebSocket поверх TLS (`wss://support.example.com/ws`) + мультиплексирование потоков (`hashicorp/yamux`) — проходит любые корпоративные фаерволы и Cloudflare.
* **Встроенный SSH-сервер на Windows-клиенте:** `golang.org/x/crypto/ssh` + ConPTY (`cmd.exe` / `powershell.exe`), подсистема SFTP (`pkg/sftp`), проброс локальных портов (`direct-tcpip` для `ssh -L`).
* **Сервер-хаб (`YOUR_SERVER_IP`):** systemd-сервис `support-hub` за обратным прокси Caddy (`Caddyfile`, блок `support.example.com`).
* **Конфигурация и секреты:** `.env` / build-time `-ldflags` (публичный SSH-ключ администратора, общий токен подключения к хабу).

## 3. Архитектура и потоки данных
```text
[Mac: ssh -J Oracle <PC_NAME>@127.0.0.1]
        │  (SSH ProxyJump / localhost:2222 на Oracle)
        ▼
[Oracle: Caddy (443) ──► support-hub (127.0.0.1:8098 HTTP/WS + 127.0.0.1:2222 SSH-router)]
        ▲
        │  wss://support.example.com/ws (yamux stream)
        │  Header: Authorization: Bearer <ENROLL_TOKEN>, X-Client-ID, X-Hostname
[Windows PC: support-agent.exe (Windows Service / User Autostart)]
        └── Встроенный SSH-сервер (ConPTY + SFTP + port-forwarding)
```

### Поведение Windows-клиента (`support-agent.exe`)
1. **Самоустановка (тихий режим, без GUI):**
   * Проверяет права администратора.
   * **Есть права админа (или после UAC):** копирует себя в `C:\ProgramData\SupportAgent\support-agent.exe`, регистрирует и запускает службу Windows `SupportAgent` (`Automatic`, перезапуск при сбое).
   * **Нет прав админа (UAC отклонён):** копирует себя в `%LocalAppData%\SupportAgent\support-agent.exe`, добавляет в `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` и запускает в фоне.
   * Если бинарник уже запущен из целевой директории / как служба — сразу переходит к работе агента.
2. **Поддержание туннеля:**
   * Подключается к `wss://support.example.com/ws` с `ENROLL_TOKEN` и стабильным `ClientID` (на базе `MachineGuid` + `Hostname`).
   * Поднимает `yamux`-сессию поверх WebSocket, пингует соединение (keepalive) и автоматически переподключается с экспоненциальной задержкой при обрывах или смене сети.
3. **Встроенный SSH-сервер:**
   * Принимает SSH-потоки от `yamux`.
   * Авторизует **только** по зашитому публичному SSH-ключу администратора (`id_ed25519.pub`); парольная аутентификация полностью отключена.
   * Поддерживает интерактивный shell (`powershell.exe` / `cmd.exe` через ConPTY), передачу файлов по `sftp` и `direct-tcpip` (`ssh -L`).

### Поведение хаба на Oracle (`support-hub`)
1. **WebSocket-приёмник (`127.0.0.1:8098`):**
   * Проверяет `ENROLL_TOKEN`, регистрирует клиента в in-memory реестре по имени ПК / ID (при конфликте имён добавляет короткий суффикс).
2. **SSH-маршрутизатор (`127.0.0.1:2222`):**
   * Слушает только `127.0.0.1:2222` (доступен через `ssh Oracle` / `ProxyJump`).
   * При подключении `ssh -p 2222 <PC_NAME>@127.0.0.1` (или `ssh -J Oracle <PC_NAME>@127.0.0.1:2222` / алиас на Mac) прозрачно проксирует TCP-поток в `yamux`-канал нужного Windows-клиента (сам SSH-handshake и проверка ключа идут end-to-end между Mac и Windows-клиентом).
3. **CLI-команда списка клиентов (`support-list`):**
   * Локальный HTTP-эндпоинт `http://127.0.0.1:8098/clients` (JSON + читаемая таблица: `NAME | ID | IP | CONNECTED_AT | LAST_SEEN`), обёрнутый в короткую команду `support-list` на Oracle.

## 4. Безопасность
* Все секреты (токен хаба) вынесены в `.env` / systemd EnvironmentFile на Oracle и передаются при сборке клиента через `-ldflags`.
* Хаб принимает SSH-подключения **только** на `127.0.0.1:2222` (снаружи порт закрыт, доступ только через ваш `ssh Oracle` по ключу).
* Windows-клиент принимает **только** ваш приватный ключ `id_ed25519` — даже при компрометации Oracle-сервера злоумышленник не сможет авторизоваться на Windows-клиенте.
* Логирование ошибок подключения, валидация заголовков и таймауты на все сетевые операции.
