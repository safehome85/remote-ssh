package hub

const adminDashboardHTML = `<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1">
  <title>Support Hub — Панель управления</title>
  <link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/xterm@5.3.0/css/xterm.css">
  <style>
    :root{--bg:#0f172a;--card:#1e293b;--card2:#0b1220;--border:#334155;--text:#e2e8f0;--muted:#94a3b8;--accent:#3b82f6;--ok:#10b981;--danger:#ef4444}
    *{box-sizing:border-box}
    body{font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;background:var(--bg);color:var(--text);margin:0;padding:20px;-webkit-font-smoothing:antialiased}
    .wrap{max-width:1360px;margin:0 auto}
    .top{display:flex;flex-wrap:wrap;gap:12px;justify-content:space-between;align-items:center;margin-bottom:16px}
    h1{margin:0;font-size:22px;letter-spacing:-0.01em}
    h3,h4{margin:0}
    .sub{color:var(--muted);font-size:13px;margin-top:4px;line-height:1.5}
    .tabs{display:flex;gap:8px;flex-wrap:wrap}
    .tab{background:var(--card);border:1px solid var(--border);color:var(--text);padding:8px 14px;border-radius:8px;cursor:pointer;font-size:13px;font-weight:600;white-space:nowrap;transition:background .15s,border-color .15s}
    .tab:hover{border-color:#475569;background:#263349}
    .tab.active{background:var(--accent);border-color:var(--accent);color:#fff}
    .toolbar{display:flex;flex-wrap:wrap;gap:8px;margin-bottom:14px;align-items:center}
    input[type=text],select,textarea,.inp{background:var(--card2);border:1px solid var(--border);color:var(--text);padding:8px 11px;border-radius:8px;font-size:13px;outline:none;transition:border-color .15s}
    input[type=text]:focus,select:focus,textarea:focus,.inp:focus{border-color:var(--accent)}
    input[type=text]{min-width:220px}
    .pill{background:var(--card);border:1px solid var(--border);color:var(--muted);padding:6px 12px;border-radius:999px;cursor:pointer;font-size:12px;font-weight:600;white-space:nowrap}
    .pill.active{background:#1d4ed8;border-color:#2563eb;color:#fff}
    .table-scroll{overflow-x:auto;-webkit-overflow-scrolling:touch;border-radius:12px;border:1px solid var(--border)}
    table{width:100%;border-collapse:collapse;background:var(--card);border-radius:12px;overflow:visible}
    .fit-table{width:100%;table-layout:fixed}
    .fit-table th,.fit-table td{overflow-wrap:anywhere;word-break:break-word}
    th,td{padding:10px 11px;text-align:left;border-bottom:1px solid var(--border);font-size:13px;vertical-align:middle}
    th{background:var(--card2);color:var(--muted);font-weight:600;font-size:12px}
    code{overflow-wrap:anywhere;word-break:break-word}
    .grp-row{background:#131c31;cursor:pointer;user-select:none}
    .grp-row td{padding:10px 12px;font-weight:600;border-bottom:1px solid var(--border)}
    .grp-head{display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap}
    .grp-cnt{font-size:12px;color:var(--muted);font-weight:500;margin-left:8px}
    .badge{display:inline-flex;align-items:center;gap:6px;font-weight:600;font-size:12px;padding:2px 8px;border-radius:999px;background:rgba(148,163,184,.12)}
    .badge.on{color:#4ade80;background:rgba(34,197,94,.12)}.badge.off{color:#f87171;background:rgba(239,68,68,.12)}
    .dot{width:9px;height:9px;border-radius:50%;display:inline-block}
    .dot.green{background:#22c55e;box-shadow:0 0 8px #22c55e}
    .dot.red{background:#ef4444;box-shadow:0 0 6px rgba(239,68,68,.5)}
    .warn-pill{display:inline-block;padding:2px 7px;border-radius:999px;font-size:11px;font-weight:600;margin-top:3px;margin-right:4px}
    .warn-yellow{background:rgba(234,179,8,.18);color:#fde047;border:1px solid rgba(234,179,8,.35)}
    .warn-red{background:rgba(239,68,68,.2);color:#fca5a5;border:1px solid rgba(239,68,68,.4)}
    .btn{background:#334155;border:none;color:var(--text);padding:6px 10px;border-radius:6px;cursor:pointer;font-size:12px;margin:2px 3px 2px 0;white-space:nowrap;text-decoration:none;display:inline-flex;align-items:center;gap:4px;transition:background .15s}
    .btn:hover{background:#475569}
    .btn.primary{background:#2563eb;color:#fff}.btn.primary:hover{background:#1d4ed8}
    .btn.ok{background:#15803d;color:#fff}.btn.ok:hover{background:#166534}
    .btn.danger{background:#7f1d1d;color:#fecaca}.btn.danger:hover{background:#991b1b}
    .star{cursor:pointer;font-size:17px;color:#475569;user-select:none}
    .star.on{color:#facc15}
    .note-box{cursor:pointer;color:var(--muted);font-size:12px;border-bottom:1px dashed #475569}
    .meta{color:var(--muted);font-size:12px}
    .actions-cell{display:flex;flex-wrap:wrap;align-items:center;gap:3px}
    .menu-wrap{position:relative;display:inline-block}
    .dots-btn{background:#334155;border:none;color:var(--text);width:28px;height:28px;border-radius:6px;cursor:pointer;font-size:16px;line-height:1;display:inline-flex;align-items:center;justify-content:center}
    .dots-btn:hover{background:#475569}
    .menu-pop{position:absolute;right:0;top:32px;background:var(--card2);border:1px solid var(--border);border-radius:8px;min-width:170px;z-index:40;box-shadow:0 10px 25px rgba(0,0,0,.5);padding:4px;display:none}
    .menu-pop.open{display:block}
    .menu-item{display:block;width:100%;text-align:left;background:none;border:none;color:var(--text);padding:8px 10px;border-radius:6px;cursor:pointer;font-size:13px}
    .menu-item:hover{background:var(--card)}
    .menu-item.danger{color:#fca5a5}
    .menu-item.danger:hover{background:#7f1d1d}
    .modal-bg{position:fixed;inset:0;background:rgba(0,0,0,.76);backdrop-filter:blur(2px);display:none;align-items:center;justify-content:center;z-index:50;padding:14px}
    .modal{background:var(--card);border:1px solid var(--border);border-radius:14px;width:100%;max-width:1040px;max-height:92vh;padding:16px;display:flex;flex-direction:column;gap:12px;overflow:hidden;box-shadow:0 20px 50px rgba(0,0,0,.55)}
    .modal-body{overflow-y:auto;overflow-x:hidden;flex:1}
    .modal-head{display:flex;justify-content:space-between;align-items:center;gap:10px}
    #term-box{height:440px;background:#000;border-radius:8px;padding:6px;overflow:hidden}
    #vnc-screen{position:relative;height:560px;background:#000;border-radius:8px;overflow:hidden;touch-action:none}
    #vnc-touch-layer{position:absolute;inset:0;z-index:5;touch-action:none;display:none}
    #vnc-cursor{position:absolute;width:22px;height:22px;pointer-events:none;z-index:10;display:none;transform:translate(-2px,-2px);filter:drop-shadow(0 1px 2px rgba(0,0,0,.9))}
    .vnc-modal-fs{max-width:100vw!important;width:100vw!important;height:100dvh!important;max-height:100dvh!important;border-radius:0!important;padding:8px!important;margin:0!important}
    .vnc-modal-fs #vnc-screen{flex:1!important;height:auto!important}
    .vnc-bar{display:flex;flex-wrap:wrap;gap:6px;align-items:center}
    .vnc-kb-bar{display:flex;flex-direction:column;gap:6px;background:var(--card2);border:1px solid var(--border);border-radius:8px;padding:8px}
    pre{background:var(--card2);border:1px solid var(--border);border-radius:8px;padding:10px;font-size:12px;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;margin:0}
    .grid2{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:10px;margin-bottom:12px}
    .kv{background:var(--card2);padding:10px;border-radius:8px;border:1px solid var(--border)}
    .kv b{display:block;font-size:11px;color:var(--muted);margin-bottom:3px}
    .hidden{display:none}

    @media (max-width: 768px) {
      body{padding:10px}
      h1{font-size:18px}
      .top{gap:10px;margin-bottom:12px}
      .tabs{flex-wrap:nowrap;overflow-x:auto;-webkit-overflow-scrolling:touch;scrollbar-width:none;padding-bottom:2px;max-width:100%}
      .tabs::-webkit-scrollbar{display:none}
      .toolbar{gap:6px}
      input[type=text],select,.inp{min-width:0;width:100%;font-size:14px}
      .btn,.pill,.tab{padding:8px 11px;font-size:13px;min-height:36px}
      .table-scroll{border:none}
      .clients-table thead,.resp-table thead{display:none}
      .clients-table, .clients-table tbody, .clients-table tr.pc-row, .clients-table td,
      .resp-table, .resp-table tbody, .resp-table tr, .resp-table td{display:block;width:100%!important}
      .clients-table tr.pc-row,.resp-table tbody tr{background:var(--card2);border:1px solid var(--border);border-radius:10px;margin-bottom:8px;padding:10px}
      .clients-table tr.pc-row td,.resp-table td{border:none;padding:3px 0;font-size:13px}
      .resp-table td[data-label]{display:flex;justify-content:space-between;align-items:flex-start;gap:10px;text-align:right}
      .resp-table td[data-label]::before{content:attr(data-label);color:var(--muted);font-size:11px;font-weight:600;text-align:left;flex-shrink:0}
      .clients-table tr.grp-row{display:block;border-radius:10px;margin:10px 0 6px}
      .clients-table tr.grp-row td{display:block;border:none}
      .modal-bg{padding:4px}
      .modal{max-width:100vw!important;width:100%!important;max-height:96dvh;padding:12px;border-radius:12px}
      #term-box,#vnc-screen{height:55vh}
    }
  </style>
</head>
<body>
<div class="wrap">
  <div class="top">
    <div>
      <h1 id="title">Компьютеры</h1>
      <div class="sub">Живое обновление каждые 5 сек · <a href="/" style="color:#60a5fa">Страница скачивания</a> · <a href="/download/support-agent.apk" style="color:#60a5fa">📱 Скачать Android APK</a> · <a href="#" onclick="openMikroTikModal();return false" style="color:#34d399">📡 + MikroTik (.rsc)</a></div>
    </div>
    <div class="tabs">
      <button class="tab active" onclick="switchTab('clients',this)">Компьютеры</button>
      <button class="tab" onclick="switchTab('netmap',this)">🗺 Карта сети</button>
      <button class="tab" onclick="switchTab('wifi',this)">📶 Wi-Fi</button>
      <button class="tab" onclick="switchTab('audit',this)">Аудит</button>
      <button class="tab" onclick="openCLIModal()" title="Настроить CLI / SSH доступ с Mac или Windows (Antigravity CLI)">🔑 CLI / SSH-доступ</button>
      <button class="tab" onclick="openModal('help-modal')" title="Подробная инструкция по работе с дашбордом">❓ Справка</button>
    </div>
  </div>

  <div id="tab-clients">
    <div class="toolbar">
      <input type="text" id="search" placeholder="Поиск по имени, группе, заметке, IP..." oninput="renderClients()">
      <button class="pill active" onclick="setFilter('all',this)">Все</button>
      <button class="pill" onclick="setFilter('online',this)">Онлайн</button>
      <button class="pill" onclick="setFilter('offline',this)">Офлайн</button>
      <button class="pill" onclick="setFilter('important',this)">★ Важные</button>
      <button class="pill" onclick="setFilter('issues',this)">⚠ Проблемы</button>
      <button class="btn" onclick="loadClients()">Обновить</button>
      <button class="btn primary hidden" id="bulk-btn" onclick="openBulkModal()">Массовая команда (<span id="sel-cnt">0</span>)</button>
    </div>
    <table class="clients-table">
      <thead>
        <tr>
          <th><input type="checkbox" id="sel-all" onclick="toggleSelectAll(this)"></th>
          <th></th><th>Статус</th><th>Имя ПК / Заметка</th><th>Юзер / IP</th><th>Телеметрия</th><th>Время</th><th>Действия</th>
        </tr>
      </thead>
      <tbody id="clients-body"></tbody>
    </table>
  </div>

  <div id="tab-wifi" class="hidden">
    <div class="toolbar">
      <input type="text" id="wifi-search" placeholder="Поиск по SSID или устройству..." oninput="renderWifi()">
      <button class="btn" onclick="loadWifi()">Обновить</button>
    </div>
    <div class="table-scroll">
      <table class="fit-table resp-table">
        <thead><tr><th>SSID</th><th>Пароль</th><th>Устройства</th><th>Обновлено</th><th></th></tr></thead>
        <tbody id="wifi-body"></tbody>
      </table>
    </div>
  </div>

  <div id="tab-netmap" class="hidden">
    <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin-bottom:10px">
      <select id="netmap-group" class="inp" style="min-width:200px" onchange="loadNetMap(false)"><option value="">Все компании / группы</option></select>
      <button class="btn primary" onclick="loadNetMap(false)">🔄 Обновить схему</button>
      <button class="btn ok" onclick="loadNetMap(true)">🔍 Сканировать ЛВС (ARP / DHCP)</button>
      <span id="netmap-status" class="meta"></span>
    </div>
    <div id="netmap-svg-box" style="background:#0b1220;border:1px solid var(--border);border-radius:10px;padding:12px;overflow:auto;margin-bottom:12px"></div>
    <div id="netmap-lan-box"></div>
  </div>

  <div id="tab-audit" class="hidden">
    <div class="table-scroll">
      <table class="fit-table resp-table">
        <thead><tr><th>Время</th><th>Событие</th><th>Объект</th><th>IP</th><th>Детали</th></tr></thead>
        <tbody id="audit-body"></tbody>
      </table>
    </div>
  </div>
</div>

<!-- Web Terminal Modal -->
<div class="modal-bg" id="term-modal">
  <div class="modal">
    <div class="modal-head">
      <strong id="term-title">Веб-терминал</strong>
      <button class="btn danger" onclick="closeTerm()">Закрыть</button>
    </div>
    <div id="term-box"></div>
  </div>
</div>

<!-- File Manager Modal -->
<div class="modal-bg" id="files-modal">
  <div class="modal">
    <div class="modal-head">
      <strong id="files-title">Файлы</strong>
      <button class="btn danger" onclick="closeModal('files-modal')">Закрыть</button>
    </div>
    <div class="toolbar" style="margin:0">
      <input type="text" id="files-path" style="flex:1" value="C:/" onkeydown="if(event.key==='Enter')loadFiles()">
      <button class="btn" onclick="filesUp()">⬆ Вверх</button>
      <button class="btn primary" onclick="loadFiles()">Открыть</button>
      <label class="btn ok" style="margin:0">Загрузить<input type="file" id="file-upload" hidden onchange="uploadFile(this)"></label>
    </div>
    <div class="modal-body table-scroll">
      <table>
        <thead><tr><th>Имя</th><th>Размер</th><th>Изменён</th><th>Действия</th></tr></thead>
        <tbody id="files-body"></tbody>
      </table>
    </div>
  </div>
</div>

<!-- Device Console Modal -->
<div class="modal-bg" id="dev-modal">
  <div class="modal">
    <div class="modal-head">
      <strong id="dev-title">Управление ПК</strong>
      <button class="btn danger" onclick="closeModal('dev-modal')">Закрыть</button>
    </div>
    <div class="tabs">
      <button class="tab active" onclick="switchDevTab('actions',this)">Действия</button>
      <button class="tab" onclick="switchDevTab('inv',this)">Железо и ПО</button>
      <button class="tab" onclick="switchDevTab('net',this)">Сеть</button>
      <button class="tab" onclick="switchDevTab('svc',this)">Службы</button>
      <button class="tab" onclick="switchDevTab('proc',this)">Процессы</button>
      <button class="tab" onclick="switchDevTab('startup',this)">🚀 Автозагрузка и Задачи</button>
      <button class="tab" onclick="switchDevTab('prn',this)">Принтеры</button>
      <button class="tab" onclick="switchDevTab('users',this)">👤 Учётки</button>
      <button class="tab" onclick="switchDevTab('lan',this)">ЛВС / DHCP</button>
      <button class="tab" onclick="switchDevTab('pivot',this)">LAN Pivot</button>
      <button class="tab" onclick="switchDevTab('events',this)">Журнал</button>
      <button class="tab" onclick="switchDevTab('charts',this)">Графики 24ч</button>
    </div>
    <div class="modal-body" id="dev-body"></div>
  </div>
</div>

<!-- Web VNC Modal -->
<div class="modal-bg" id="vnc-modal">
  <div class="modal" id="vnc-modal-box" style="max-width:1180px">
    <div class="modal-head" style="flex-wrap:wrap">
      <strong id="vnc-title">Экран (noVNC)</strong>
      <div class="vnc-bar">
        <button class="btn" id="vnc-qual-btn" title="Качество картинки / скорость при слабом интернете" onclick="toggleVNCQuality()">⚡ Быстро</button>
        <button class="btn" id="vnc-mode-btn" title="Режим мыши: Тачпад (как в AnyDesk) или Прямое касание" onclick="toggleVNCTouchMode()">🖱 Тачпад</button>
        <button class="btn" title="Нажать правую кнопку мыши" onclick="sendVNCRightClick()">🖱 ПКМ</button>
        <button class="btn" id="vnc-drag-btn" title="Зажать или отпустить левую кнопку мыши для перетаскивания" onclick="toggleVNCDrag()">✋ Тянуть</button>
        <button class="btn" id="vnc-kb-btn" title="Показать или скрыть мобильную клавиатуру" onclick="toggleVNCKeyboard()">⌨ Клава</button>
        <button class="btn primary" id="vnc-fs-btn" title="Развернуть на весь экран или выйти" onclick="toggleVNCFullscreen()">⛶ Весь экран</button>
        <button class="btn danger" title="Закрыть удалённый экран" onclick="closeVNC()">✕ Закрыть</button>
      </div>
    </div>
    <div id="vnc-setup" class="hidden"></div>
    <div id="vnc-kb-bar" class="vnc-kb-bar hidden">
      <div class="vnc-bar">
        <button class="btn" onclick="sendSpecialKey(0xFF1B)">Esc</button>
        <button class="btn" onclick="sendSpecialKey(0xFF09)">Tab</button>
        <button class="btn" onclick="sendSpecialKey(0xFF0D)">Enter</button>
        <button class="btn" onclick="sendSpecialKey(0xFF08)">⌫ Bksp</button>
        <button class="btn" onclick="sendSpecialKey(0xFFEB)">Win</button>
        <button class="btn" onclick="sendCombo(0xFFE3,0x0063)">Ctrl+C</button>
        <button class="btn" onclick="sendCombo(0xFFE3,0x0076)">Ctrl+V</button>
        <button class="btn danger" onclick="if(vncRFB)vncRFB.sendCtrlAltDel()">Ctrl+Alt+Del</button>
        <button class="btn" onclick="toggleVNCKeyboard()">✕ Скрыть</button>
      </div>
      <input type="text" id="vnc-kb-input" placeholder="Печатайте здесь (RU/EN)..." autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" style="width:100%">
    </div>
    <div id="vnc-screen">
      <div id="vnc-touch-layer"></div>
      <svg id="vnc-cursor" viewBox="0 0 24 24"><path d="M4 2l15 10-7 2-3 7z" fill="#fff" stroke="#000" stroke-width="2" stroke-linejoin="round"/></svg>
    </div>
  </div>
</div>

<!-- Bulk Exec Modal -->
<div class="modal-bg" id="bulk-modal">
  <div class="modal">
    <div class="modal-head">
      <strong>Массовое выполнение PowerShell + Шаблоны</strong>
      <button class="btn danger" onclick="closeModal('bulk-modal')">Закрыть</button>
    </div>
    <div id="snippets-bar" class="toolbar" style="margin:0"></div>
    <textarea id="bulk-cmd" rows="3" placeholder="Например: hostname; (Get-Service AnyDesk).Status"></textarea>
    <div class="toolbar" style="margin:0">
      <button class="btn primary" onclick="runBulk()">Выполнить на выбранных</button>
      <button class="btn" onclick="saveSnippet()">Сохранить в библиотеку</button>
      <input type="file" id="bulk-apk-file" accept=".apk" style="max-width:220px">
      <button class="btn ok" onclick="runBulkAPK()">📱 Установить APK на выбранные Android</button>
      <button class="btn primary" onclick="runBulkUpdateAndroidAgent()">🔄 Обновить агент с сервера</button>
    </div>
    <div class="modal-body" id="bulk-out"></div>
  </div>
</div>

<script src="https://cdn.jsdelivr.net/npm/xterm@5.3.0/lib/xterm.js"></script>
<script src="https://cdn.jsdelivr.net/npm/xterm-addon-fit@0.8.0/lib/xterm-addon-fit.js"></script>
<!-- Help Modal -->
<div class="modal-bg" id="help-modal">
  <div class="modal" style="max-width:900px">
    <div class="modal-head">
      <strong>❓ Справка по работе с дашбордом</strong>
      <button class="btn danger" onclick="closeModal('help-modal')">✕ Закрыть</button>
    </div>
    <div class="modal-body" style="line-height:1.55;font-size:13.5px">
      <div class="kv" style="margin-bottom:10px">
        <b>1. Что это за система</b>
        <div class="meta" style="color:var(--text);margin-top:4px">
          Дашборд позволяет удалённо обслуживать компьютеры на Windows без «белого» IP на стороне клиента и без настройки роутеров. Агент сам держит защищённый туннель к серверу, а вы работаете прямо из браузера (с ПК или телефона) или через консоль.
        </div>
      </div>

      <div class="kv" style="margin-bottom:10px">
        <b>2. Главный список («Компьютеры»)</b>
        <ul style="margin:6px 0 0 18px;padding:0">
          <li><b>Статус и группы:</b> зелёный индикатор — ПК в сети. Компьютеры с одинаковым внешним IP-адресом (из одного офиса) объединяются в группу автоматически. Группу можно переименовать, а любой ПК — перенести в другую группу через меню <code>⋯</code>.</li>
          <li><b>★ Важные:</b> нажмите на звёздочку слева от ПК, чтобы отметить важный сервер или компьютер. Если он пропадёт из сети дольше чем на 2 минуты, в Telegram придёт уведомление.</li>
          <li><b>Заметки и поиск:</b> нажмите на текст заметки под именем ПК, чтобы подписать его (например, «Бухгалтерия»). Поиск сверху ищет сразу по имени, группе, заметке и IP.</li>
          <li><b>Фильтры:</b> <code>Онлайн</code>, <code>Офлайн</code>, <code>★ Важные</code> и <code>⚠ Проблемы</code> (показывает ПК с высокой нагрузкой CPU, RAM или заполненным диском).</li>
          <li><b>Массовая команда:</b> отметьте галочками несколько ПК и нажмите синюю кнопку сверху — можно выполнить одну PowerShell-команду сразу на всех выбранных компьютерах.</li>
        </ul>
      </div>

      <div class="kv" style="margin-bottom:10px">
        <b>3. Кнопки управления компьютером</b>
        <ul style="margin:6px 0 0 18px;padding:0">
          <li><code>&gt;_ Терминал</code> — открывает полноценную командную строку PowerShell прямо в браузере.</li>
          <li><code>🖥 Экран</code> — удалённый рабочий стол (noVNC). Если VNC ещё не установлен на ПК, система предложит установить его в 1 клик. С телефона удобно использовать кнопки <code>🖱 Тачпад</code>, <code>✋ Тянуть</code>, <code>⌨ Клава</code> и <code>⚡ Быстро</code> (экономия трафика).</li>
          <li><code>⚙ Панель ПК</code> — основной центр диагностики и настройки (подробнее ниже).</li>
          <li><code>📁 Файлы</code> (и меню <code>⋯</code>) — просмотр дисков, скачивание и загрузка файлов на ПК, смена группы, блокировка или удаление.</li>
        </ul>
      </div>

      <div class="kv" style="margin-bottom:10px">
        <b>4. Что находится внутри «⚙ Панель ПК»</b>
        <ul style="margin:6px 0 0 18px;padding:0">
          <li><b>Действия:</b> быстрые операции в 1 клик — узнать AnyDesk ID, перезапустить службу печати (Spooler), очистить папки Temp, перезагрузить ПК.</li>
          <li><b>Железо и ПО:</b> модель процессора, объём ОЗУ, свободное место на дисках, сетевые адреса и список установленных программ.</li>
          <li><b>Службы и Процессы:</b> запуск/остановка/перезапуск служб Windows и принудительное завершение зависших программ.</li>
          <li><b>Принтеры:</b> управление установленными принтерами (тестовая страница, очистка очереди, общий доступ) и два мастера подключения:
            <br>• <i>Общий принтер с соседнего ПК</i> — выбираете онлайн-ПК из той же группы, система находит его расшаренные принтеры и подключает в 1 клик.
            <br>• <i>Сетевой принтер по IP (TCP/IP)</i> — автоматически опрашивает принтер по сети и подбирает установленный или встроенный IPP-драйвер; если драйвера нет, позволяет загрузить <code>.zip</code> или <code>.inf</code> пакет напрямую на ПК.</li>
          <li><b>ЛВС / DHCP:</b> сканирует локальную сеть вокруг этого ПК — показывает найденные устройства (принтеры, роутеры, камеры), их имена, производителей, MAC, открытые порты и DHCP-серверы.</li>
          <li><b>LAN Pivot:</b> открывает веб-интерфейс любого устройства из локальной сети клиента (например, настройки роутера или принтера) прямо у вас в браузере.</li>
          <li><b>Журнал и Графики 24ч:</b> последние ошибки из журнала Windows и графики нагрузки процессора, памяти, диска и пинга за сутки.</li>
        </ul>
      </div>

      <div class="kv">
        <b>5. Подключение нового ПК и доступ с Mac / Windows (CLI / SSH)</b>
        <ul style="margin:6px 0 0 18px;padding:0">
          <li><b>Добавить новый Windows ПК:</b> перейдите по ссылке <b>«Страница скачивания»</b> в шапке, скачайте файл <code>install.cmd</code> и запустите его на нужном ПК от имени администратора (ничего распаковывать не нужно).</li>
          <li><b>Добавить Android-устройство (приставка, киоск, ТСД):</b> подключите устройство по ADB и выполните на Mac/Linux: <code>curl -fsSL https://support.example.com/download/setup-android.sh | bash</code> (или скачайте <a href="/download/setup-android.cmd" style="color:#60a5fa">setup-android.cmd</a> для Windows и <a href="/download/support-agent.apk" style="color:#60a5fa">support-agent.apk</a>). Скрипт сам установит APK и выдаст все права для работы без участия человека.</li>
          <li><b>Аудит:</b> вкладка <code>Аудит</code> сверху хранит историю входов, подключений и выполненных команд.</li>
          <li><b>🔑 CLI / SSH-доступ и AI-агенты (MCP):</b> позволяет подключаться к любому ПК из дашборда с вашего Mac или другого Windows — как вручную из терминала (<code>support-ctl ssh ИМЯ_ПК</code>, <code>support-ctl exec</code>), так и <b>нативно через AI-агентов (Antigravity, Claude Code, OpenCode, Hermes)</b>. Создайте токен в этом окне и выполните одну команду установки: она автоматически пропишет MCP-сервер во все найденные AI-агенты. После этого достаточно просто написать агенту: <i>«подключись к DESKTOP-4DOACTB и проверь принтеры / диски / службы»</i>.</li>
        </ul>
      </div>
    </div>
  </div>
</div>

<!-- CLI / SSH Modal -->
<div class="modal-bg" id="cli-modal">
  <div class="modal" style="max-width:860px">
    <div class="modal-head">
      <strong>🔑 CLI / SSH-доступ (Mac и Windows / Antigravity CLI)</strong>
      <button class="btn danger" onclick="closeModal('cli-modal')">✕ Закрыть</button>
    </div>
    <div class="modal-body">
      <div class="toolbar" style="margin-top:0">
        <input type="text" id="cli-tok-name" placeholder="Имя управляющего ПК (например MacBook или Win-Antigravity)" style="flex:1">
        <button class="btn ok" onclick="createCLIToken()">+ Создать токен</button>
      </div>
      <div id="cli-new-box" class="hidden" style="margin-bottom:14px;padding:10px;border:1px solid #334155;border-radius:8px;background:rgba(15,23,42,.55)"></div>
      <div style="margin-bottom:8px"><strong>Активные токены</strong></div>
      <div class="table-scroll">
        <table><thead><tr><th>Устройство</th><th>Создан</th><th>Последнее использование</th><th>Действия</th></tr></thead><tbody id="cli-tok-body"></tbody></table>
      </div>
      <div class="meta" style="margin-top:12px">
        <b>Основные команды:</b> <code>support-ctl ls</code> · <code>support-ctl ssh DESKTOP-4DOACTB</code> · <code>support-ctl exec DESKTOP-4DOACTB "ipconfig"</code> · <code>support-ctl install-mcp</code> (подключает MCP для Antigravity, Claude Code, OpenCode, Hermes)
      </div>
    </div>
  </div>
</div>

<!-- Android Screen Modal -->
<div class="modal-bg" id="andr-screen-modal">
  <div class="modal" style="max-width:1020px">
    <div class="modal-head" style="flex-wrap:wrap">
      <strong id="andr-scr-title">Экран Android</strong>
      <div class="vnc-bar">
        <select id="andr-qual" onchange="andrSetQual()" style="padding:4px 6px;font-size:12px">
          <option value="5,40">⚡ Быстро (5 FPS)</option>
          <option value="7,55" selected>⚖ Средне (7 FPS)</option>
          <option value="12,80">✨ Чётко (12 FPS)</option>
        </select>
        <button class="btn" onclick="andrRotate()" title="Повернуть изображение на 90°">⟳ Повернуть</button>
        <button class="btn" onclick="andrKey('back')">◀ Назад</button>
        <button class="btn" onclick="andrKey('home')">⌂ Домой</button>
        <button class="btn" onclick="andrKey('recents')">▢ Недавние</button>
        <button class="btn" onclick="andrKey('dpad_up')">▲</button>
        <button class="btn" onclick="andrKey('dpad_down')">▼</button>
        <button class="btn" onclick="andrKey('dpad_left')">◀</button>
        <button class="btn" onclick="andrKey('dpad_right')">▶</button>
        <button class="btn primary" onclick="andrKey('dpad_center')">OK</button>
        <button class="btn" onclick="andrKey('menu')" title="Меню ТВ">☰</button>
        <button class="btn" onclick="andrKey('play_pause')" title="Play / Pause">⏯</button>
        <button class="btn" onclick="andrDevAct('vol_up')" title="Громкость +">🔊+</button>
        <button class="btn" onclick="andrDevAct('vol_down')" title="Громкость -">🔉-</button>
        <button class="btn" onclick="andrDevAct('mute')" title="Выкл/вкл звук">🔇</button>
        <button class="btn" id="andr-mode-btn" onclick="toggleAndrTouchMode()" title="Переключить режим: Прямой тап или Тачпад с курсором как в AnyDesk">🖱 Прямой тап</button>
        <button class="btn" onclick="toggleAndrFullscreen()" title="На весь экран">⛶</button>
        <button class="btn" onclick="andrDevAct('lock')" title="Заблокировать экран">🔒</button>
        <button class="btn danger" onclick="closeAndroidScreen()">✕ Закрыть</button>
      </div>
    </div>
    <div style="display:flex;gap:6px">
      <input type="text" id="andr-txt" placeholder="Ввести текст в активное поле на Android (Enter — отправить)..." style="flex:1" onkeydown="if(event.key==='Enter')andrSendText()">
      <button class="btn ok" onclick="andrSendText()">Отправить текст</button>
    </div>
    <div id="andr-scr-wrap" style="position:relative;background:#000;border-radius:8px;display:flex;justify-content:center;align-items:center;overflow:auto;max-height:70vh;touch-action:none">
      <img id="andr-img" style="max-width:100%;max-height:70vh;cursor:crosshair;user-select:none;-webkit-user-drag:none" alt="Ожидание кадра...">
      <div id="andr-cursor" style="position:absolute;width:18px;height:18px;border:2px solid #fff;border-radius:50%;background:rgba(59,130,246,.75);pointer-events:none;display:none;transform:translate(-50%,-50%);box-shadow:0 0 6px #000"></div>
    </div>
  </div>
</div>

<!-- Android Panel Modal -->
<div class="modal-bg" id="andr-panel-modal">
  <div class="modal" style="max-width:860px">
    <div class="modal-head">
      <strong id="andr-pan-title">Панель Android</strong>
      <button class="btn danger" onclick="closeModal('andr-panel-modal')">✕ Закрыть</button>
    </div>
    <div class="tabs">
      <button class="tab active" onclick="switchAndrTab('actions',this)">Действия и Shell</button>
      <button class="tab" onclick="switchAndrTab('apps',this)">Приложения</button>
      <button class="tab" onclick="switchAndrTab('net',this)">Сеть и ЛВС</button>
      <button class="tab" onclick="switchAndrTab('logs',this)">Логи</button>
    </div>
    <div class="modal-body">
      <div id="andr-tab-actions">
        <div class="kv" style="margin-bottom:10px">
          <b>Быстрые действия</b>
          <div class="toolbar" style="margin:6px 0 0">
            <button class="btn" onclick="andrDevAct('vol_up')">🔊 Громкость +</button>
            <button class="btn" onclick="andrDevAct('vol_down')">🔉 Громкость -</button>
            <button class="btn" onclick="andrDevAct('mute')">🔇 Без звука</button>
            <button class="btn" onclick="andrDevAct('lock')">🔒 Блокировка</button>
            <button class="btn ok" onclick="andrDevAct('wakelock_on')">☀ Не гасить экран</button>
            <button class="btn" onclick="andrDevAct('wakelock_off')">🌙 Разрешить сон</button>
            <button class="btn" onclick="andrDevAct('wifi_on')">📶 Wi-Fi Вкл</button>
            <button class="btn" onclick="andrDevAct('wifi_off')">📵 Wi-Fi Выкл</button>
            <button class="btn" onclick="andrDevAct('kiosk_off')">🔓 Выйти из киоска</button>
            <button class="btn danger" onclick="if(confirm('Перезагрузить Android-устройство?'))andrDevAct('reboot')">🔄 Перезагрузить</button>
          </div>
          <div id="andr-dev-out" class="meta" style="margin-top:4px"></div>
        </div>
        <div class="kv" style="margin-bottom:10px">
          <b>Shell-команда на Android</b>
          <div class="toolbar" style="margin:6px 0">
            <input type="text" id="andr-cmd" placeholder="Например: getprop ro.product.model или ip addr" style="flex:1">
            <button class="btn primary" onclick="runAndrShell()">Выполнить</button>
          </div>
          <pre id="andr-shell-out" class="hidden"></pre>
        </div>
        <div class="kv">
          <b>Установить / обновить APK</b>
          <div class="toolbar" style="margin:6px 0">
            <input type="file" id="andr-apk-file" accept=".apk" style="flex:1">
            <button class="btn ok" onclick="uploadAndInstallAPK()">Загрузить и установить APK</button>
            <button class="btn primary" onclick="updateAndrFromServer()">🔄 Обновить агент с сервера</button>
          </div>
          <div id="andr-apk-out" class="meta"></div>
        </div>
      </div>
      <div id="andr-tab-apps" class="hidden">
        <div class="kv">
          <b>Установленные приложения</b> <button class="btn" onclick="loadAndrPackages()">Обновить список</button>
          <div id="andr-pkg-list" class="table-scroll" style="margin-top:8px;max-height:380px"></div>
        </div>
      </div>
      <div id="andr-tab-net" class="hidden">
        <div id="andr-info-box" class="kv" style="margin-bottom:10px"></div>
        <div class="kv">
          <b>Локальная сеть (ЛВС)</b> <button class="btn primary" onclick="runAndrLanScan()">🌐 Сканировать ЛВС</button>
          <div id="andr-lan-out" class="table-scroll" style="margin-top:8px;max-height:320px"></div>
        </div>
      </div>
      <div id="andr-tab-logs" class="hidden">
        <div class="kv">
          <b>Системные логи (logcat)</b> <button class="btn" onclick="loadAndrLogcat()">Загрузить последние 200 строк</button>
          <pre id="andr-log-out" class="hidden" style="margin-top:8px;max-height:380px"></pre>
        </div>
      </div>
    </div>
  </div>
</div>

<script>
let clientsData = [], selectedIDs = new Set(), filterMode = 'all', curTab = 'clients', openMenuID = null;
let collapsedGroups = new Set(JSON.parse(localStorage.getItem('collapsed_groups')||'[]'));
let termSocket = null, term = null, curClientID = '', curClientName = '';

function esc(s){return String(s||'').replace(/[&<>"']/g,m=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m]))}
function openModal(id){document.getElementById(id).style.display='flex'}
function closeModal(id){document.getElementById(id).style.display='none'}
document.addEventListener('click', ()=>{ if(openMenuID){ openMenuID=null; document.querySelectorAll('.menu-pop.open').forEach(el=>el.classList.remove('open')); } });

function switchTab(t,btn){
  curTab = t;
  document.querySelectorAll('.top .tab').forEach(b=>b.classList.remove('active'));
  btn.classList.add('active');
  document.getElementById('tab-clients').classList.toggle('hidden', t!=='clients');
  document.getElementById('tab-netmap').classList.toggle('hidden', t!=='netmap');
  document.getElementById('tab-wifi').classList.toggle('hidden', t!=='wifi');
  document.getElementById('tab-audit').classList.toggle('hidden', t!=='audit');
  if(t==='audit') loadAudit(); else if(t==='wifi') loadWifi(); else if(t==='netmap') loadNetMap(false); else loadClients();
}

function setFilter(mode,btn){
  filterMode = mode;
  document.querySelectorAll('.pill').forEach(b=>b.classList.remove('active'));
  btn.classList.add('active');
  renderClients();
}

function hasIssue(c){
  const t = c.telemetry || {};
  return (t.os_version && t.disk_free_gb < 15) || (t.uptime_sec > 30*86400) || (t.latency_ms > 250);
}

async function loadClients(){
  if(openMenuID) return;
  try{
    const r = await fetch('/admin/api/clients');
    if(!r.ok) return;
    clientsData = await r.json();
    renderClients();
  }catch(e){}
}

function fmtUptime(sec){
  if(!sec) return '—';
  const d = Math.floor(sec/86400), h = Math.floor((sec%86400)/3600), m = Math.floor((sec%3600)/60);
  if(d>0) return d+'д '+h+'ч';
  return h>0 ? h+'ч '+m+'м' : m+'м';
}

function toggleGroup(gName){
  if(collapsedGroups.has(gName)) collapsedGroups.delete(gName); else collapsedGroups.add(gName);
  localStorage.setItem('collapsed_groups', JSON.stringify([...collapsedGroups]));
  renderClients();
}

async function renameGroup(oldName, ev){
  ev.stopPropagation();
  const newName = prompt('Новое имя группы:', oldName);
  if(newName===null) return;
  await fetch('/admin/api/group/rename',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({old_name:oldName,new_name:newName.trim()})});
  loadClients();
}

function renderClients(){
  const q = document.getElementById('search').value.trim().toLowerCase();
  const onlineN = clientsData.filter(c=>c.online).length;
  document.getElementById('title').textContent = 'Компьютеры: ' + onlineN + ' онлайн / ' + clientsData.length + ' всего';

  const filtered = clientsData.filter(c=>{
    if(filterMode==='online' && !c.online) return false;
    if(filterMode==='offline' && c.online) return false;
    if(filterMode==='important' && !c.important) return false;
    if(filterMode==='issues' && !hasIssue(c)) return false;
    if(q && !(c.name+' '+(c.group||'')+' '+(c.note||'')+' '+c.remote_ip+' '+c.username).toLowerCase().includes(q)) return false;
    return true;
  });

  const tb = document.getElementById('clients-body');
  if(!filtered.length){
    tb.innerHTML = '<tr><td colspan="8" style="text-align:center;color:#94a3b8">Нет подходящих компьютеров</td></tr>';
    updateBulkBtn();
    return;
  }

  const groupsMap = new Map();
  filtered.forEach(c=>{
    const g = (c.group||'').trim() || 'Без группы';
    if(!groupsMap.has(g)) groupsMap.set(g, []);
    groupsMap.get(g).push(c);
  });
  const groupNames = [...groupsMap.keys()].sort((a,b)=>{
    if(a==='Без группы') return 1;
    if(b==='Без группы') return -1;
    return a.localeCompare(b,'ru');
  });

  let html = '';
  for(const gName of groupNames){
    const list = groupsMap.get(gName);
    const gOnline = list.filter(x=>x.online).length;
    const isCollapsed = collapsedGroups.has(gName) && !q;
    const renBtn = gName !== 'Без группы' ? '<button class="btn" onclick="renameGroup(\''+esc(gName)+'\',event)">✎ Переименовать</button>' : '';
    html += '<tr class="grp-row" onclick="toggleGroup(\''+esc(gName)+'\')">'+
      '<td colspan="8"><div class="grp-head"><span>'+(isCollapsed?'▸ ':'▾ ')+esc(gName)+'<span class="grp-cnt">('+gOnline+' онлайн / '+list.length+' всего)</span></span>'+renBtn+'</div></td></tr>';

    if(isCollapsed) continue;
    for(const c of list){
      const badge = c.blocked
        ? '<span class="badge off"><span class="dot red"></span>Заблокирован</span>'
        : (c.online ? '<span class="badge on"><span class="dot green"></span>Онлайн</span>' : '<span class="badge off"><span class="dot red"></span>Офлайн</span>');
      const t = c.telemetry || {};
      const isAndr = c.platform === 'android';
      const isMk = c.platform === 'mikrotik';
      let warns = '';
      if(!isMk && t.os_version && t.disk_free_gb < 5) warns += '<span class="warn-pill warn-red">Диск &lt; 5 ГБ</span>';
      else if(!isMk && t.os_version && t.disk_free_gb < 15) warns += '<span class="warn-pill warn-yellow">Мало места</span>';
      if(isMk && t.cpu_percent > 85) warns += '<span class="warn-pill warn-yellow">CPU &gt; 85%</span>';
      if(isMk && t.ram_percent > 90) warns += '<span class="warn-pill warn-red">ОЗУ &gt; 90%</span>';
      if(t.uptime_sec > 30*86400) warns += '<span class="warn-pill warn-yellow">Аптайм &gt; 30д</span>';
      if(t.latency_ms > 250) warns += '<span class="warn-pill warn-yellow">Пинг &gt; 250 мс</span>';

      const locIp = (c.inventory && c.inventory.local_ips) ? (' · VPN: '+esc(c.inventory.local_ips)) : '';
      const wanStr = isMk ? ((t.wan_ip ? ' · WAN: '+esc(t.wan_ip) : '') + ((t.wan_rx_bps||t.wan_tx_bps) ? ' · ↓'+((t.wan_rx_bps||0)/1e6).toFixed(1)+'/↑'+((t.wan_tx_bps||0)/1e6).toFixed(1)+' Мбит/с' : '') + (t.inet_ping_ms ? ' · Инет: '+t.inet_ping_ms.toFixed(0)+'мс' : '') + (t.dhcp_count ? ' · DHCP: '+t.dhcp_count : '') + (t.wifi_count ? ' · Wi-Fi: '+t.wifi_count : '')) : '';
      const netStr = (isMk ? locIp + wanStr : locIp) + (t.net_type ? ' ('+esc(t.net_type)+')' : '') + (t.latency_ms ? ' · Пинг: '+t.latency_ms.toFixed(0)+' мс' : '') + (t.speed_mbps ? ' · '+t.speed_mbps.toFixed(1)+' Мбит/с' : '') + (t.wifi_ssid ? ' · Wi-Fi: '+esc(t.wifi_ssid)+(t.wifi_rssi?' ('+t.wifi_rssi+' dBm)':'') : '') + (t.mac_addr ? ' · MAC: '+esc(t.mac_addr) : '');
      const fgStr = t.foreground_app ? ' · Экран: '+esc(t.foreground_app) : '';
      const boardStr = (isMk && (t.board_name || (c.inventory && c.inventory.model))) ? (' · ' + esc(t.board_name || c.inventory.model)) : '';
      const telStr = t.os_version
        ? (esc(t.os_version)+boardStr+'<br><span class="meta">CPU: '+(t.cpu_percent||0).toFixed(0)+'% · ОЗУ: '+(t.ram_percent||0).toFixed(0)+'%'+(isMk?'':' · Диск: '+(t.disk_free_gb||0).toFixed(1)+' ГБ')+' · '+fmtUptime(t.uptime_sec)+netStr+fgStr+'</span>'+(warns?'<br>'+warns:''))
        : '<span class="meta">—</span>';
      const dt = new Date(c.online ? c.connected_at : c.last_seen).toLocaleString('ru-RU');
      const noteText = c.note ? esc(c.note) : '+ заметка';
      const chk = selectedIDs.has(c.id) ? 'checked' : '';
      const platTag = isAndr ? ' <span class="badge on" style="font-size:10px">📱 Android</span>' : (isMk ? ' <span class="badge on" style="font-size:10px;background:#0f766e">📡 MikroTik</span>' : '');
      html += '<tr class="pc-row">'+
        '<td>'+(c.online && !c.blocked ? '<input type="checkbox" '+chk+' onclick="toggleSel(\''+esc(c.id)+'\',this.checked)">' : '')+'</td>'+
        '<td><span class="star '+(c.important?'on':'')+'" onclick="toggleImportant(\''+esc(c.id)+'\','+(!c.important)+')">★</span></td>'+
        '<td>'+badge+'</td>'+
        '<td><strong>'+esc(c.name)+'</strong>'+platTag+'<br><span class="note-box" onclick="editNote(\''+esc(c.id)+'\',\''+esc(c.note||'')+'\')">'+noteText+'</span></td>'+
        '<td>'+esc(c.username)+'<br><span class="meta">'+esc(c.remote_ip)+'</span></td>'+
        '<td>'+telStr+'</td>'+
        '<td><span class="meta">'+(c.online?'Подключён':'Был')+':<br>'+dt+'</span></td>'+
        '<td><div class="actions-cell">'+
          (isMk ? '<button class="btn" title="Скопировать SSH для MikroTik" onclick="copyText(\'ssh '+esc(c.username||'support')+'@'+esc(c.ssh_host||c.remote_ip)+'\',this)">📋 SSH</button>' : '')+
          (!isAndr && !isMk ? '<button class="btn" title="Скопировать команду SSH для терминала" onclick="copyText(\'ssh win-'+esc(c.name)+'\',this)">📋 SSH</button>' : '')+
          (!isAndr && !isMk ? '<button class="btn" title="Скопировать команду проброса RDP (порт 13389)" onclick="copyText(\'ssh -N -L 13389:127.0.0.1:3389 win-'+esc(c.name)+'\',this)">📋 RDP</button>' : '')+
          (c.online && !c.blocked && !isAndr ? '<button class="btn primary" title="Открыть консоль в браузере" onclick="openTerm(\''+esc(c.name)+'\')">>_ Терминал</button>' : '')+
          (c.online && !c.blocked && !isAndr && !isMk ? '<button class="btn" title="1-Click Умный диагност" onclick="openDiagnose(\''+esc(c.id)+'\',\''+esc(c.name)+'\')">🩺 Диагноз</button>' : '')+
          (c.online && !c.blocked && !isMk ? '<button class="btn primary" title="Удалённый экран" onclick="'+(isAndr?'openAndroidScreen(\''+esc(c.id)+'\',\''+esc(c.name)+'\')':'openVNC(\''+esc(c.id)+'\',\''+esc(c.name)+'\')')+'">🖥 Экран</button>' : '')+
          (c.online && !c.blocked ? '<button class="btn" title="Файловый менеджер" onclick="openFiles(\''+esc(c.id)+'\',\''+esc(c.name)+'\')">📁 Файлы</button>' : '')+
          (c.online && !c.blocked ? '<button class="btn ok" title="Панель управления" onclick="'+(isAndr?'openAndroidPanel(\''+esc(c.id)+'\',\''+esc(c.name)+'\')':(isMk?'openMikroTikPanel(\''+esc(c.id)+'\',\''+esc(c.name)+'\')':'openDev(\''+esc(c.id)+'\',\''+esc(c.name)+'\')'))+'">⚙ '+(isAndr?'Панель Android':(isMk?'Панель MikroTik':'Панель ПК'))+'</button>' : '')+
          '<div class="menu-wrap">'+
            '<button class="dots-btn" title="Группа, блокировка и удаление" onclick="toggleMenu(\''+esc(c.id)+'\',event)">⋮</button>'+
            '<div class="menu-pop" id="menu-'+esc(c.id)+'" onclick="event.stopPropagation()">'+
              '<button class="menu-item" onclick="editGroup(\''+esc(c.id)+'\',\''+esc(c.group||'')+'\')">📁 Назначить группу</button>'+
              '<button class="menu-item" onclick="toggleBlock(\''+esc(c.id)+'\','+(!c.blocked)+')">'+(c.blocked?'🔓 Разблокировать':'🔒 Заблокировать')+'</button>'+
              '<button class="menu-item danger" onclick="delClient(\''+esc(c.id)+'\',\''+esc(c.name)+'\')">🗑 Удалить из списка</button>'+
            '</div>'+
          '</div>'+
        '</div></td></tr>';
    }
  }
  tb.innerHTML = html;
  updateBulkBtn();
}

function toggleMenu(id, ev){
  ev.stopPropagation();
  const el = document.getElementById('menu-'+id);
  const wasOpen = el && el.classList.contains('open');
  document.querySelectorAll('.menu-pop.open').forEach(x=>x.classList.remove('open'));
  if(!wasOpen && el){ el.classList.add('open'); openMenuID = id; } else { openMenuID = null; }
}

function toggleSel(id,on){ if(on) selectedIDs.add(id); else selectedIDs.delete(id); updateBulkBtn(); }
function toggleSelectAll(cb){
  selectedIDs.clear();
  if(cb.checked) clientsData.filter(c=>c.online && !c.blocked).forEach(c=>selectedIDs.add(c.id));
  renderClients();
}
function updateBulkBtn(){
  document.getElementById('sel-cnt').textContent = selectedIDs.size;
  document.getElementById('bulk-btn').classList.toggle('hidden', selectedIDs.size===0);
}

function openBulkModal(){
  document.getElementById('bulk-out').innerHTML = '';
  document.getElementById('bulk-modal').style.display = 'flex';
  loadSnippets();
}
let snippetsList = [];
async function loadSnippets(){
  const r = await fetch('/admin/api/snippets');
  if(!r.ok) return;
  snippetsList = await r.json();
  document.getElementById('snippets-bar').innerHTML = '<span class="meta">Шаблоны:</span> ' +
    snippetsList.map(s=>'<button class="pill" onclick="useSnippet(\''+esc(s.id)+'\')">'+esc(s.Name||s.name)+'</button><span style="cursor:pointer;color:#64748b;font-size:11px;margin-right:6px" title="Удалить" onclick="delSnippet(\''+esc(s.id)+'\')">✕</span>').join('');
}
function useSnippet(id){ const s = snippetsList.find(x=>x.id===id); if(s) document.getElementById('bulk-cmd').value = s.command; }
async function saveSnippet(){
  const cmd = document.getElementById('bulk-cmd').value.trim(); if(!cmd) return alert('Введите команду');
  const name = prompt('Название шаблона:'); if(!name) return;
  await fetch('/admin/api/snippets',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name,command:cmd})});
  loadSnippets();
}
async function delSnippet(id){
  if(!confirm('Удалить шаблон?')) return;
  await fetch('/admin/api/snippets/delete',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id})});
  loadSnippets();
}
async function runBulk(){
  const cmd = document.getElementById('bulk-cmd').value.trim(); if(!cmd) return;
  document.getElementById('bulk-out').innerHTML = '<div class="meta">Выполняется...</div>';
  const r = await fetch('/admin/api/bulk',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({ids:[...selectedIDs],command:cmd})});
  const rows = await r.json();
  document.getElementById('bulk-out').innerHTML = rows.map(x=>
    '<div style="margin-bottom:10px"><strong>'+esc(x.name)+'</strong> '+(x.error?'<span style="color:#f87171">('+esc(x.error)+')</span>':'')+'<pre>'+esc(x.output||'(пусто)')+'</pre></div>'
  ).join('');
}

function copyText(txt,btn){ navigator.clipboard.writeText(txt); const o=btn.textContent; btn.textContent='✓'; setTimeout(()=>btn.textContent=o,900); }
async function saveMeta(id, patch){
  const c = clientsData.find(x=>x.id===id) || {};
  await fetch('/admin/api/meta',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({
    id,
    note: patch.note !== undefined ? patch.note : (c.note||''),
    group: patch.group !== undefined ? patch.group : (c.group||''),
    important: patch.important !== undefined ? patch.important : !!c.important
  })});
  openMenuID = null;
  loadClients();
}
function editNote(id,cur){ const note = prompt('Заметка для ПК:', cur); if(note!==null) saveMeta(id,{note}); }
function editGroup(id,cur){ const group = prompt('Название группы (оставьте пустым чтобы убрать):', cur); if(group!==null) saveMeta(id,{group}); }
function toggleImportant(id,important){ saveMeta(id,{important}); }
async function toggleBlock(id,blocked){
  openMenuID = null;
  await fetch('/admin/api/block',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id,blocked})});
  loadClients();
}
async function delClient(id,name){
  openMenuID = null;
  if(!confirm('Вы точно уверены, что хотите удалить компьютер "'+name+'" из списка? Это действие нельзя отменить.')) return;
  await fetch('/admin/api/delete',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id})});
  loadClients();
}
let wifiRows = [];
async function loadWifi(){
  const r = await fetch('/admin/api/wifi'); if(!r.ok) return;
  wifiRows = await r.json();
  renderWifi();
}
function renderWifi(){
  const q = (document.getElementById('wifi-search').value||'').toLowerCase().trim();
  const rows = wifiRows.filter(w=>!q || w.ssid.toLowerCase().includes(q) || (w.sources||[]).some(s=>s.toLowerCase().includes(q)));
  document.getElementById('wifi-body').innerHTML = rows.map((w,i)=>{
    const pid = 'wf-p-'+i;
    const passCell = w.password
      ? '<code id="'+pid+'" data-p="'+esc(w.password)+'">••••••••</code> <button class="btn" onclick="toggleWifiPass(\''+pid+'\',this)">👁</button> <button class="btn" onclick="copyText(document.getElementById(\''+pid+'\').dataset.p,this)">📋</button>'
      : '<span class="meta">нет пароля</span>';
    const srcs = (w.sources||[]).map(s=>'<span class="tag">'+esc(s)+'</span>').join(' ') || '<span class="meta">—</span>';
    const dt = w.updated_at ? new Date(w.updated_at).toLocaleString('ru-RU') : '—';
    return '<tr><td data-label="SSID"><b>'+esc(w.ssid)+'</b></td><td data-label="Пароль">'+passCell+'</td><td data-label="Устройства">'+srcs+'</td><td data-label="Обновлено" class="meta">'+dt+'</td><td data-label="Действия"><button class="btn danger" onclick="delWifi(\''+esc(w.ssid)+'\')">✕</button></td></tr>';
  }).join('') || '<tr><td colspan="5" class="meta">Сохранённых Wi-Fi сетей пока нет. Откройте «Инфо» или «Сеть» на нужном ПК.</td></tr>';
}
async function delWifi(ssid){
  if(!confirm('Удалить Wi-Fi сеть "'+ssid+'"?')) return;
  await fetch('/admin/api/wifi?ssid='+encodeURIComponent(ssid), {method:'DELETE'});
  loadWifi();
}
async function loadAudit(){
  const r = await fetch('/admin/api/audit'); if(!r.ok) return;
  const rows = await r.json();
  document.getElementById('audit-body').innerHTML = rows.map(a=>
    '<tr><td data-label="Время">'+new Date(a.time).toLocaleString('ru-RU')+'</td><td data-label="Событие"><code>'+esc(a.type)+'</code></td><td data-label="Объект">'+esc(a.target)+'</td><td data-label="IP">'+esc(a.ip)+'</td><td data-label="Детали" class="meta">'+esc(a.detail)+'</td></tr>'
  ).join('') || '<tr><td colspan="5" class="meta">Событий пока нет</td></tr>';
}

// Terminal
function openTerm(name){
  document.getElementById('term-title').textContent = 'Терминал: ' + name;
  document.getElementById('term-modal').style.display = 'flex';
  const box = document.getElementById('term-box'); box.innerHTML = '';
  term = new Terminal({cursorBlink:true,fontSize:13,theme:{background:'#000000'}});
  const fit = new FitAddon.FitAddon(); term.loadAddon(fit); term.open(box); fit.fit();
  const proto = location.protocol==='https:' ? 'wss://' : 'ws://';
  termSocket = new WebSocket(proto + location.host + '/admin/ws-ssh');
  termSocket.onopen = ()=> termSocket.send(JSON.stringify({target:name,cols:term.cols,rows:term.rows}));
  termSocket.onmessage = ev => term.write(ev.data);
  termSocket.onclose = ()=> term.write('\r\n\x1b[31m[Соединение закрыто]\x1b[0m\r\n');
  term.onData(data => { if(termSocket && termSocket.readyState===1) termSocket.send(JSON.stringify({type:'input',data})); });
}
function closeTerm(){ if(termSocket){termSocket.close();termSocket=null;} if(term){term.dispose();term=null;} closeModal('term-modal'); }

// File Manager
function openFiles(id,name){
  curClientID = id; curClientName = name;
  const c = clientsData.find(x=>x.id===id) || {};
  document.getElementById('files-title').textContent = 'Файлы: ' + name;
  document.getElementById('files-path').value = c.platform==='android' ? '/sdcard' : (c.platform==='mikrotik' ? '/' : 'C:/');
  document.getElementById('files-modal').style.display = 'flex';
  loadFiles();
}
function filesUp(){
  let p = document.getElementById('files-path').value.replace(/\/+$/,'');
  if(p.startsWith('/')){
    const idx = p.lastIndexOf('/');
    p = idx > 0 ? p.slice(0, idx) : '/';
  } else {
    const idx = p.lastIndexOf('/');
    if(idx > 2) p = p.slice(0, idx); else p = p.slice(0,2)+'/';
  }
  document.getElementById('files-path').value = p;
  loadFiles();
}
async function loadFiles(){
  const p = document.getElementById('files-path').value;
  const tb = document.getElementById('files-body');
  tb.innerHTML = '<tr><td colspan="4" class="meta">Загрузка...</td></tr>';
  const r = await fetch('/admin/api/files/list?id='+encodeURIComponent(curClientID)+'&path='+encodeURIComponent(p));
  if(!r.ok){ tb.innerHTML = '<tr><td colspan="4" style="color:#f87171">'+esc(await r.text())+'</td></tr>'; return; }
  const data = await r.json();
  document.getElementById('files-path').value = data.path;
  tb.innerHTML = data.items.map(f=>{
    const sz = f.is_dir ? '<i>Папка</i>' : (f.size>1048576 ? (f.size/1048576).toFixed(1)+' МБ' : Math.ceil(f.size/1024)+' КБ');
    const openBtn = f.is_dir
      ? '<a href="#" style="color:#60a5fa" onclick="document.getElementById(\'files-path\').value=\''+esc(f.path)+'\';loadFiles();return false">📁 '+esc(f.name)+'</a>'
      : '📄 '+esc(f.name);
    const acts = f.is_dir ? '' :
      '<a class="btn" style="text-decoration:none" href="/admin/api/files/download?id='+encodeURIComponent(curClientID)+'&path='+encodeURIComponent(f.path)+'">Скачать</a>'+
      '<button class="btn danger" onclick="delFile(\''+esc(f.path)+'\')">✕</button>';
    return '<tr><td>'+openBtn+'</td><td>'+sz+'</td><td class="meta">'+new Date(f.mod_time).toLocaleString('ru-RU')+'</td><td>'+acts+'</td></tr>';
  }).join('') || '<tr><td colspan="4" class="meta">Папка пуста</td></tr>';
}
async function uploadFile(inp){
  if(!inp.files.length) return;
  const fd = new FormData();
  fd.append('id', curClientID); fd.append('path', document.getElementById('files-path').value); fd.append('file', inp.files[0]);
  await fetch('/admin/api/files/upload',{method:'POST',body:fd});
  inp.value = ''; loadFiles();
}
async function delFile(p){
  if(!confirm('Удалить '+p+'?')) return;
  await fetch('/admin/api/files/delete',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,path:p})});
  loadFiles();
}

// Device Console
function openDev(id,name){
  curClientID = id; curClientName = name;
  document.getElementById('dev-title').textContent = 'Панель ПК: ' + name;
  document.getElementById('dev-modal').style.display = 'flex';
  switchDevTab('actions', document.querySelector('#dev-modal .tab'));
}
function switchDevTab(t,btn){
  document.querySelectorAll('#dev-modal .tab').forEach(b=>b.classList.remove('active'));
  if(btn) btn.classList.add('active');
  const b = document.getElementById('dev-body');
  if(t==='actions'){
    b.innerHTML = '<div class="toolbar">'+
      '<button class="btn primary" onclick="runAction(\'anydesk_id\')">Узнать AnyDesk ID</button>'+
      '<button class="btn" onclick="runAction(\'restart_spooler\')">Перезапустить печать (Spooler)</button>'+
      '<button class="btn" onclick="runAction(\'clear_temp\')">Очистить Temp</button>'+
      '<button class="btn danger" onclick="if(confirm(\'Перезагрузить ПК?\'))runAction(\'reboot\')">Перезагрузить ПК</button>'+
      '<button class="btn danger" onclick="if(confirm(\'Удалить службу SupportAgent с этого ПК?\'))runAction(\'uninstall_agent\')">Удалить агента</button>'+
      '</div><pre id="act-out">Выберите действие...</pre>';
  } else if(t==='inv') loadInventory(false);
  else if(t==='net') loadNetworkTab(false);
  else if(t==='svc') loadServices();
  else if(t==='proc') loadProcesses();
  else if(t==='startup') loadStartup();
  else if(t==='prn') loadPrinters();
  else if(t==='users') loadUsers();
  else if(t==='lan') b.innerHTML = '<button class="btn primary" onclick="runLanScan()">Запустить сканирование ЛВС и DHCP</button><div id="lan-out" style="margin-top:12px" class="meta">Нажмите кнопку для сканирования подсети этого ПК (~5 сек).</div>';
  else if(t==='pivot') renderPivotTab();
  else if(t==='events') loadEvents('System');
  else if(t==='charts') loadCharts();
}
async function runAction(act){
  document.getElementById('act-out').textContent = 'Выполняется...';
  const r = await fetch('/admin/api/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,action:act})});
  const d = await r.json().catch(()=>({output:'Ошибка'}));
  document.getElementById('act-out').textContent = d.output || '(готово)';
}
async function loadUsers(msg, isErr){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="meta">Загрузка учётных записей Windows...</div>';
  let data;
  try {
    const r = await fetch('/admin/api/users?id='+encodeURIComponent(curClientID));
    if(!r.ok){ b.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
    data = await r.json();
  } catch(e) {
    b.innerHTML = '<pre>Ошибка загрузки учётных записей: '+esc(String(e))+'</pre>';
    return;
  }
  const users = data.users || [];
  const ngcBadge = data.has_ngc
    ? '<span class="badge on" title="Найдены файлы Windows Hello PIN (NGC)">PIN (NGC) активен</span>'
    : '<span class="badge" title="Папка NGC пуста или отсутствует">PIN (NGC) не настроен</span>';
  b.innerHTML =
    '<div class="toolbar" style="justify-content:space-between;flex-wrap:wrap;gap:8px;margin-bottom:10px">'+
      '<div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">'+
        '<button class="btn" onclick="loadUsers()">🔄 Обновить</button>'+
        '<button class="btn primary" onclick="document.getElementById(\'user-create-box\').classList.toggle(\'hidden\')">+ Создать учётку</button>'+
        '<button class="btn danger" onclick="userResetPIN()" title="Удалить контейнер Windows Hello PIN (NGC), чтобы вход стал доступен по паролю">🔢 Сбросить Windows Hello PIN</button>'+
        ngcBadge+
      '</div>'+
      '<span class="meta">SSH-сессия: <strong>'+esc(data.ssh_user||'')+'</strong></span>'+
    '</div>'+
    (msg ? '<div id="users-msg" class="kv" style="margin-bottom:10px;border-left:3px solid '+(isErr?'#ef4444':'#22c55e')+'">'+esc(msg)+'</div>' : '<div id="users-msg" class="hidden"></div>')+
    '<div id="user-pw-box" class="kv hidden" style="margin-bottom:12px">'+
      '<div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:8px">'+
        '<strong>Смена / сброс пароля для: <span id="pw-target-name"></span></strong>'+
        '<button class="btn" onclick="document.getElementById(\'user-pw-box\').classList.add(\'hidden\')">✕</button>'+
      '</div>'+
      '<div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center">'+
        '<input type="password" id="pw-new-val" placeholder="Новый пароль..." autocomplete="new-password" style="flex:1;min-width:180px">'+
        '<button class="btn" type="button" onclick="const i=document.getElementById(\'pw-new-val\');i.type=i.type===\'password\'?\'text\':\'password\'">👁</button>'+
        '<button class="btn ok" onclick="userSubmitPassword(false)">Сохранить пароль</button>'+
        '<button class="btn danger" onclick="userSubmitPassword(true)" title="Удалить пароль, чтобы входить без пароля">Очистить пароль</button>'+
      '</div>'+
    '</div>'+
    '<div id="user-create-box" class="kv hidden" style="margin-bottom:12px">'+
      '<strong style="display:block;margin-bottom:8px">Новая локальная учётная запись Windows</strong>'+
      '<div class="grid2" style="gap:8px;margin-bottom:8px">'+
        '<input type="text" id="uc-name" placeholder="Логин (до 20 символов, без спецсимволов)">'+
        '<input type="password" id="uc-pass" placeholder="Пароль (можно пустой, если политика разрешает)" autocomplete="new-password">'+
        '<input type="text" id="uc-full" placeholder="Полное имя (необязательно)">'+
        '<div style="display:flex;gap:12px;align-items:center;flex-wrap:wrap">'+
          '<label style="display:flex;align-items:center;gap:4px;font-size:12px"><input type="checkbox" id="uc-admin"> Администратор</label>'+
          '<label style="display:flex;align-items:center;gap:4px;font-size:12px"><input type="checkbox" id="uc-rdp"> Доступ по RDP</label>'+
          '<label style="display:flex;align-items:center;gap:4px;font-size:12px"><input type="checkbox" id="uc-never" checked> Пароль не истекает</label>'+
        '</div>'+
      '</div>'+
      '<button class="btn ok" onclick="userCreate()">Создать пользователя</button>'+
    '</div>'+
    '<div class="table-scroll"><table><thead><tr>'+
      '<th>Пользователь</th><th>Статус</th><th>Права</th><th>Смена пароля</th><th>Действия</th>'+
    '</tr></thead><tbody>'+
    (users.length ? users.map(u=>{
      const sysProt = ['defaultaccount','wdagutilityaccount'].includes((u.name||'').toLowerCase());
      const lockProt = !!u.is_ssh_user;
      return '<tr>'+
        '<td><strong>'+esc(u.name)+'</strong>'+
          (u.is_ssh_user ? ' <span class="badge on" title="Текущая учётка SSH-подключения">SSH</span>' : '')+
          (u.full_name ? '<br><span class="meta">'+esc(u.full_name)+'</span>' : '')+
        '</td>'+
        '<td>'+(u.enabled ? '<span class="badge on">Активна</span>' : '<span class="badge off">Отключена</span>')+
          (u.locked ? ' <span class="badge off">Заблокирована</span>' : '')+
        '</td>'+
        '<td>'+(u.is_admin ? '<span class="badge on">Админ</span> ' : '<span class="badge">Обычный</span> ')+
          (u.is_rdp ? '<span class="badge on">RDP</span>' : '')+
        '</td>'+
        '<td><span class="meta">'+(u.password_set ? esc(u.password_set) : 'Не задан / н/д')+'</span></td>'+
        '<td>'+
          '<button class="btn primary" onclick="openUserPwdBox(\''+esc(u.name)+'\')">🔑 Пароль</button>'+
          (u.locked ? '<button class="btn ok" onclick="userAct(\''+esc(u.name)+'\',\'unlock\')">🔓 Разблок.</button>' : '')+
          (!lockProt && !(sysProt && !u.enabled) ? '<button class="btn" onclick="userAct(\''+esc(u.name)+'\',\''+(u.enabled?'disable':'enable')+'\')">'+(u.enabled?'Откл.':'Вкл.')+'</button>' : '')+
          (!lockProt || !u.is_admin ? '<button class="btn" onclick="userAct(\''+esc(u.name)+'\',\''+(u.is_admin?'remove_admin':'add_admin')+'\')">'+(u.is_admin?'-Админ':'+Админ')+'</button>' : '')+
          '<button class="btn" onclick="userAct(\''+esc(u.name)+'\',\''+(u.is_rdp?'remove_rdp':'add_rdp')+'\')">'+(u.is_rdp?'-RDP':'+RDP')+'</button>'+
          (!lockProt && !sysProt ? '<button class="btn danger" onclick="userDelete(\''+esc(u.name)+'\')">🗑</button>' : '')+
        '</td>'+
      '</tr>';
    }).join('') : '<tr><td colspan="5" class="meta">Локальные пользователи не найдены</td></tr>')+
    '</tbody></table></div>';
}
let curPwdTarget = '';
function openUserPwdBox(username){
  curPwdTarget = username;
  document.getElementById('pw-target-name').textContent = username;
  const inp = document.getElementById('pw-new-val');
  inp.value = '';
  inp.type = 'password';
  document.getElementById('user-pw-box').classList.remove('hidden');
  inp.focus();
}
async function userSubmitPassword(clearPwd){
  if(!curPwdTarget) return;
  const pw = clearPwd ? '' : document.getElementById('pw-new-val').value;
  if(!clearPwd && pw === ''){
    if(!confirm('Поле пароля пустое. Очистить пароль для '+curPwdTarget+' (вход без пароля)?')) return;
  } else if(clearPwd){
    if(!confirm('Очистить пароль для '+curPwdTarget+'? Пользователь сможет входить без пароля.')) return;
  }
  const r = await fetch('/admin/api/users/password',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,username:curPwdTarget,password:pw})});
  if(!r.ok){ loadUsers(await r.text(), true); return; }
  const d = await r.json().catch(()=>({output:'Пароль обновлён'}));
  loadUsers(d.output || 'Пароль обновлён', false);
}
async function userResetPIN(){
  if(!confirm('Сбросить Windows Hello PIN (очистить контейнер NGC) на этом ПК?\nПосле этого вход будет доступен по паролю, а при следующем входе Windows предложит задать новый PIN.')) return;
  const r = await fetch('/admin/api/users/reset-pin',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID})});
  if(!r.ok){ loadUsers(await r.text(), true); return; }
  const d = await r.json().catch(()=>({output:'PIN сброшен'}));
  loadUsers(d.output || 'Windows Hello PIN сброшен', false);
}
async function userCreate(){
  const username = document.getElementById('uc-name').value.trim();
  const password = document.getElementById('uc-pass').value;
  const full_name = document.getElementById('uc-full').value.trim();
  const is_admin = document.getElementById('uc-admin').checked;
  const is_rdp = document.getElementById('uc-rdp').checked;
  const never_expires = document.getElementById('uc-never').checked;
  if(!username){ alert('Введите логин'); return; }
  const r = await fetch('/admin/api/users/create',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,username,password,full_name,is_admin,is_rdp,never_expires})});
  if(!r.ok){ loadUsers(await r.text(), true); return; }
  const d = await r.json().catch(()=>({output:'Пользователь создан'}));
  loadUsers(d.output || 'Пользователь создан', false);
}
async function userAct(username, action){
  const r = await fetch('/admin/api/users/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,username,action})});
  if(!r.ok){ loadUsers(await r.text(), true); return; }
  const d = await r.json().catch(()=>({output:'Готово'}));
  loadUsers(d.output || 'Готово', false);
}
async function userDelete(username){
  if(!confirm('Удалить локальную учётную запись «'+username+'»?\n(Файлы профиля C:\\Users\\'+username+' останутся на диске.)')) return;
  await userAct(username, 'delete');
}
async function loadInventory(refresh){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="meta">Сбор данных о железе и ПО...</div>';
  const r = await fetch('/admin/api/inventory?id='+encodeURIComponent(curClientID)+(refresh?'&refresh=1':''));
  if(!r.ok){ b.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const inv = await r.json();
  const sw = (inv.software||[]).map(s=>'<li>'+esc(s)+'</li>').join('');
  b.innerHTML = '<div style="margin-bottom:10px"><button class="btn primary" onclick="loadInventory(true)">Обновить сейчас</button></div>'+
    '<div class="grid2" style="margin-bottom:12px">'+
    '<div class="kv"><b>Процессор</b>'+esc(inv.cpu)+'</div>'+
    '<div class="kv"><b>ОЗУ</b>'+esc(inv.ram_gb)+' ГБ</div>'+
    '<div class="kv"><b>Модель</b>'+esc(inv.model)+'</div>'+
    '<div class="kv"><b>Серийный номер</b>'+esc(inv.serial)+'</div>'+
    '<div class="kv"><b>Локальные IP</b>'+esc(inv.local_ips)+'</div>'+
    '</div>'+
    '<strong>Установленные программы ('+(inv.software||[]).length+'):</strong>'+
    '<input type="text" placeholder="Фильтр программ..." style="margin:8px 0;width:100%" oninput="document.querySelectorAll(\'#sw-list li\').forEach(li=>li.style.display=li.textContent.toLowerCase().includes(this.value.toLowerCase())?\'\':\'none\')">'+
    '<ul id="sw-list" style="max-height:240px;overflow:auto;font-size:12px;line-height:1.6">'+sw+'</ul>';
}
async function loadNetworkTab(refresh){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="meta">Сбор сетевых параметров...</div>';
  const r = await fetch('/admin/api/network?id='+encodeURIComponent(curClientID)+(refresh?'&refresh=1':''));
  if(!r.ok){ b.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const inv = await r.json();
  const c = clientsData.find(x=>x.id===curClientID) || {};
  const nets = (inv.network_adapters||[]).map(n=>'<tr><td><strong>'+esc(n.name)+'</strong></td><td><code>'+esc(n.ip||'—')+'</code>'+(n.mask?'<br><span class="meta">Маска: '+esc(n.mask)+'</span>':'')+'</td><td><code>'+esc(n.gateway||'—')+'</code></td><td><code>'+esc(n.dns||'—')+'</code></td><td>'+(n.dhcp?'DHCP':'Статика')+'</td><td class="meta">'+esc(n.mac||'—')+'</td></tr>').join('');
  const wifiCard = inv.wifi_ssid
    ? '<div class="kv" style="margin-bottom:12px"><b>Wi-Fi подключение</b><div style="margin-top:4px">Сеть (SSID): <b>'+esc(inv.wifi_ssid)+'</b>' +
      (inv.wifi_pass ? (' · Пароль: <code id="win-wpass" data-p="'+esc(inv.wifi_pass)+'">••••••••</code> <button class="btn" onclick="toggleWifiPass(\'win-wpass\',this)">👁 Показать</button> <button class="btn" onclick="copyText(document.getElementById(\'win-wpass\').dataset.p,this)">📋 Копировать</button>') : ' · <span class="meta">Пароль не сохранён</span>') +
      '</div></div>'
    : '';
  b.innerHTML = '<div style="margin-bottom:10px"><button class="btn primary" onclick="loadNetworkTab(true)">Обновить с ПК</button></div>'+
    '<div class="grid2" style="margin-bottom:12px">'+
      '<div class="kv"><b>Внешний IP</b><code>'+esc(c.remote_ip||'—')+'</code></div>'+
      '<div class="kv"><b>Локальные IP</b><code>'+esc(inv.local_ips||'—')+'</code></div>'+
    '</div>'+
    wifiCard+
    '<strong>Сетевые адаптеры и настройки:</strong>'+
    '<div class="table-scroll" style="margin-top:8px"><table><thead><tr><th>Интерфейс</th><th>IP / Маска</th><th>Шлюз</th><th>DNS</th><th>Режим</th><th>MAC</th></tr></thead><tbody>'+
    (nets || '<tr><td colspan="6" class="meta">Нажмите «Обновить с ПК», чтобы загрузить сетевые адаптеры</td></tr>')+
    '</tbody></table></div>';
}
async function loadServices(){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="meta">Загрузка служб...</div>';
  const r = await fetch('/admin/api/services?id='+encodeURIComponent(curClientID));
  const list = await r.json();
  b.innerHTML = '<input type="text" placeholder="Поиск службы..." style="margin-bottom:8px;width:100%" oninput="document.querySelectorAll(\'#svc-tb tr\').forEach(tr=>tr.style.display=tr.textContent.toLowerCase().includes(this.value.toLowerCase())?\'\':\'none\')">'+
    '<div class="table-scroll"><table><thead><tr><th>Служба</th><th>Статус</th><th>Тип</th><th>Действия</th></tr></thead><tbody id="svc-tb">'+
    list.map(s=>'<tr><td><strong>'+esc(s.DisplayName)+'</strong><br><span class="meta">'+esc(s.Name)+'</span></td><td>'+esc(s.Status)+'</td><td class="meta">'+esc(s.StartType)+'</td><td>'+
      '<button class="btn ok" onclick="svcAct(\''+esc(s.Name)+'\',\'start\')">Старт</button>'+
      '<button class="btn danger" onclick="svcAct(\''+esc(s.Name)+'\',\'stop\')">Стоп</button>'+
      '<button class="btn" onclick="svcAct(\''+esc(s.Name)+'\',\'restart\')">Рестарт</button></td></tr>').join('')+
    '</tbody></table></div>';
}
async function svcAct(name,action){
  await fetch('/admin/api/services/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,name,action})});
  loadServices();
}
async function loadProcesses(){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="meta">Загрузка процессов...</div>';
  const r = await fetch('/admin/api/processes?id='+encodeURIComponent(curClientID));
  const list = await r.json();
  b.innerHTML = '<input type="text" placeholder="Поиск процесса..." style="margin-bottom:8px;width:100%" oninput="document.querySelectorAll(\'#proc-tb tr\').forEach(tr=>tr.style.display=tr.textContent.toLowerCase().includes(this.value.toLowerCase())?\'\':\'none\')">'+
    '<div class="table-scroll"><table><thead><tr><th>PID</th><th>Имя</th><th>Память (МБ)</th><th>CPU (с)</th><th></th></tr></thead><tbody id="proc-tb">'+
    list.map(p=>'<tr><td>'+p.Id+'</td><td><strong>'+esc(p.ProcessName)+'</strong></td><td>'+p.MemMB+'</td><td>'+p.CPU+'</td><td><button class="btn danger" onclick="killProc('+p.Id+')">Завершить</button></td></tr>').join('')+
    '</tbody></table></div>';
}
async function killProc(pid){
  if(!confirm('Завершить PID '+pid+'?')) return;
  await fetch('/admin/api/processes/kill',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,pid})});
  loadProcesses();
}
async function loadPrinters(){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="meta">Загрузка принтеров и драйверов...</div>';
  const r = await fetch('/admin/api/printers?id='+encodeURIComponent(curClientID));
  if(!r.ok){ b.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const data = await r.json();
  const printers = data.printers || [];
  const drivers = data.drivers || [];
  const cur = clientsData.find(c=>c.id===curClientID) || {};
  const curGrp = (cur.group||'').trim();
  const peers = clientsData.filter(c=>c.id!==curClientID && c.online && (curGrp ? (c.group||'').trim()===curGrp : (c.remote_ip && c.remote_ip===cur.remote_ip)));
  const peerOpts = '<option value="">— Выбрать ПК из этой группы ('+peers.length+') —</option>' + peers.map(c=>{
    const lip = (c.inventory && c.inventory.local_ips) ? c.inventory.local_ips.split(',')[0].trim() : c.name;
    return '<option value="'+esc(lip)+'">'+esc(c.name)+' ('+esc(lip)+')</option>';
  }).join('');
  const drvOpts = '<option value="">Автопоиск драйвера (по модели / IPP)</option>' + drivers.map(d=>'<option value="'+esc(d)+'">'+esc(d)+'</option>').join('');

  b.innerHTML =
    '<div style="margin-bottom:14px"><strong>Установленные принтеры ('+printers.length+')</strong>'+
    '<div class="table-scroll" style="margin-top:6px"><table><thead><tr><th>Принтер / Порт</th><th>Статус / Очередь</th><th>Общий доступ</th><th>Действия</th></tr></thead><tbody>'+
    (printers.length ? printers.map(p=>'<tr>'+
      '<td><strong>'+esc(p.Name)+'</strong><br><span class="meta">'+esc(p.DriverName)+' · '+esc(p.PortName)+'</span></td>'+
      '<td>'+esc(p.Status)+' · <span class="meta">Заданий: '+(p.Jobs||0)+'</span></td>'+
      '<td>'+(p.Shared ? '<span style="color:#4ade80">Да ('+esc(p.ShareName)+')</span>' : '<span class="meta">Нет</span>')+'</td>'+
      '<td>'+
        (p.Shared
          ? '<button class="btn" onclick="prnAct(\''+esc(p.Name)+'\',\'unshare\')">Закрыть доступ</button>'
          : '<button class="btn primary" onclick="prnShare(\''+esc(p.Name)+'\')">Расшарить</button>')+
        '<button class="btn" onclick="prnAct(\''+esc(p.Name)+'\',\'clear_queue\')">Очистить очередь</button>'+
        '<button class="btn" onclick="prnAct(\''+esc(p.Name)+'\',\'test_page\')">🖨 Тест</button>'+
        '<button class="btn ok" onclick="prnAct(\''+esc(p.Name)+'\',\'set_default\')">★ Основной</button>'+
        '<button class="btn danger" title="Удалить принтер" onclick="if(confirm(\'Удалить принтер?\'))prnAct(\''+esc(p.Name)+'\',\'remove\')">🗑 Удалить</button>'+
      '</td></tr>').join('') : '<tr><td colspan="4" class="meta">Принтеры не найдены</td></tr>')+
    '</tbody></table></div></div>'+
    '<pre id="prn-out" class="hidden" style="margin-bottom:12px"></pre>'+
    '<div class="grid2">'+
      '<div class="kv"><b>1. Подключить общий принтер с соседнего ПК</b>'+
        '<div class="toolbar" style="margin:6px 0"><select onchange="if(this.value)document.getElementById(\'prn-host\').value=this.value" style="width:100%">'+peerOpts+'</select></div>'+
        '<div class="toolbar" style="margin:6px 0"><input type="text" id="prn-host" placeholder="IP или имя ПК (192.168.1.224)" style="flex:1;min-width:0"><button class="btn primary" onclick="discoverPrinters()">🔍 Найти</button></div>'+
        '<div id="prn-disc-list" style="margin-bottom:8px"></div>'+
        '<input type="text" id="prn-unc" placeholder="\\\\192.168.1.224\\PrinterShare" style="width:100%;margin-bottom:6px">'+
        '<div class="toolbar" style="margin:0 0 6px"><input type="text" id="prn-u" placeholder="Логин (если с паролем)" style="flex:1;min-width:0"><input type="text" id="prn-p" placeholder="Пароль" style="flex:1;min-width:0"></div>'+
        '<label class="meta" style="display:block;margin-bottom:6px"><input type="checkbox" id="prn-unc-def"> Сделать по умолчанию</label>'+
        '<button class="btn ok" onclick="connectUNCPrinter()">Подключить общий принтер</button>'+
      '</div>'+
      '<div class="kv"><b>2. Подключить сетевой принтер по IP (TCP/IP)</b>'+
        '<input type="text" id="prn-ip" placeholder="IP принтера (например 192.168.1.230)" style="width:100%;margin:6px 0">'+
        '<input type="text" id="prn-name" placeholder="Название принтера (необязательно — определится само)" style="width:100%;margin-bottom:6px">'+
        '<select id="prn-drv" style="width:100%;margin-bottom:6px">'+drvOpts+'</select>'+
        '<div id="prn-ip-extra" class="hidden" style="margin:6px 0;padding:8px;border:1px solid #334155;border-radius:6px;background:rgba(15,23,42,.5)"></div>'+
        '<label class="meta" style="display:block;margin-bottom:6px"><input type="checkbox" id="prn-ip-def"> Сделать по умолчанию</label>'+
        '<button class="btn ok" onclick="connectIPPrinter()">Установить по IP</button>'+
      '</div>'+
    '</div>';
}
async function prnAct(name,action,shareName){
  const out = document.getElementById('prn-out'); out.classList.remove('hidden'); out.textContent = 'Выполняется...';
  const r = await fetch('/admin/api/printers/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,name,action,share_name:shareName||''})});
  const d = await r.json().catch(()=>({output:'Ошибка'}));
  out.textContent = d.output || 'Готово';
  setTimeout(loadPrinters, 800);
}
function prnShare(name){
  const sn = prompt('Имя общего доступа (латиницей без пробелов):', name.replace(/[^a-zA-Z0-9_-]/g,''));
  if(sn===null) return;
  prnAct(name, 'share', sn);
}
async function discoverPrinters(){
  const h = document.getElementById('prn-host').value.trim(); if(!h) return;
  const box = document.getElementById('prn-disc-list'); box.innerHTML = '<span class="meta">Поиск общих принтеров на '+esc(h)+'...</span>';
  const r = await fetch('/admin/api/printers/discover?id='+encodeURIComponent(curClientID)+'&host='+encodeURIComponent(h));
  const d = await r.json().catch(()=>({shares:[],raw:'Ошибка'}));
  if(d.shares && d.shares.length){
    box.innerHTML = d.shares.map(s=>'<button class="pill" onclick="document.getElementById(\'prn-unc\').value=\''+esc(s.unc.replace(/\\/g,'\\\\'))+'\'">'+esc(s.share)+'</button> ').join('');
  } else {
    box.innerHTML = '<span class="meta">Принтеры не найдены ('+esc(d.raw||'пусто')+')</span>';
  }
}
async function connectUNCPrinter(){
  const unc = document.getElementById('prn-unc').value.trim(); if(!unc) return alert('Укажите путь \\\\IP\\Имя');
  const out = document.getElementById('prn-out'); out.classList.remove('hidden'); out.textContent = 'Подключение '+unc+'...';
  const r = await fetch('/admin/api/printers/connect',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({
    id:curClientID, mode:'unc', unc, user:document.getElementById('prn-u').value.trim(), pass:document.getElementById('prn-p').value, make_default:document.getElementById('prn-unc-def').checked
  })});
  const d = await r.json().catch(()=>({output:'Ошибка'}));
  out.textContent = d.output || 'Готово';
  setTimeout(loadPrinters, 1000);
}
let prnProbedModel = '';
let prnTempDir = '';
async function finishIPConnect(ip, name, driver, tempDir){
  const out = document.getElementById('prn-out'); out.classList.remove('hidden'); out.textContent = 'Установка '+name+' ('+driver+')...';
  const r = await fetch('/admin/api/printers/connect',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({
    id:curClientID, mode:'tcpip', ip, name, driver, temp_dir:tempDir||'', make_default:document.getElementById('prn-ip-def').checked
  })});
  if(!r.ok){ out.textContent = 'Ошибка: ' + await r.text(); return; }
  const d = await r.json().catch(()=>({output:'Ошибка',ok:false}));
  out.textContent = d.output || 'Готово';
  prnTempDir = '';
  if(d.ok) setTimeout(loadPrinters, 1200);
}
async function connectIPPrinter(){
  const ip = document.getElementById('prn-ip').value.trim();
  let name = document.getElementById('prn-name').value.trim();
  const driver = document.getElementById('prn-drv').value;
  if(!ip) return alert('Укажите IP принтера');
  const extra = document.getElementById('prn-ip-extra');
  if(driver){
    if(!name) name = driver;
    extra.classList.add('hidden');
    return finishIPConnect(ip, name, driver, '');
  }
  const out = document.getElementById('prn-out'); out.classList.remove('hidden'); out.textContent = 'Опрос принтера '+ip+' и поиск драйвера на ПК...';
  const pr = await fetch('/admin/api/printers/probe',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,ip})});
  if(!pr.ok){ out.textContent = 'Ошибка опроса: ' + await pr.text(); return; }
  const p = await pr.json();
  prnProbedModel = p.model || '';
  if(!name && prnProbedModel){
    name = prnProbedModel;
    document.getElementById('prn-name').value = name;
  }
  if(p.matched_driver){
    extra.classList.add('hidden');
    if(!name) name = p.matched_driver;
    out.textContent = (prnProbedModel ? 'Модель: '+prnProbedModel+'. ' : '') + 'Найден драйвер: '+p.matched_driver+'. Установка...';
    return finishIPConnect(ip, name, p.matched_driver, '');
  }
  out.textContent = 'Подходящий драйвер на ПК не найден.' + (prnProbedModel ? ' Модель принтера: '+prnProbedModel : '');
  extra.classList.remove('hidden');
  extra.innerHTML =
    '<div class="meta" style="margin-bottom:6px">Драйвер не найден автоматически'+(prnProbedModel?' (модель: <b>'+esc(prnProbedModel)+'</b>)':'')+
    '. Загрузите пакет драйвера (<code>.zip</code> или <code>.inf</code>) напрямую на ПК или выберите вручную из списка выше:</div>'+
    '<div class="toolbar" style="margin:0 0 6px"><input type="file" id="prn-drv-file" accept=".zip,.inf" style="flex:1;min-width:0"><button class="btn primary" onclick="uploadDriverForIP()">Загрузить драйвер</button></div>'+
    '<div id="prn-inf-pick"></div>';
}
async function uploadDriverForIP(){
  const ip = document.getElementById('prn-ip').value.trim();
  const inp = document.getElementById('prn-drv-file');
  if(!inp || !inp.files || !inp.files[0]) return alert('Выберите .zip или .inf файл драйвера');
  const out = document.getElementById('prn-out'); out.classList.remove('hidden'); out.textContent = 'Передача драйвера на ПК и установка в DriverStore (pnputil)...';
  const fd = new FormData();
  fd.append('id', curClientID);
  fd.append('model', prnProbedModel || document.getElementById('prn-name').value.trim());
  fd.append('file', inp.files[0]);
  const r = await fetch('/admin/api/printers/driver-upload',{method:'POST',body:fd});
  if(!r.ok){ out.textContent = 'Ошибка загрузки драйвера: ' + await r.text(); return; }
  const d = await r.json();
  prnTempDir = d.temp_dir || '';
  const names = d.driver_names || [];
  let name = document.getElementById('prn-name').value.trim() || prnProbedModel || d.recommended_driver || ('Printer_'+ip);
  document.getElementById('prn-name').value = name;
  if(names.length === 0){
    out.textContent = 'Драйвер добавлен в DriverStore, но имена моделей из .inf не извлечены:\n' + (d.pnputil_output||'');
    return;
  }
  if(names.length === 1){
    return finishIPConnect(ip, name, names[0], prnTempDir);
  }
  const opts = names.map(n=>'<option value="'+esc(n)+'"'+(n===d.recommended_driver?' selected':'')+'>'+esc(n)+'</option>').join('');
  document.getElementById('prn-inf-pick').innerHTML =
    '<div class="meta" style="margin:6px 0 4px">В .inf найдено моделей: '+names.length+'. Подтвердите драйвер:</div>'+
    '<div class="toolbar" style="margin:0"><select id="prn-inf-drv" style="flex:1;min-width:0">'+opts+'</select>'+
    '<button class="btn ok" onclick="confirmUploadedDriver()">Подтвердить и установить</button></div>';
  out.textContent = 'Драйвер распакован ('+names.length+' моделей). Выберите нужную модель и нажмите «Подтвердить и установить».';
}
function confirmUploadedDriver(){
  const ip = document.getElementById('prn-ip').value.trim();
  const drv = document.getElementById('prn-inf-drv').value;
  let name = document.getElementById('prn-name').value.trim() || prnProbedModel || drv;
  finishIPConnect(ip, name, drv, prnTempDir);
}
async function runLanScan(){
  const out = document.getElementById('lan-out');
  out.innerHTML = '<div class="meta">Сканирование подсети и опрос DHCP (около 5–8 сек)...</div>';
  const r = await fetch('/admin/api/lanscan?id='+encodeURIComponent(curClientID));
  if(!r.ok){ out.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const d = await r.json();
  const dhcps = (d.dhcp_servers||[]).map(x=>'<code>'+esc(x.server)+' → '+esc(x.offered_ip)+'</code>').join(' ') || '<span class="meta">не найдены</span>';
  const rows = (d.hosts||[]).map(h=>{
    const ports = h.ports || [];
    let piv = '';
    if(ports.includes(80)) piv += '<a class="btn primary" style="text-decoration:none" target="_blank" href="/admin/pivot/'+encodeURIComponent(curClientID)+'/http/'+esc(h.ip)+':80/">Открыть :80</a>';
    if(ports.includes(443)) piv += '<a class="btn primary" style="text-decoration:none" target="_blank" href="/admin/pivot/'+encodeURIComponent(curClientID)+'/https/'+esc(h.ip)+':443/">Открыть :443</a>';
    const infoLine = [h.hostname, h.vendor, h.title ? ('«'+h.title+'»') : ''].filter(Boolean).map(esc).join(' · ') || '<span class="meta">—</span>';
    return '<tr><td><strong>'+esc(h.ip)+'</strong><br><span class="meta">'+esc(h.kind||'')+'</span></td><td>'+infoLine+'</td><td class="meta">'+esc(h.mac)+'</td><td>'+esc(ports.join(', '))+'</td><td>'+piv+'</td></tr>';
  }).join('');
  out.innerHTML = '<div style="margin-bottom:10px"><b>Подсеть:</b> '+esc(d.subnet)+' · <b>Найдено:</b> '+(d.hosts||[]).length+' · <b>DHCP-серверы:</b> '+dhcps+'</div>'+
    '<div class="table-scroll"><table><thead><tr><th>IP / Тип</th><th>Имя · Производитель · Веб</th><th>MAC</th><th>Порты</th><th>Веб-доступ (Pivot)</th></tr></thead><tbody>'+rows+'</tbody></table></div>';
}
function renderPivotTab(){
  document.getElementById('dev-body').innerHTML = '<div class="meta" style="margin-bottom:10px">Откройте веб-интерфейс любого роутера, принтера или камеры из локальной сети этого ПК через защищённый туннель:</div>'+
    '<div class="toolbar"><select id="piv-scheme"><option value="http">http</option><option value="https">https</option></select>'+
    '<input type="text" id="piv-host" value="192.168.1.1:80" placeholder="192.168.1.1:80">'+
    '<button class="btn primary" onclick="window.open(\'/admin/pivot/\'+encodeURIComponent(curClientID)+\'/\'+document.getElementById(\'piv-scheme\').value+\'/\'+document.getElementById(\'piv-host\').value+\'/\',\'_blank\')">Открыть в новой вкладке</button></div>';
}
async function loadEvents(logName){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="toolbar"><button class="pill '+(logName==='System'?'active':'')+'" onclick="loadEvents(\'System\')">System</button><button class="pill '+(logName==='Application'?'active':'')+'" onclick="loadEvents(\'Application\')">Application</button></div><div class="meta">Загрузка журнала '+esc(logName)+'...</div>';
  const r = await fetch('/admin/api/events?id='+encodeURIComponent(curClientID)+'&log='+encodeURIComponent(logName));
  if(!r.ok){ b.innerHTML += '<pre>'+esc(await r.text())+'</pre>'; return; }
  const rows = await r.json();
  b.innerHTML = '<div class="toolbar"><button class="pill '+(logName==='System'?'active':'')+'" onclick="loadEvents(\'System\')">System</button><button class="pill '+(logName==='Application'?'active':'')+'" onclick="loadEvents(\'Application\')">Application</button></div>'+
    '<div class="table-scroll"><table><thead><tr><th>Время</th><th>Уровень</th><th>Источник</th><th>ID</th><th>Сообщение</th></tr></thead><tbody>'+
    (rows.length ? rows.map(e=>'<tr><td class="meta">'+esc(e.Time)+'</td><td>'+esc(e.Level)+'</td><td>'+esc(e.Source)+'</td><td>'+e.Id+'</td><td class="meta">'+esc((e.Message||'').slice(0,220))+'</td></tr>').join('') : '<tr><td colspan="5" class="meta">Ошибок не найдено</td></tr>')+
    '</tbody></table></div>';
}
async function loadCharts(){
  const b = document.getElementById('dev-body');
  b.innerHTML = '<div class="meta">Загрузка истории за 24ч...</div>';
  const r = await fetch('/admin/api/metrics?id='+encodeURIComponent(curClientID));
  if(!r.ok){ b.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const pts = await r.json();
  if(!pts.length){ b.innerHTML = '<div class="meta">Пока недостаточно точек телеметрии (обновляется раз в минуту).</div>'; return; }

  const drawSVG = (key, color, label, unit, maxVal) => {
    const W=760, H=130, pad=24;
    const vals = pts.map(p=>p[key]||0);
    const scaleMax = maxVal || Math.max(100, ...vals);
    const coords = pts.map((p,i)=>{
      const x = pts.length===1 ? W/2 : pad + (i/(pts.length-1))*(W-2*pad);
      const y = H - pad - (Math.min(scaleMax,Math.max(0,p[key]||0))/scaleMax)*(H-2*pad);
      return x.toFixed(1)+','+y.toFixed(1);
    }).join(' ');
    const last = vals[vals.length-1].toFixed(1);
    return '<div style="margin-bottom:14px"><strong>'+label+' (сейчас: '+last+unit+')</strong>'+
      '<svg viewBox="0 0 '+W+' '+H+'" style="width:100%;height:140px;background:#0b1220;border:1px solid #334155;border-radius:8px;margin-top:6px">'+
      '<line x1="'+pad+'" y1="'+(H-pad)+'" x2="'+(W-pad)+'" y2="'+(H-pad)+'" stroke="#334155"/>'+
      '<line x1="'+pad+'" y1="'+pad+'" x2="'+(W-pad)+'" y2="'+pad+'" stroke="#1e293b" stroke-dasharray="4"/>'+
      '<polyline fill="none" stroke="'+color+'" stroke-width="2" points="'+coords+'"/>'+
      '</svg></div>';
  };
  const bars = pts.slice(-120).map(p=>'<div title="'+new Date(p.time).toLocaleString('ru-RU')+': '+(p.online?'Онлайн':'Офлайн')+'" style="flex:1;height:18px;background:'+(p.online?'#22c55e':'#ef4444')+'"></div>').join('');
  b.innerHTML = '<div class="toolbar"><button class="btn primary" onclick="pingNow()">Замерить пинг сейчас</button><span id="ping-res" class="meta"></span></div>' +
    drawSVG('cpu_percent','#38bdf8','Загрузка CPU','%',100) +
    drawSVG('ram_percent','#a855f7','Использование ОЗУ','%',100) +
    drawSVG('latency_ms','#facc15','Задержка канала (RTT)',' мс',0) +
    '<div><strong>Лента доступности (последние '+Math.min(pts.length,120)+' интервалов)</strong><div style="display:flex;gap:1px;margin-top:6px;border-radius:6px;overflow:hidden">'+bars+'</div></div>';
}
async function pingNow(){
  const el = document.getElementById('ping-res'); el.textContent = 'Замер...';
  const r = await fetch('/admin/api/ping?id='+encodeURIComponent(curClientID));
  if(!r.ok){ el.textContent = 'Ошибка'; return; }
  const d = await r.json();
  el.textContent = 'RTT: ' + d.latency_ms + ' мс';
  loadClients();
}

let vncRFB = null, vncFast = true, vncTouchpad = ('ontouchstart' in window || navigator.maxTouchPoints > 0), vncDrag = false, vncFS = false;
let vncCurX = 120, vncCurY = 120, vncTouchInited = false;

async function openVNC(id,name){
  curClientID = id; curClientName = name;
  document.getElementById('vnc-title').textContent = 'Экран: ' + name;
  document.getElementById('vnc-modal').style.display = 'flex';
  const setup = document.getElementById('vnc-setup');
  const scr = document.getElementById('vnc-screen');
  [...scr.children].forEach(ch=>{ if(ch.id!=='vnc-touch-layer' && ch.id!=='vnc-cursor') ch.remove(); });
  setup.classList.add('hidden');
  setup.innerHTML = '<div class="meta">Проверка VNC-сервера (127.0.0.1:5900)...</div>';
  setup.classList.remove('hidden');

  const r = await fetch('/admin/api/vnc/status?id='+encodeURIComponent(id));
  const st = r.ok ? await r.json() : {listening:false};
  if(!st.listening){
    setup.innerHTML = '<div class="toolbar"><span class="meta">На ПК не запущен VNC на 127.0.0.1:5900.</span>'+
      '<input type="text" id="vnc-pass" value="Support1" placeholder="Пароль VNC (6-8 симв.)">'+
      '<button class="btn primary" onclick="installVNC()">Установить TightVNC (только localhost)</button></div><pre id="vnc-inst-out" class="hidden"></pre>';
    return;
  }
  connectNoVNC(id);
}
async function installVNC(){
  const pw = document.getElementById('vnc-pass').value.trim() || 'Support1';
  const out = document.getElementById('vnc-inst-out');
  out.classList.remove('hidden'); out.textContent = 'Скачивание и тихая установка TightVNC...';
  const r = await fetch('/admin/api/vnc/install',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,password:pw})});
  const d = await r.json().catch(()=>({output:'Ошибка'}));
  out.textContent = d.output || 'Готово';
  setTimeout(()=>connectNoVNC(curClientID, pw), 1500);
}
async function connectNoVNC(id, pass){
  const setup = document.getElementById('vnc-setup');
  const scr = document.getElementById('vnc-screen');
  setup.classList.add('hidden');
  const pw = pass || prompt('Введите пароль VNC (если установлен):', 'Support1') || '';
  const mod = await import('https://cdn.jsdelivr.net/npm/@novnc/novnc@1.4.0/core/rfb.js');
  const RFB = mod.default;
  const proto = location.protocol==='https:' ? 'wss://' : 'ws://';
  vncRFB = new RFB(scr, proto + location.host + '/admin/ws-vnc?id=' + encodeURIComponent(id), {credentials:{password:pw}});
  vncRFB.scaleViewport = true;
  vncRFB.showDotCursor = true;
  applyVNCQuality();
  initVNCTouchpad();
  updateVNCTouchUI();
}
function applyVNCQuality(){
  if(!vncRFB) return;
  vncRFB.qualityLevel = vncFast ? 2 : 7;
  vncRFB.compressionLevel = vncFast ? 6 : 2;
  document.getElementById('vnc-qual-btn').textContent = vncFast ? '⚡ Быстро' : '🎨 Чётко';
}
function toggleVNCQuality(){ vncFast = !vncFast; applyVNCQuality(); }
function toggleVNCTouchMode(){ vncTouchpad = !vncTouchpad; updateVNCTouchUI(); }
function updateVNCTouchUI(){
  const layer = document.getElementById('vnc-touch-layer');
  const cur = document.getElementById('vnc-cursor');
  const btn = document.getElementById('vnc-mode-btn');
  layer.style.display = vncTouchpad ? 'block' : 'none';
  cur.style.display = vncTouchpad ? 'block' : 'none';
  btn.textContent = vncTouchpad ? '🖱 Тачпад' : '👆 Прямой';
  if(vncTouchpad) moveVNCCursor(0,0);
}
function vncCanvas(){ return document.querySelector('#vnc-screen canvas'); }
function moveVNCCursor(dx,dy){
  const scr = document.getElementById('vnc-screen');
  const r = scr.getBoundingClientRect();
  vncCurX = Math.max(2, Math.min(r.width-4, vncCurX + dx));
  vncCurY = Math.max(2, Math.min(r.height-4, vncCurY + dy));
  const cur = document.getElementById('vnc-cursor');
  cur.style.left = vncCurX + 'px';
  cur.style.top = vncCurY + 'px';
  const cv = vncCanvas();
  if(cv) cv.dispatchEvent(new MouseEvent('mousemove',{clientX:r.left+vncCurX, clientY:r.top+vncCurY, bubbles:true}));
}
function dispatchVNCClick(btnCode){
  const scr = document.getElementById('vnc-screen');
  const cv = vncCanvas(); if(!cv) return;
  const r = scr.getBoundingClientRect();
  const cx = r.left + vncCurX, cy = r.top + vncCurY;
  cv.dispatchEvent(new MouseEvent('mousemove',{clientX:cx,clientY:cy,bubbles:true}));
  cv.dispatchEvent(new MouseEvent('mousedown',{clientX:cx,clientY:cy,button:btnCode,buttons:btnCode===2?2:1,bubbles:true}));
  setTimeout(()=>cv.dispatchEvent(new MouseEvent('mouseup',{clientX:cx,clientY:cy,button:btnCode,buttons:0,bubbles:true})), 35);
}
function sendVNCRightClick(){ dispatchVNCClick(2); }
function toggleVNCDrag(){
  vncDrag = !vncDrag;
  const btn = document.getElementById('vnc-drag-btn');
  btn.classList.toggle('primary', vncDrag);
  const scr = document.getElementById('vnc-screen');
  const cv = vncCanvas(); if(!cv) return;
  const r = scr.getBoundingClientRect();
  const cx = r.left + vncCurX, cy = r.top + vncCurY;
  cv.dispatchEvent(new MouseEvent(vncDrag?'mousedown':'mouseup',{clientX:cx,clientY:cy,button:0,buttons:vncDrag?1:0,bubbles:true}));
}
function initVNCTouchpad(){
  if(vncTouchInited) return;
  vncTouchInited = true;
  const layer = document.getElementById('vnc-touch-layer');
  let lastX=0, lastY=0, startX=0, startY=0, moved=false, startTime=0, lpTimer=null, lastTap=0, twoFingerY=0;
  layer.addEventListener('touchstart', e=>{
    e.preventDefault();
    if(e.touches.length===2){
      clearTimeout(lpTimer);
      twoFingerY = (e.touches[0].clientY + e.touches[1].clientY)/2;
      return;
    }
    if(e.touches.length!==1) return;
    const t = e.touches[0];
    lastX = startX = t.clientX; lastY = startY = t.clientY;
    moved = false; startTime = Date.now();
    clearTimeout(lpTimer);
    lpTimer = setTimeout(()=>{ if(!moved){ dispatchVNCClick(2); moved=true; } }, 480);
  }, {passive:false});
  layer.addEventListener('touchmove', e=>{
    e.preventDefault();
    if(e.touches.length===2){
      const cy = (e.touches[0].clientY + e.touches[1].clientY)/2;
      const dy = cy - twoFingerY; twoFingerY = cy;
      const cv = vncCanvas(), scr = document.getElementById('vnc-screen');
      if(cv){ const r = scr.getBoundingClientRect(); cv.dispatchEvent(new WheelEvent('wheel',{clientX:r.left+vncCurX,clientY:r.top+vncCurY,deltaY:-dy*2.5,bubbles:true})); }
      return;
    }
    if(e.touches.length!==1) return;
    const t = e.touches[0];
    const dx = t.clientX - lastX, dy = t.clientY - lastY;
    lastX = t.clientX; lastY = t.clientY;
    if(Math.hypot(t.clientX-startX, t.clientY-startY) > 6){ moved = true; clearTimeout(lpTimer); }
    moveVNCCursor(dx*1.4, dy*1.4);
  }, {passive:false});
  layer.addEventListener('touchend', e=>{
    e.preventDefault();
    clearTimeout(lpTimer);
    if(e.touches.length===0 && !moved && (Date.now()-startTime)<350){
      const now = Date.now();
      dispatchVNCClick(0);
      if(now - lastTap < 300){ setTimeout(()=>dispatchVNCClick(0), 60); }
      lastTap = now;
    }
  }, {passive:false});

  const kb = document.getElementById('vnc-kb-input');
  let composing = false;
  kb.addEventListener('compositionstart', ()=>{ composing = true; });
  kb.addEventListener('compositionend', e=>{ composing = false; sendTextToVNC(kb.value); kb.value = ''; });
  kb.addEventListener('input', ()=>{ if(!composing && kb.value){ sendTextToVNC(kb.value); kb.value = ''; } });
  kb.addEventListener('keydown', e=>{
    if(e.key==='Backspace' && !kb.value){ e.preventDefault(); sendSpecialKey(0xFF08); }
    else if(e.key==='Enter'){ e.preventDefault(); sendSpecialKey(0xFF0D); }
  });
}
function sendTextToVNC(str){
  if(!vncRFB || !str) return;
  for(const ch of str){
    const cp = ch.codePointAt(0);
    const ks = cp < 0x100 ? cp : (0x01000000 | cp);
    vncRFB.sendKey(ks, null, true);
    vncRFB.sendKey(ks, null, false);
  }
}
function sendSpecialKey(ks){ if(vncRFB){ vncRFB.sendKey(ks, null, true); vncRFB.sendKey(ks, null, false); } }
function sendCombo(mod, ks){
  if(!vncRFB) return;
  vncRFB.sendKey(mod, null, true);
  vncRFB.sendKey(ks, null, true);
  vncRFB.sendKey(ks, null, false);
  vncRFB.sendKey(mod, null, false);
}
function toggleVNCKeyboard(){
  const bar = document.getElementById('vnc-kb-bar');
  const inp = document.getElementById('vnc-kb-input');
  const show = bar.classList.contains('hidden');
  bar.classList.toggle('hidden', !show);
  if(show) setTimeout(()=>inp.focus(), 50); else inp.blur();
}
function toggleVNCFullscreen(){
  const box = document.getElementById('vnc-modal-box');
  vncFS = !vncFS;
  box.classList.toggle('vnc-modal-fs', vncFS);
  document.getElementById('vnc-fs-btn').textContent = vncFS ? '🗗 Свернуть' : '⛶ Весь экран';
  if(vncFS && box.requestFullscreen){ box.requestFullscreen().catch(()=>{}); }
  else if(!vncFS && document.fullscreenElement){ document.exitFullscreen().catch(()=>{}); }
  setTimeout(()=>{ if(vncRFB) vncRFB.scaleViewport = true; }, 120);
}
function closeVNC(){
  if(document.fullscreenElement){ document.exitFullscreen().catch(()=>{}); }
  document.getElementById('vnc-modal-box').classList.remove('vnc-modal-fs');
  document.getElementById('vnc-kb-bar').classList.add('hidden');
  vncFS = false; vncDrag = false;
  if(vncRFB){ try{vncRFB.disconnect();}catch(e){} vncRFB=null; }
  closeModal('vnc-modal');
}

async function openCLIModal(){
  openModal('cli-modal');
  document.getElementById('cli-new-box').classList.add('hidden');
  await loadCLITokens();
}
async function loadCLITokens(){
  const r = await fetch('/admin/api/cli-tokens');
  const list = r.ok ? await r.json() : [];
  const tb = document.getElementById('cli-tok-body');
  if(!list.length){ tb.innerHTML = '<tr><td colspan="4" class="meta">Токенов пока нет</td></tr>'; return; }
  tb.innerHTML = list.map(t=>'<tr><td><strong>'+esc(t.name)+'</strong><br><span class="meta">'+esc(t.id)+'</span></td>'+
    '<td class="meta">'+esc((t.created_at||'').slice(0,19).replace('T',' '))+'</td>'+
    '<td class="meta">'+(t.last_used_at ? esc(t.last_used_at.slice(0,19).replace('T',' ')) : '—')+'</td>'+
    '<td><button class="btn danger" onclick="revokeCLIToken(\''+esc(t.id)+'\')">Отозвать</button></td></tr>').join('');
}
async function createCLIToken(){
  const name = document.getElementById('cli-tok-name').value.trim() || 'CLI Device';
  const r = await fetch('/admin/api/cli-tokens',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name})});
  if(!r.ok) return alert('Ошибка создания токена');
  const d = await r.json();
  const base = location.origin;
  const macArm = 'curl -fsSL '+base+'/download/support-ctl/darwin-arm64 -o /tmp/support-ctl && chmod +x /tmp/support-ctl && sudo mv /tmp/support-ctl /usr/local/bin/support-ctl && support-ctl login --url '+base+' --token '+d.token+' && support-ctl install-mcp';
  const macInt = 'curl -fsSL '+base+'/download/support-ctl/darwin-amd64 -o /tmp/support-ctl && chmod +x /tmp/support-ctl && sudo mv /tmp/support-ctl /usr/local/bin/support-ctl && support-ctl login --url '+base+' --token '+d.token+' && support-ctl install-mcp';
  const winCmd = '$d="$env:LOCALAPPDATA\\support-ctl"; mkdir $d -Force|Out-Null; irm '+base+'/download/support-ctl/windows-amd64.exe -OutFile "$d\\support-ctl.exe"; [Environment]::SetEnvironmentVariable("Path", $env:Path+";$d", "User"); & "$d\\support-ctl.exe" login --url '+base+' --token '+d.token+'; & "$d\\support-ctl.exe" install-mcp';
  const box = document.getElementById('cli-new-box');
  box.classList.remove('hidden');
  box.innerHTML = '<div style="margin-bottom:6px"><b>Токен для '+esc(name)+':</b> <code>'+esc(d.token)+'</code> <span class="meta">(сохраните — повторно не показывается)</span></div>'+
    '<div class="meta" style="margin:6px 0 2px">macOS (Apple Silicon M1–M4): <button class="btn" onclick="copyText(\''+esc(macArm)+'\',this)">Копировать</button></div><pre style="margin:0 0 6px;white-space:pre-wrap">'+esc(macArm)+'</pre>'+
    '<div class="meta" style="margin:6px 0 2px">macOS (Intel): <button class="btn" onclick="copyText(\''+esc(macInt)+'\',this)">Копировать</button></div><pre style="margin:0 0 6px;white-space:pre-wrap">'+esc(macInt)+'</pre>'+
    '<div class="meta" style="margin:6px 0 2px">Windows (PowerShell): <button class="btn" onclick="copyText(\''+esc(winCmd.replace(/\\/g,'\\\\'))+'\',this)">Копировать</button></div><pre style="margin:0;white-space:pre-wrap">'+esc(winCmd)+'</pre>';
  document.getElementById('cli-tok-name').value = '';
  await loadCLITokens();
}
async function revokeCLIToken(id){
  if(!confirm('Отозвать токен? Устройство сразу потеряет доступ.')) return;
  await fetch('/admin/api/cli-tokens?id='+encodeURIComponent(id),{method:'DELETE'});
  await loadCLITokens();
}

let andrWS = null, andrDragStart = null, andrLastUrl = null, andrRot = 0;
let andrTouchpad = false, andrCurX = 0.5, andrCurY = 0.5, andrLastMove = null, andrMoved = false;
function openAndroidScreen(id, name){
  curClientID = id; andrRot = 0; andrTouchpad = false;
  document.getElementById('andr-mode-btn').textContent = '🖱 Прямой тап';
  document.getElementById('andr-cursor').style.display = 'none';
  document.getElementById('andr-scr-title').textContent = 'Экран Android: ' + name;
  const img = document.getElementById('andr-img');
  img.removeAttribute('src');
  openModal('andr-screen-modal');
  const proto = location.protocol==='https:' ? 'wss://' : 'ws://';
  andrWS = new WebSocket(proto + location.host + '/admin/ws-android-screen?id=' + encodeURIComponent(id));
  andrWS.binaryType = 'blob';
  andrWS.onopen = ()=> andrSetQual();
  andrWS.onmessage = ev => {
    const url = URL.createObjectURL(ev.data);
    img.src = url;
    if(andrLastUrl) URL.revokeObjectURL(andrLastUrl);
    andrLastUrl = url;
  };
  img.oncontextmenu = e => { e.preventDefault(); andrKey('back'); };
  img.onpointerdown = e => {
    if(e.button === 2) return;
    const r = img.getBoundingClientRect();
    andrDragStart = {x:(e.clientX-r.left)/r.width, y:(e.clientY-r.top)/r.height, t:Date.now()};
    andrLastMove = {x:e.clientX, y:e.clientY};
    andrMoved = false;
  };
  img.onpointermove = e => {
    if(!andrTouchpad || !andrLastMove) return;
    const r = img.getBoundingClientRect();
    const dx = e.clientX - andrLastMove.x, dy = e.clientY - andrLastMove.y;
    if(Math.hypot(dx, dy) > 3) andrMoved = true;
    andrLastMove = {x:e.clientX, y:e.clientY};
    andrCurX = Math.max(0.01, Math.min(0.99, andrCurX + dx / Math.max(100, r.width)));
    andrCurY = Math.max(0.01, Math.min(0.99, andrCurY + dy / Math.max(100, r.height)));
    updateAndrCursor();
  };
  img.onpointerup = e => {
    andrLastMove = null;
    if(!andrDragStart || !andrWS || andrWS.readyState!==1) return;
    if(andrTouchpad){
      if(!andrMoved) andrWS.send(JSON.stringify({type:'tap', x:andrCurX, y:andrCurY}));
      andrDragStart = null;
      return;
    }
    const r = img.getBoundingClientRect();
    const x2 = (e.clientX-r.left)/r.width, y2 = (e.clientY-r.top)/r.height;
    const dist = Math.hypot(x2-andrDragStart.x, y2-andrDragStart.y);
    if(dist < 0.025){
      andrWS.send(JSON.stringify({type:'tap', x:x2, y:y2}));
    } else {
      andrWS.send(JSON.stringify({type:'swipe', x1:andrDragStart.x, y1:andrDragStart.y, x2, y2, duration:Math.min(800, Math.max(150, Date.now()-andrDragStart.t))}));
    }
    andrDragStart = null;
  };
}
function updateAndrCursor(){
  const img = document.getElementById('andr-img'), cur = document.getElementById('andr-cursor'), wrap = document.getElementById('andr-scr-wrap');
  const ir = img.getBoundingClientRect(), wr = wrap.getBoundingClientRect();
  cur.style.display = 'block';
  cur.style.left = (ir.left - wr.left + andrCurX * ir.width) + 'px';
  cur.style.top = (ir.top - wr.top + andrCurY * ir.height) + 'px';
}
function toggleAndrTouchMode(){
  andrTouchpad = !andrTouchpad;
  document.getElementById('andr-mode-btn').textContent = andrTouchpad ? '🖱 Тачпад (AnyDesk)' : '🖱 Прямой тап';
  if(andrTouchpad) updateAndrCursor(); else document.getElementById('andr-cursor').style.display = 'none';
}
function toggleAndrFullscreen(){
  const m = document.querySelector('#andr-screen-modal .modal');
  if(document.fullscreenElement) document.exitFullscreen().catch(()=>{});
  else if(m.requestFullscreen) m.requestFullscreen().catch(()=>{});
}
document.addEventListener('keydown', e => {
  const m = document.getElementById('andr-screen-modal');
  if(!m || m.style.display!=='flex' || document.activeElement===document.getElementById('andr-txt')) return;
  const map = {Escape:'back', ArrowUp:'dpad_up', ArrowDown:'dpad_down', ArrowLeft:'dpad_left', ArrowRight:'dpad_right', Enter:'dpad_center'};
  if(map[e.key]){ e.preventDefault(); andrKey(map[e.key]); }
});
function andrSetQual(){
  if(!andrWS || andrWS.readyState!==1) return;
  const [fps, quality] = document.getElementById('andr-qual').value.split(',').map(Number);
  andrWS.send(JSON.stringify({type:'screen_config', fps, quality, rotation:andrRot}));
}
function andrRotate(){ andrRot = (andrRot + 90) % 360; andrSetQual(); }
function andrKey(k){ if(andrWS && andrWS.readyState===1) andrWS.send(JSON.stringify({type:'key', key:k})); }
function andrSendText(){
  const inp = document.getElementById('andr-txt');
  if(andrWS && andrWS.readyState===1 && inp.value){
    andrWS.send(JSON.stringify({type:'text', text:inp.value}));
    inp.value = '';
  }
}
function closeAndroidScreen(){
  if(andrWS){ try{andrWS.close();}catch(e){} andrWS=null; }
  if(andrLastUrl){ URL.revokeObjectURL(andrLastUrl); andrLastUrl=null; }
  closeModal('andr-screen-modal');
}

function toggleWifiPass(id, btn){
  const el = document.getElementById(id); if(!el) return;
  if(el.textContent === '••••••••'){ el.textContent = el.dataset.p; if(btn) btn.textContent = '🙈 Скрыть'; }
  else { el.textContent = '••••••••'; if(btn) btn.textContent = '👁 Показать'; }
}
function switchAndrTab(t, btn){
  document.querySelectorAll('#andr-panel-modal .tab').forEach(b=>b.classList.remove('active'));
  if(btn) btn.classList.add('active');
  ['actions','apps','net','logs'].forEach(k=>{
    document.getElementById('andr-tab-'+k).classList.toggle('hidden', k!==t);
  });
  if(t==='apps') loadAndrPackages();
}
function openAndroidPanel(id, name){
  curClientID = id;
  document.getElementById('andr-pan-title').textContent = 'Панель Android: ' + name;
  const c = clientsData.find(x=>x.id===id) || {};
  const t = c.telemetry || {}, inv = c.inventory || {};
  document.getElementById('andr-info-box').innerHTML =
    '<b>Сетевые параметры и устройство</b><div class="meta" style="color:var(--text);margin-top:6px;line-height:1.6">' +
    'Модель: <b>'+esc(inv.model||c.name)+'</b> · ОС: <b>'+esc(t.os_version||'Android')+'</b> · Агент: <b>v'+esc(t.agent_version||'?')+'</b> · Тип сети: <b>'+esc(t.net_type||'—')+'</b><br>'+
    'Локальный IP: <code>'+esc(inv.local_ips||'—')+'</code>'+(t.net_mask?' · Маска: <code>'+esc(t.net_mask)+'</code>':'')+' · Шлюз: <code>'+esc(t.gateway||'—')+'</code> · DNS: <code>'+esc(t.dns_servers||'—')+'</code><br>'+
    'Внешний IP: <code>'+esc(c.remote_ip||'—')+'</code> · MAC: <code>'+esc(t.mac_addr||'—')+'</code>' +
    (t.wifi_ssid ? (' · Wi-Fi: <b>'+esc(t.wifi_ssid)+'</b> ('+(t.wifi_rssi||'')+' dBm)') : '') +
    (t.wifi_pass ? (' · Пароль Wi-Fi: <code id="andr-wpass" data-p="'+esc(t.wifi_pass)+'">••••••••</code> <button class="btn" onclick="toggleWifiPass(\'andr-wpass\',this)">👁</button> <button class="btn" onclick="copyText(document.getElementById(\'andr-wpass\').dataset.p,this)">📋</button>') : '') +
    (t.link_speed_mbps ? (' · Линк: '+t.link_speed_mbps+' Мбит/с') : '') +
    (t.foreground_app ? ('<br>Активное приложение: <code>'+esc(t.foreground_app)+'</code>') : '') +
    '</div>';
  document.getElementById('andr-shell-out').classList.add('hidden');
  document.getElementById('andr-log-out').classList.add('hidden');
  document.getElementById('andr-lan-out').innerHTML = '';
  document.getElementById('andr-apk-out').textContent = '';
  document.getElementById('andr-dev-out').textContent = '';
  switchAndrTab('actions', document.querySelector('#andr-panel-modal .tab'));
  openModal('andr-panel-modal');
}
async function runAndrLanScan(){
  const box = document.getElementById('andr-lan-out');
  box.innerHTML = '<span class="meta">Сканирование подсети с Android (около 3–8 сек)...</span>';
  const r = await fetch('/admin/api/android/lanscan?id='+encodeURIComponent(curClientID));
  if(!r.ok){ box.innerHTML = '<span style="color:#f87171">'+esc(await r.text())+'</span>'; return; }
  const d = await r.json();
  const rows = (d.hosts||[]).map(h=>'<tr><td><strong>'+esc(h.ip)+'</strong></td><td>'+esc(h.hostname||'—')+'</td><td class="meta">'+esc((h.ports||[]).join(', '))+'</td></tr>').join('');
  box.innerHTML = '<div class="meta" style="margin-bottom:6px">Подсеть: <b>'+esc(d.subnet)+'</b> · Найдено: <b>'+(d.hosts||[]).length+'</b></div>'+
    '<table><thead><tr><th>IP</th><th>Имя</th><th>Порты</th></tr></thead><tbody>'+(rows||'<tr><td colspan="3" class="meta">Ничего не найдено</td></tr>')+'</tbody></table>';
}
async function andrDevAct(action){
  const out = document.getElementById('andr-dev-out');
  if(out) out.textContent = 'Выполняется...';
  const r = await fetch('/admin/api/android/device-action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,action})});
  if(!r.ok){
    const msg = await r.text();
    if(out) out.textContent = 'Ошибка: ' + msg + (msg.includes('unknown action') ? ' (нажмите «🔄 Обновить агент с сервера»)' : '');
    return;
  }
  const d = await r.json().catch(()=>({output:'Готово'}));
  if(out) out.textContent = d.output || 'Готово';
}
async function andrAppAct(pkg, action){
  if(action==='uninstall' && !confirm('Удалить приложение '+pkg+'?')) return;
  const out = document.getElementById('andr-dev-out');
  out.textContent = action+': '+pkg+'...';
  const r = await fetch('/admin/api/android/app-action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,package:pkg,action})});
  if(!r.ok){
    const msg = await r.text();
    out.textContent = 'Ошибка: ' + msg + (msg.includes('unknown action') ? ' (нажмите «🔄 Обновить агент с сервера»)' : '');
    return;
  }
  const d = await r.json().catch(()=>({output:'Готово'}));
  out.textContent = d.output || 'Готово';
  if(action==='uninstall') setTimeout(loadAndrPackages, 1500);
}
async function loadAndrLogcat(){
  const out = document.getElementById('andr-log-out');
  out.classList.remove('hidden'); out.textContent = 'Загрузка logcat...';
  const r = await fetch('/admin/api/android/logcat?id='+encodeURIComponent(curClientID));
  if(!r.ok){
    const msg = await r.text();
    out.textContent = 'Ошибка: ' + msg + (msg.includes('unknown action') ? ' (нажмите «🔄 Обновить агент с сервера»)' : '');
    return;
  }
  const d = await r.json().catch(()=>({output:'Пусто'}));
  out.textContent = d.output || 'Пусто';
}
async function runAndrShell(){
  const cmd = document.getElementById('andr-cmd').value.trim(); if(!cmd) return;
  const out = document.getElementById('andr-shell-out');
  out.classList.remove('hidden'); out.textContent = 'Выполняется...';
  const r = await fetch('/admin/api/bulk',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({ids:[curClientID],command:cmd})});
  const d = await r.json().catch(()=>[]);
  out.textContent = (d[0] && (d[0].output || d[0].error)) || 'Пусто';
}
async function loadAndrPackages(){
  const box = document.getElementById('andr-pkg-list');
  box.innerHTML = '<span class="meta">Загрузка...</span>';
  const r = await fetch('/admin/api/android/packages?id='+encodeURIComponent(curClientID));
  if(!r.ok){ box.innerHTML = '<span style="color:#f87171">'+esc(await r.text())+'</span>'; return; }
  const list = await r.json();
  box.innerHTML = '<table><thead><tr><th>Приложение</th><th>Пакет</th><th>Версия</th><th>Действия</th></tr></thead><tbody>' +
    list.map(p=>'<tr><td>'+esc(p.label)+'</td><td class="meta">'+esc(p.package)+'</td><td class="meta">'+esc(p.version)+'</td>'+
      '<td><button class="btn primary" onclick="andrAppAct(\''+esc(p.package)+'\',\'launch\')" title="Запустить">▶</button>'+
      '<button class="btn" onclick="andrAppAct(\''+esc(p.package)+'\',\'stop\')" title="Остановить">⏹</button>'+
      '<button class="btn" onclick="andrAppAct(\''+esc(p.package)+'\',\'kiosk_on\')" title="Закрепить в киоск-режиме">🔒 Киоск</button>'+
      '<button class="btn" onclick="andrAppAct(\''+esc(p.package)+'\',\'clear_cache\')" title="Очистить кэш">🧹</button>'+
      '<button class="btn danger" onclick="andrAppAct(\''+esc(p.package)+'\',\'uninstall\')" title="Удалить">🗑</button></td></tr>').join('') +
    '</tbody></table>';
}
async function uploadAndInstallAPK(){
  const inp = document.getElementById('andr-apk-file');
  const out = document.getElementById('andr-apk-out');
  if(!inp.files || !inp.files[0]) return alert('Выберите .apk файл');
  out.textContent = 'Загрузка и установка APK...';
  const fd = new FormData();
  fd.append('id', curClientID);
  fd.append('file', inp.files[0]);
  const r = await fetch('/admin/api/android/install-apk',{method:'POST',body:fd});
  if(!r.ok){ out.textContent = 'Ошибка: ' + await r.text(); return; }
  const d = await r.json();
  out.textContent = d.output || 'Готово';
  setTimeout(loadAndrPackages, 2000);
}
async function updateAndrFromServer(){
  const out = document.getElementById('andr-apk-out');
  out.textContent = 'Отправка support-agent.apk с сервера...';
  const r = await fetch('/admin/api/android/update-agent',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({ids:[curClientID]})});
  if(!r.ok){ out.textContent = 'Ошибка: ' + await r.text(); return; }
  const res = await r.json().catch(()=>[]);
  const x = res[0] || {};
  out.textContent = x.error ? ('Ошибка: '+x.error) : (x.output || 'Готово');
  setTimeout(loadAndrPackages, 2000);
}
async function runBulkAPK(){
  const inp = document.getElementById('bulk-apk-file');
  if(!inp.files || !inp.files[0]) return alert('Выберите .apk файл');
  const ids = [...selectedIDs];
  if(!ids.length) return alert('Отметьте галочками Android-устройства');
  const out = document.getElementById('bulk-out');
  out.innerHTML = '<div class="meta">Раскатка APK на '+ids.length+' устройств...</div>';
  const fd = new FormData();
  fd.append('ids', ids.join(','));
  fd.append('file', inp.files[0]);
  const r = await fetch('/admin/api/android/bulk-apk',{method:'POST',body:fd});
  const res = await r.json().catch(()=>[]);
  out.innerHTML = res.map(x=>'<div style="margin-bottom:8px"><b>'+esc(x.name)+'</b>'+(x.error?' <span style="color:#f87171">'+esc(x.error)+'</span>':'')+'<pre>'+(esc(x.output)||'Готово')+'</pre></div>').join('');
}
async function runBulkUpdateAndroidAgent(){
  const ids = [...selectedIDs];
  if(!ids.length) return alert('Отметьте галочками Android-устройства');
  const out = document.getElementById('bulk-out');
  out.innerHTML = '<div class="meta">Обновление агента с сервера на '+ids.length+' устройств...</div>';
  const r = await fetch('/admin/api/android/update-agent',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({ids})});
  const res = await r.json().catch(()=>[]);
  out.innerHTML = res.map(x=>'<div style="margin-bottom:8px"><b>'+esc(x.name)+'</b>'+(x.error?' <span style="color:#f87171">'+esc(x.error)+'</span>':'')+'<pre>'+(esc(x.output)||'Готово')+'</pre></div>').join('');
}

loadClients();
setInterval(()=>{ if(curTab==='clients') loadClients(); }, 5000);
</script>
<div class="modal-bg" id="mk-prov-modal" onclick="if(event.target===this)this.style.display='none'">
  <div class="modal" style="max-width:720px;width:95%">
    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px">
      <h3>📡 Подключить MikroTik (.rsc)</h3>
      <button class="btn" onclick="document.getElementById('mk-prov-modal').style.display='none'">✕</button>
    </div>
    <div style="display:flex;gap:8px;flex-wrap:wrap;margin-bottom:10px">
      <input id="mk-name" class="inp" placeholder="Имя роутера (например Office-MK)" style="flex:1;min-width:180px">
      <select id="mk-ver" class="inp" style="width:200px">
        <option value="v7">RouterOS v7 (WireGuard)</option>
        <option value="v6">RouterOS v6 (OpenVPN)</option>
      </select>
      <button class="btn primary" onclick="genMikroTikRSC()">Сгенерировать .rsc</button>
    </div>
    <div id="mk-cmd-box" style="display:none;margin-bottom:10px">
      <div class="meta" style="margin-bottom:4px">⚡ Одна команда для консоли MikroTik (New Terminal) — ссылка действует 30 мин:</div>
      <div style="display:flex;gap:6px">
        <input id="mk-install-cmd" class="inp" readonly style="flex:1;font-family:monospace;font-size:12px">
        <button class="btn ok" onclick="copyText(document.getElementById('mk-install-cmd').value,this)">📋 Копировать</button>
      </div>
    </div>
    <pre id="mk-rsc-out" style="max-height:320px;overflow:auto;display:none;white-space:pre-wrap"></pre>
    <div id="mk-rsc-btns" style="display:none;gap:8px;margin-top:8px">
      <button class="btn ok" onclick="copyText(document.getElementById('mk-rsc-out').textContent,this)">📋 Копировать скрипт</button>
      <button class="btn" onclick="downloadMikroTikRSC()">⬇ Скачать .rsc</button>
    </div>
  </div>
</div>
<div class="modal-bg" id="mk-panel-modal" onclick="if(event.target===this)this.style.display='none'">
  <div class="modal" style="max-width:1050px;width:96%">
    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px">
      <h3 id="mk-panel-title">📡 MikroTik</h3>
      <button class="btn" onclick="document.getElementById('mk-panel-modal').style.display='none'">✕</button>
    </div>
    <div class="tabs" style="margin-bottom:12px;flex-wrap:wrap" id="mk-tabs">
      <button class="tab active" onclick="switchMkTab('overview',this)">📊 Обзор и 24ч</button>
      <button class="tab" onclick="switchMkTab('ifaces',this)">🔌 Интерфейсы</button>
      <button class="tab" onclick="switchMkTab('clients',this)">👥 Клиенты (DHCP/Wi-Fi)</button>
      <button class="tab" onclick="switchMkTab('wifi',this)">📶 Wi-Fi</button>
      <button class="tab" onclick="switchMkTab('fw',this)">🛡 Firewall / NAT / VPN</button>
      <button class="tab" onclick="switchMkTab('diag',this)">🛠 Диагностика и Логи</button>
      <button class="tab" onclick="switchMkTab('backup',this)">💾 Бэкапы и Система</button>
    </div>

    <div id="mk-tab-overview">
      <div style="display:flex;justify-content:flex-end;margin-bottom:8px">
        <button class="btn ok" onclick="loadMkOverview(true)">🔄 Обновить телеметрию</button>
      </div>
      <div id="mk-kpi-grid" style="display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:8px;margin-bottom:12px"></div>
      <div id="mk-charts-box" style="background:var(--bg);border:1px solid var(--border);border-radius:8px;padding:10px">Загрузка графиков...</div>
    </div>

    <div id="mk-tab-ifaces" style="display:none">
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px">
        <span class="meta">Интерфейсы роутера (VPN управления защищён от отключения)</span>
        <button class="btn" onclick="loadMkIfaces()">🔄 Обновить</button>
      </div>
      <div id="mk-ifaces-box" style="max-height:430px;overflow:auto">Загрузка...</div>
    </div>

    <div id="mk-tab-clients" style="display:none">
      <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;margin-bottom:8px;flex-wrap:wrap">
        <input id="mk-cli-filter" class="inp" placeholder="Фильтр по IP, MAC, имени..." style="max-width:280px" oninput="renderMkClients()">
        <button class="btn" onclick="loadMkClients()">🔄 Обновить список</button>
      </div>
      <div id="mk-clients-box" style="max-height:430px;overflow:auto">Загрузка...</div>
    </div>

    <div id="mk-tab-wifi" style="display:none">
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px">
        <span class="meta">Беспроводные интерфейсы (SSID и пароль применяются сразу)</span>
        <button class="btn" onclick="loadMkWifi()">🔄 Обновить</button>
      </div>
      <div id="mk-wifi-box" style="max-height:430px;overflow:auto">Загрузка...</div>
    </div>

    <div id="mk-tab-fw" style="display:none">
      <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px">
        <span class="meta">Правила NAT, Filter и активные VPN-пиры</span>
        <button class="btn" onclick="loadMkFirewall()">🔄 Обновить</button>
      </div>
      <div id="mk-fw-box" style="max-height:430px;overflow:auto">Загрузка...</div>
    </div>

    <div id="mk-tab-diag" style="display:none">
      <div style="display:flex;gap:6px;flex-wrap:wrap;margin-bottom:8px">
        <input id="mk-diag-target" class="inp" value="1.1.1.1" placeholder="IP или домен" style="width:180px">
        <button class="btn primary" onclick="runMkDiag('ping')">📡 Ping</button>
        <button class="btn" onclick="runMkDiag('traceroute')">🧭 Traceroute</button>
        <button class="btn" onclick="runMkDiag('dns')">🌐 DNS Resolve</button>
        <select id="mk-log-topic" class="inp" style="width:140px">
          <option value="all">Все логи</option>
          <option value="error">error</option>
          <option value="critical">critical</option>
          <option value="wireless">wireless</option>
          <option value="firewall">firewall</option>
          <option value="dhcp">dhcp</option>
        </select>
        <button class="btn" onclick="runMkDiag('logs')">📜 Логи</button>
      </div>
      <div style="display:flex;gap:6px;margin-bottom:8px">
        <input id="mk-cmd" class="inp" placeholder="Произвольная команда RouterOS, например /ip route print" style="flex:1" onkeydown="if(event.key==='Enter')runMikroTikCmd()">
        <button class="btn ok" onclick="runMikroTikCmd()">Выполнить CLI</button>
      </div>
      <pre id="mk-panel-out" style="max-height:360px;overflow:auto;white-space:pre-wrap">Выберите инструмент диагностики или введите команду...</pre>
    </div>

    <div id="mk-tab-backup" style="display:none">
      <div style="display:flex;gap:10px;flex-wrap:wrap;margin-bottom:14px">
        <a id="mk-dl-rsc" class="btn primary" href="#" target="_blank">⬇ Скачать конфиг (.rsc)</a>
        <a id="mk-dl-bak" class="btn ok" href="#" target="_blank">⬇ Скачать полный бэкап (.backup)</a>
        <button class="btn danger" onclick="if(confirm('Перезагрузить роутер? Связь прервётся на 30-60 сек.'))runMikroTikAct('reboot')">🔄 Перезагрузить роутер</button>
      </div>
      <div class="meta">Файл <code>.rsc</code> содержит текстовую конфигурацию (<code>/export terse</code>), а <code>.backup</code> — полный бинарный снимок RouterOS (скачивается по SFTP и сразу удаляется с флеш-памяти роутера).</div>
    </div>
  </div>
</div>
<script>
let mkClientsCache = [];
function openMikroTikModal(){
  document.getElementById('mk-cmd-box').style.display='none';
  document.getElementById('mk-rsc-out').style.display='none';
  document.getElementById('mk-rsc-btns').style.display='none';
  document.getElementById('mk-prov-modal').style.display='flex';
}
async function genMikroTikRSC(){
  const name = document.getElementById('mk-name').value.trim();
  const ros_version = document.getElementById('mk-ver').value;
  const r = await fetch('/admin/api/mikrotik/provision',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name,ros_version})});
  if(!r.ok){ alert('Ошибка: '+await r.text()); return; }
  const d = await r.json();
  document.getElementById('mk-install-cmd').value = d.install_cmd || '';
  document.getElementById('mk-cmd-box').style.display = d.install_cmd ? 'block' : 'none';
  const out = document.getElementById('mk-rsc-out');
  out.textContent = d.script;
  out.style.display = 'block';
  document.getElementById('mk-rsc-btns').style.display = 'flex';
}
function downloadMikroTikRSC(){
  const txt = document.getElementById('mk-rsc-out').textContent;
  const name = (document.getElementById('mk-name').value.trim() || 'mikrotik') + '.rsc';
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([txt],{type:'text/plain'}));
  a.download = name;
  a.click();
}
function fmtBytes(b){
  if(!b) return '0 B';
  const u=['B','KB','MB','GB','TB']; let i=0;
  while(b>=1024 && i<u.length-1){ b/=1024; i++; }
  return b.toFixed(i>1?1:0)+' '+u[i];
}
function openMikroTikPanel(id, name){
  curClientID = id;
  document.getElementById('mk-panel-title').textContent = '📡 ' + name;
  document.getElementById('mk-dl-rsc').href = '/admin/api/mikrotik/backup?type=rsc&id='+encodeURIComponent(id);
  document.getElementById('mk-dl-bak').href = '/admin/api/mikrotik/backup?type=backup&id='+encodeURIComponent(id);
  document.getElementById('mk-panel-modal').style.display = 'flex';
  const firstTab = document.querySelector('#mk-tabs .tab');
  switchMkTab('overview', firstTab);
}
function switchMkTab(tab, btn){
  document.querySelectorAll('#mk-tabs .tab').forEach(b=>b.classList.remove('active'));
  if(btn) btn.classList.add('active');
  ['overview','ifaces','clients','wifi','fw','diag','backup'].forEach(k=>{
    document.getElementById('mk-tab-'+k).style.display = (k===tab)?'block':'none';
  });
  if(tab==='overview') loadMkOverview(false);
  else if(tab==='ifaces') loadMkIfaces();
  else if(tab==='clients') loadMkClients();
  else if(tab==='wifi') loadMkWifi();
  else if(tab==='fw') loadMkFirewall();
}
async function loadMkOverview(refresh){
  const grid = document.getElementById('mk-kpi-grid');
  const ch = document.getElementById('mk-charts-box');
  if(refresh) grid.innerHTML = '<div class="meta">Опрос роутера...</div>';
  const r = await fetch('/admin/api/mikrotik/overview?id='+encodeURIComponent(curClientID)+(refresh?'&refresh=1':''));
  if(!r.ok){ grid.innerHTML='<div class="meta">Ошибка: '+esc(await r.text())+'</div>'; return; }
  const c = await r.json();
  const t = c.telemetry || {};
  const kpis = [
    ['Модель / ОС', (t.board_name||'MikroTik')+'<br><span class="meta">'+esc(t.os_version||'-')+'</span>'],
    ['CPU / ОЗУ', (t.cpu_percent||0).toFixed(0)+'% / '+(t.ram_percent||0).toFixed(0)+'%<br><span class="meta">Аптайм: '+fmtUptime(t.uptime_sec)+'</span>'],
    ['WAN IP / Трафик', esc(t.wan_ip||'-')+'<br><span class="meta">↓'+((t.wan_rx_bps||0)/1e6).toFixed(2)+' / ↑'+((t.wan_tx_bps||0)/1e6).toFixed(2)+' Мбит/с</span>'],
    ['Пинг (VPN / Инет)', (t.latency_ms||0).toFixed(0)+' мс / '+(t.inet_ping_ms||0).toFixed(0)+' мс<br><span class="meta">VPN: '+esc(c.ssh_host||'-')+'</span>'],
    ['Клиенты', 'DHCP: '+(t.dhcp_count||0)+' · Wi-Fi: '+(t.wifi_count||0)+'<br><span class="meta">Диск своб.: '+(t.disk_free_gb||0).toFixed(2)+' ГБ</span>'],
  ];
  grid.innerHTML = kpis.map(x=>'<div class="kv"><b>'+x[0]+'</b><div style="margin-top:4px">'+x[1]+'</div></div>').join('');
  const pts = (c.metrics || []).filter(p=>p.online);
  if(pts.length < 2){ ch.innerHTML = '<div class="meta">Недостаточно точек для графика 24ч (собираются раз в минуту).</div>'; return; }
  const w=760, h=110;
  const line = (vals, maxV, col)=>{
    return '<polyline fill="none" stroke="'+col+'" stroke-width="2" points="'+vals.map((v,i)=>{
      const x = (i/(vals.length-1))*w;
      const y = h - Math.min(1, (v||0)/maxV)*h;
      return x.toFixed(1)+','+y.toFixed(1);
    }).join(' ')+'"/>';
  };
  const maxWan = Math.max(1000000, ...pts.map(p=>Math.max(p.wan_rx_bps||0, p.wan_tx_bps||0)));
  ch.innerHTML = '<div class="meta" style="margin-bottom:4px">CPU (синий) / ОЗУ (фиол.) % · WAN ↓ (зелёный) / ↑ (оранж.) макс '+(maxWan/1e6).toFixed(1)+' Мбит/с</div>'+
    '<svg viewBox="0 0 '+w+' '+h+'" style="width:100%;height:110px;background:#0b1220;border-radius:6px">'+
    line(pts.map(p=>p.cpu_percent),100,'#3b82f6')+
    line(pts.map(p=>p.ram_percent),100,'#a855f7')+
    line(pts.map(p=>p.wan_rx_bps),maxWan,'#10b981')+
    line(pts.map(p=>p.wan_tx_bps),maxWan,'#f59e0b')+
    '</svg>';
}
async function loadMkIfaces(){
  const box = document.getElementById('mk-ifaces-box');
  box.innerHTML = '<div class="meta">Загрузка интерфейсов...</div>';
  const r = await fetch('/admin/api/mikrotik/interfaces?id='+encodeURIComponent(curClientID));
  if(!r.ok){ box.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const items = await r.json();
  box.innerHTML = '<table class="fit-table resp-table" style="font-size:12px"><thead><tr><th>Имя</th><th>Тип</th><th>IP</th><th>MAC</th><th>RX / TX</th><th>Статус</th><th>Действия</th></tr></thead><tbody>'+
    items.map(x=>{
      const prot = (x.name==='wg-support'||x.name==='ovpn-support');
      const st = x.disabled ? '<span class="badge off">Откл</span>' : (x.running ? '<span class="badge on">Up</span>' : '<span class="badge">Down</span>');
      const tog = prot ? '<span class="meta">🔒 VPN</span>' : (x.disabled
        ? '<button class="btn ok" onclick="mkIfaceAct(\''+esc(x.name)+'\',\'enable\')">Вкл</button>'
        : '<button class="btn danger" onclick="if(confirm(\'Отключить интерфейс '+esc(x.name)+'?\'))mkIfaceAct(\''+esc(x.name)+'\',\'disable\')">Выкл</button>');
      return '<tr><td data-label="Имя"><b>'+esc(x.name)+'</b>'+(x.comment?'<br><span class="meta">'+esc(x.comment)+'</span>':'')+'</td><td data-label="Тип">'+esc(x.type)+'</td><td data-label="IP">'+esc(x.ip||'-')+'</td><td data-label="MAC"><code>'+esc(x.mac||'-')+'</code></td><td data-label="Трафик">↓'+fmtBytes(x.rx_byte)+' / ↑'+fmtBytes(x.tx_byte)+'</td><td data-label="Статус">'+st+'</td><td data-label="Действия" style="white-space:nowrap">'+tog+' <button class="btn" onclick="mkIfaceAct(\''+esc(x.name)+'\',\'reset-counters\')">0</button></td></tr>';
    }).join('')+'</tbody></table>';
}
async function mkIfaceAct(name, action){
  const r = await fetch('/admin/api/mikrotik/interfaces/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,name,action})});
  if(!r.ok){ alert(await r.text()); return; }
  loadMkIfaces();
}
async function loadMkClients(){
  const box = document.getElementById('mk-clients-box');
  box.innerHTML = '<div class="meta">Загрузка DHCP, ARP и Wi-Fi клиентов...</div>';
  const r = await fetch('/admin/api/mikrotik/clients?id='+encodeURIComponent(curClientID));
  if(!r.ok){ box.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  mkClientsCache = await r.json();
  renderMkClients();
}
function renderMkClients(){
  const box = document.getElementById('mk-clients-box');
  const q = (document.getElementById('mk-cli-filter').value||'').toLowerCase();
  const list = mkClientsCache.filter(c=>!q || (c.ip||'').includes(q) || (c.mac||'').toLowerCase().includes(q) || (c.hostname||'').toLowerCase().includes(q));
  if(!list.length){ box.innerHTML='<div class="meta">Клиенты не найдены</div>'; return; }
  box.innerHTML = '<table class="fit-table resp-table" style="font-size:12px"><thead><tr><th>IP</th><th>MAC</th><th>Имя</th><th>Интерфейс / Wi-Fi</th><th>Лимит</th><th>Действия</th></tr></thead><tbody>'+
    list.map(c=>{
      const lim = c.rate_limit ? '<span class="badge on">'+esc(c.rate_limit)+'</span>' : '-';
      const blk = c.blocked ? '<button class="btn ok" onclick="mkClientAct(\'unblock\',\''+esc(c.ip)+'\',\''+esc(c.mac)+'\')">Разблок</button>'
                            : '<button class="btn danger" onclick="if(confirm(\'Заблокировать доступ в интернет для '+(c.hostname||c.ip)+'?\'))mkClientAct(\'block\',\''+esc(c.ip)+'\',\''+esc(c.mac)+'\')">🚫</button>';
      const piv = c.ip ? '<a class="btn primary" target="_blank" title="Открыть веб-интерфейс устройства через LAN Pivot" href="/admin/pivot/'+encodeURIComponent(curClientID)+'/http/'+encodeURIComponent(c.ip+':80')+'/">🌐 Pivot</a>' : '';
      return '<tr><td data-label="IP"><b>'+esc(c.ip||'-')+'</b></td><td data-label="MAC"><code>'+esc(c.mac||'-')+'</code></td><td data-label="Имя">'+esc(c.hostname||'-')+(c.dynamic?' <span class="meta">(dyn)</span>':'')+'</td><td data-label="Интерфейс">'+esc(c.interface||'-')+(c.signal?' · '+esc(c.signal):'')+'</td><td data-label="Лимит">'+lim+'</td><td data-label="Действия" style="white-space:nowrap">'+
        (c.dynamic && c.mac ? '<button class="btn" title="Закрепить IP (Make Static)" onclick="mkClientAct(\'make_static\',\''+esc(c.ip)+'\',\''+esc(c.mac)+'\')">📌</button> ' : '')+
        (c.mac ? '<button class="btn" title="Wake-on-LAN" onclick="mkClientAct(\'wol\',\''+esc(c.ip)+'\',\''+esc(c.mac)+'\')">⚡ WoL</button> ' : '')+
        (c.ip ? '<button class="btn" title="Ограничить скорость (например 10M/10M)" onclick="mkClientLimit(\''+esc(c.ip)+'\',\''+esc(c.rate_limit||'')+'\')">🚦</button> ' : '')+
        blk+' '+piv+'</td></tr>';
    }).join('')+'</tbody></table>';
}
async function mkClientAct(action, ip, mac, limit){
  const r = await fetch('/admin/api/mikrotik/clients/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,action,ip,mac,limit:limit||''})});
  if(!r.ok){ alert(await r.text()); return; }
  if(action==='wol') alert('Magic Packet отправлен на '+mac);
  else loadMkClients();
}
function mkClientLimit(ip, cur){
  const val = prompt('Лимит скорости для '+ip+' (формат TX/RX, например 10M/10M, или 0 для снятия):', cur||'10M/10M');
  if(val===null) return;
  mkClientAct('limit', ip, '', val);
}
async function loadMkWifi(){
  const box = document.getElementById('mk-wifi-box');
  box.innerHTML = '<div class="meta">Загрузка Wi-Fi...</div>';
  const r = await fetch('/admin/api/mikrotik/wifi?id='+encodeURIComponent(curClientID));
  if(!r.ok){ box.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const items = await r.json();
  if(!items || !items.length){ box.innerHTML='<div class="meta">Wi-Fi интерфейсы не найдены</div>'; return; }
  box.innerHTML = items.map((w,i)=>'<div class="kv" style="margin-bottom:8px;display:flex;gap:8px;align-items:center;flex-wrap:wrap">'+
    '<b>'+esc(w.name)+'</b> <span class="meta">('+esc(w.mode)+')</span>'+
    '<input id="wf-ssid-'+i+'" class="inp" value="'+esc(w.ssid||'')+'" placeholder="SSID" style="width:170px">'+
    '<input id="wf-pass-'+i+'" class="inp" value="'+esc(w.password||'')+'" placeholder="Новый пароль (пусто = не менять)" style="width:200px">'+
    '<button class="btn primary" onclick="saveMkWifi(\''+esc(w.mode)+'\',\''+esc(w.name)+'\',\''+esc(w.profile||'')+'\','+i+')">Сохранить</button>'+
    '<button class="btn '+(w.disabled?'ok':'danger')+'" onclick="toggleMkWifi(\''+esc(w.mode)+'\',\''+esc(w.name)+'\','+(!w.disabled)+')">'+(w.disabled?'Включить':'Отключить')+'</button>'+
  '</div>').join('');
}
async function saveMkWifi(mode, name, profile, i){
  const ssid = document.getElementById('wf-ssid-'+i).value;
  const password = document.getElementById('wf-pass-'+i).value;
  const r = await fetch('/admin/api/mikrotik/wifi/update',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,mode,name,profile,ssid,password})});
  if(!r.ok){ alert(await r.text()); return; }
  alert('Wi-Fi обновлён'); loadMkWifi();
}
async function toggleMkWifi(mode, name, disabled){
  const r = await fetch('/admin/api/mikrotik/wifi/update',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,mode,name,disabled})});
  if(!r.ok){ alert(await r.text()); return; }
  loadMkWifi();
}
async function loadMkFirewall(){
  const box = document.getElementById('mk-fw-box');
  box.innerHTML = '<div class="meta">Загрузка Firewall, NAT и VPN...</div>';
  const r = await fetch('/admin/api/mikrotik/firewall?id='+encodeURIComponent(curClientID));
  if(!r.ok){ box.innerHTML = '<pre>'+esc(await r.text())+'</pre>'; return; }
  const d = await r.json();
  const renderRules = (title, table, rows)=>{
    if(!rows || !rows.length) return '<h4>'+title+'</h4><div class="meta">Пусто</div>';
    return '<h4 style="margin:8px 0">'+title+'</h4><table class="fit-table resp-table" style="font-size:12px"><thead><tr><th style="width:45px">#</th><th style="width:90px">Chain</th><th style="width:90px">Action</th><th>Детали</th><th style="width:160px">Комментарий</th><th style="width:70px"></th></tr></thead><tbody>'+
      rows.map(x=>{
        const dis = (x._flags||'').includes('X');
        const det = [x['src-address'],x['dst-address'],x.protocol,x['dst-port'],x['to-addresses'],x['to-ports'],x['in-interface'],x['out-interface']].filter(Boolean).join(' · ');
        return '<tr style="'+(dis?'opacity:0.5':'')+'"><td data-label="#">'+esc(x._idx)+'</td><td data-label="Chain">'+esc(x.chain||'-')+'</td><td data-label="Action"><b>'+esc(x.action||'-')+'</b></td><td data-label="Детали">'+esc(det||'-')+'</td><td data-label="Комментарий">'+esc(x._comment||'')+'</td><td data-label="Действие"><button class="btn" onclick="toggleMkFW(\''+table+'\',\''+esc(x._idx)+'\','+(!dis)+',\''+esc(x._comment||'')+'\')">'+(dis?'Вкл':'Выкл')+'</button></td></tr>';
      }).join('')+'</tbody></table>';
  };
  const vpnRows = d.vpn || [];
  const vpnHtml = '<h4 style="margin:8px 0">VPN (WireGuard / PPP)</h4>' + (vpnRows.length ? '<pre style="font-size:12px">'+esc(JSON.stringify(vpnRows,null,2))+'</pre>' : '<div class="meta">Нет активных пиров</div>');
  box.innerHTML = renderRules('NAT','nat',d.nat) + renderRules('Filter','filter',d.filter) + vpnHtml;
}
async function toggleMkFW(table, index, disable, comment){
  const r = await fetch('/admin/api/mikrotik/firewall/toggle',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,table,index,disable,comment})});
  if(!r.ok){ alert(await r.text()); return; }
  loadMkFirewall();
}
async function runMkDiag(tool){
  const out = document.getElementById('mk-panel-out');
  out.textContent = 'Выполнение '+tool+'...';
  const target = document.getElementById('mk-diag-target').value.trim();
  const topic = document.getElementById('mk-log-topic').value;
  const r = await fetch('/admin/api/mikrotik/diag',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,tool,target,topic})});
  if(!r.ok){ out.textContent = 'Ошибка: '+await r.text(); return; }
  const d = await r.json();
  out.textContent = d.output || '(пусто)';
}
async function runMikroTikAct(action){
  const out = document.getElementById('mk-panel-out');
  out.textContent = 'Выполнение...';
  const r = await fetch('/admin/api/mikrotik/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,action})});
  if(!r.ok){ alert(await r.text()); return; }
  const d = await r.json();
  out.textContent = d.output || '(пусто)';
}
async function runMikroTikCmd(){
  const cmd = document.getElementById('mk-cmd').value.trim();
  if(!cmd) return;
  const out = document.getElementById('mk-panel-out');
  out.textContent = 'Выполнение...';
  const r = await fetch('/admin/api/bulk',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({ids:[curClientID],command:cmd})});
  if(!r.ok){ out.textContent = 'Ошибка: '+await r.text(); return; }
  const res = await r.json();
  const x = res[0] || {};
  out.textContent = x.error ? ('Ошибка: '+x.error+'\n'+(x.output||'')) : (x.output || '(пусто)');
}
</script>
<div class="modal-bg" id="diag-modal" onclick="if(event.target===this)this.style.display='none'">
  <div class="modal" style="max-width:860px;width:95%">
    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px">
      <h3 id="diag-title">🩺 Умный диагност</h3>
      <div style="display:flex;gap:6px">
        <button class="btn primary" onclick="runDiagnose()">🔄 Повторить</button>
        <button class="btn" onclick="document.getElementById('diag-modal').style.display='none'">✕</button>
      </div>
    </div>
    <div id="diag-body" style="max-height:70vh;overflow:auto">Загрузка...</div>
  </div>
</div>
<script>
async function openDiagnose(id, name){
  curClientID = id;
  document.getElementById('diag-title').textContent = '🩺 Умный диагност: ' + name;
  document.getElementById('diag-modal').style.display = 'flex';
  runDiagnose();
}
async function runDiagnose(){
  const body = document.getElementById('diag-body');
  body.innerHTML = '<div class="meta">Сбор среза состояния (~3-5 сек)...</div>';
  const r = await fetch('/admin/api/diagnose?id='+encodeURIComponent(curClientID));
  if(!r.ok){ body.innerHTML = '<pre>Ошибка: '+esc(await r.text())+'</pre>'; return; }
  const d = await r.json();
  const pill = (ok, txt)=> '<span class="badge '+(ok?'on':'off')+'">'+txt+'</span>';
  const fixes = [];
  if(d.cpu_percent > 85) fixes.push('🔴 Высокая загрузка CPU ('+d.cpu_percent+'%)');
  if(d.ram_percent > 90) fixes.push('🔴 Заполнена ОЗУ ('+d.ram_percent+'%)');
  (d.disks||[]).forEach(dk=>{ if(dk.free_gb < 5) fixes.push('🔴 Мало места на '+dk.name+' ('+dk.free_gb+' ГБ)'); });
  if(!d.internet_ok) fixes.push('🔴 Нет интернета (пинг 1.1.1.1 не проходит)');
  if(!d.dns_ok) fixes.push('🔴 Не работает DNS (google.com не резолвится)');
  if(d.spooler !== 'Running' || d.print_jobs > 0) fixes.push('🟡 Печать: Spooler='+d.spooler+', заданий в очереди: '+d.print_jobs);

  const summary = fixes.length
    ? '<div class="kv" style="margin-bottom:10px;border-color:#ef4444"><b>Обнаружены проблемы:</b><ul style="margin:6px 0 0 18px">'+fixes.map(f=>'<li>'+esc(f)+'</li>').join('')+'</ul><div style="display:flex;gap:6px;flex-wrap:wrap;margin-top:8px"><button class="btn ok" onclick="diagQuickFix(\'restart_spooler\')">🖨 Сбросить печать (Spooler)</button><button class="btn ok" onclick="diagQuickFix(\'clear_temp\')">🧹 Очистить Temp</button></div></div>'
    : '<div class="kv" style="margin-bottom:10px;border-color:#10b981"><b>🟢 Критических проблем не обнаружено</b> <button class="btn" style="margin-left:8px" onclick="diagQuickFix(\'clear_temp\')">🧹 Очистить Temp</button></div>';

  const disksStr = (d.disks||[]).map(x=>esc(x.name)+' '+x.free_gb+'/'+x.total_gb+' ГБ').join(' · ');
  const procRows = (title, list)=> '<div class="kv" style="flex:1;min-width:240px"><b>'+title+'</b><table class="fit-table resp-table" style="font-size:12px;margin-top:6px"><tr><th>Процесс</th><th style="width:65px">CPU</th><th style="width:75px">ОЗУ</th><th style="width:45px"></th></tr>'+
    (list||[]).map(p=>'<tr><td data-label="Процесс">'+esc(p.ProcessName)+' <span class="meta">#'+p.Id+'</span></td><td data-label="CPU">'+(p.CPU||0)+'с</td><td data-label="ОЗУ">'+(p.MemMB||0)+' МБ</td><td data-label="Убить"><button class="btn danger" onclick="diagKill('+p.Id+',\''+esc(p.ProcessName)+'\')">✕</button></td></tr>').join('')+'</table></div>';

  const errHtml = (d.errors&&d.errors.length)
    ? '<table class="fit-table resp-table" style="font-size:12px"><tr><th style="width:75px">Время</th><th style="width:90px">Журнал</th><th style="width:150px">Источник</th><th>Сообщение</th></tr>'+d.errors.map(e=>'<tr><td data-label="Время">'+esc(e.time)+'</td><td data-label="Журнал">'+esc(e.log)+'</td><td data-label="Источник">'+esc(e.source)+'</td><td data-label="Сообщение">'+esc(e.msg)+'</td></tr>').join('')+'</table>'
    : '<div class="meta">Ошибок за последний час нет</div>';

  body.innerHTML = summary +
    '<div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:8px;margin-bottom:10px">'+
      '<div class="kv"><b>CPU / ОЗУ</b><div>'+d.cpu_percent+'% / '+d.ram_percent+'%</div></div>'+
      '<div class="kv"><b>Диски (свободно)</b><div>'+disksStr+'</div></div>'+
      '<div class="kv"><b>Сеть</b><div>Шлюз ('+esc(d.gateway||'-')+'): '+pill(d.gateway_ok,d.gateway_ok?'OK':'Fail')+'<br>Инет: '+pill(d.internet_ok,d.internet_ok?'OK':'Fail')+' · DNS: '+pill(d.dns_ok,d.dns_ok?'OK':'Fail')+'</div></div>'+
      '<div class="kv"><b>Печать</b><div>Spooler: '+esc(d.spooler)+'<br>Очередь: '+d.print_jobs+'</div></div>'+
    '</div>'+
    '<div style="display:flex;gap:8px;flex-wrap:wrap;margin-bottom:10px">'+procRows('Топ по CPU', d.top_cpu)+procRows('Топ по ОЗУ', d.top_mem)+'</div>'+
    '<div class="kv"><b>Ошибки Event Log (последний час)</b>'+errHtml+'</div>';
}
async function diagQuickFix(action){
  const r = await fetch('/admin/api/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,action})});
  if(!r.ok){ alert(await r.text()); return; }
  const d = await r.json();
  alert(d.output || 'Выполнено');
  runDiagnose();
}
async function diagKill(pid, name){
  if(!confirm('Завершить процесс '+name+' (PID '+pid+')?')) return;
  const r = await fetch('/admin/api/processes/kill',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,pid})});
  if(!r.ok){ alert(await r.text()); return; }
  runDiagnose();
}

function renderStartup(b, d){
  const stRows = (d.startup||[]).map((x,i)=>{
    const dis = x.enabled === false;
    const srcEsc = esc(x.source).replace(/\\/g,'\\\\');
    return '<tr style="'+(dis?'opacity:0.55':'')+'">'+
      '<td data-label="Выбор"><input type="checkbox" class="st-chk" data-idx="'+i+'" onchange="updateStartupBulkBar()"></td>'+
      '<td data-label="Имя" title="'+esc(x.source)+'"><b>'+esc(x.name)+'</b></td>'+
      '<td data-label="Команда / Путь"><code style="font-size:11px">'+esc(x.command)+'</code></td>'+
      '<td data-label="Статус">'+(dis?'<span class="badge off">Откл</span>':'<span class="badge on">Вкл</span>')+'</td>'+
      '<td data-label="Действия" style="white-space:nowrap">'+
        '<button class="btn" onclick="toggleStartup(\''+esc(x.kind)+'\',\''+srcEsc+'\',\''+esc(x.name)+'\','+(!dis)+',this)">'+(dis?'Вкл':'Выкл')+'</button> '+
        '<button class="btn danger" onclick="delStartup(\''+esc(x.kind)+'\',\''+srcEsc+'\',\''+esc(x.name)+'\',this)">🗑</button>'+
      '</td></tr>';
  }).join('');
  const tkRows = (d.tasks||[]).map((t,i)=>{
    const dis = t.state==='Disabled';
    return '<tr style="'+(dis?'opacity:0.55':'')+'">'+
      '<td data-label="Выбор"><input type="checkbox" class="tk-chk" data-idx="'+i+'" onchange="updateStartupBulkBar()"></td>'+
      '<td data-label="Задача"><b>'+esc(t.name)+'</b><br><span class="meta">'+esc(t.path)+'</span></td>'+
      '<td data-label="Действие"><code style="font-size:11px">'+esc(t.command||'-')+'</code></td>'+
      '<td data-label="Статус">'+esc(t.state)+'<br><span class="meta">'+esc(t.last_run||'-')+'</span></td>'+
      '<td data-label="Управление" style="white-space:nowrap">'+
        '<button class="btn" onclick="taskAct(\''+esc(t.name)+'\',\''+esc(t.path).replace(/\\/g,'\\\\')+'\',\''+(dis?'enable':'disable')+'\',this)">'+(dis?'Вкл':'Выкл')+'</button> '+
        '<button class="btn ok" onclick="taskAct(\''+esc(t.name)+'\',\''+esc(t.path).replace(/\\/g,'\\\\')+'\',\'run\',this)">▶</button> '+
        '<button class="btn danger" onclick="if(confirm(\'Удалить задачу '+esc(t.name)+'?\'))taskAct(\''+esc(t.name)+'\',\''+esc(t.path).replace(/\\/g,'\\\\')+'\',\'delete\',this)">🗑</button>'+
      '</td></tr>';
  }).join('');
  window._startupData = d;
  b.innerHTML = '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;gap:8px;flex-wrap:wrap"><b>Автозагрузка Windows</b><button class="btn" onclick="loadStartup(false)">🔄 Обновить</button></div>'+
    '<div id="st-bulk-bar" class="kv hidden" style="position:sticky;top:0;z-index:20;background:#0f172a;border:1px solid var(--accent);box-shadow:0 8px 24px rgba(0,0,0,.5);margin-bottom:10px;display:flex;gap:8px;align-items:center;flex-wrap:wrap">'+
      '<span id="st-bulk-cnt" style="font-weight:600;font-size:13px">Выбрано: 0</span>'+
      '<button class="btn ok" onclick="runStartupBulk(\'enable\',this)">✅ Вкл выбранные</button>'+
      '<button class="btn" onclick="runStartupBulk(\'disable\',this)">⏸ Выкл выбранные</button>'+
      '<button class="btn danger" onclick="runStartupBulk(\'delete\',this)">🗑 Удалить выбранные</button>'+
    '</div>'+
    '<table class="fit-table resp-table" style="font-size:12px;margin-bottom:14px"><thead><tr><th style="width:32px"><input type="checkbox" onchange="toggleAllChk(\'.st-chk\',this.checked)"></th><th style="width:21%">Имя</th><th>Команда / Путь</th><th style="width:82px">Статус</th><th style="width:112px">Действия</th></tr></thead><tbody>'+(stRows||'<tr><td colspan="5" class="meta">Пусто</td></tr>')+'</tbody></table>'+
    '<b style="display:block;margin-bottom:6px">Планировщик задач (несистемные задачи)</b>'+
    '<table class="fit-table resp-table" style="font-size:12px"><thead><tr><th style="width:32px"><input type="checkbox" onchange="toggleAllChk(\'.tk-chk\',this.checked)"></th><th style="width:23%">Задача</th><th>Действие</th><th style="width:120px">Статус / Запуск</th><th style="width:140px">Управление</th></tr></thead><tbody>'+(tkRows||'<tr><td colspan="5" class="meta">Пусто</td></tr>')+'</tbody></table>';
  updateStartupBulkBar();
}
function toggleAllChk(sel, checked){
  document.querySelectorAll(sel).forEach(cb=>{ cb.checked = checked; });
  updateStartupBulkBar();
}
function updateStartupBulkBar(){
  const stCnt = document.querySelectorAll('.st-chk:checked').length;
  const tkCnt = document.querySelectorAll('.tk-chk:checked').length;
  const total = stCnt + tkCnt;
  const bar = document.getElementById('st-bulk-bar');
  if(!bar) return;
  bar.classList.toggle('hidden', total===0);
  bar.style.display = total===0 ? 'none' : 'flex';
  const lbl = document.getElementById('st-bulk-cnt');
  if(lbl) lbl.textContent = 'Выбрано: ' + total;
}
async function runStartupBulk(action, btn){
  const d = window._startupData || {};
  const startup = [...document.querySelectorAll('.st-chk:checked')].map(cb=>(d.startup||[])[+cb.dataset.idx]).filter(Boolean);
  const tasks = [...document.querySelectorAll('.tk-chk:checked')].map(cb=>(d.tasks||[])[+cb.dataset.idx]).filter(Boolean);
  if(!startup.length && !tasks.length) return;
  if(action==='delete' && !confirm('Удалить выбранные элементы ('+(startup.length+tasks.length)+' шт.)?')) return;
  if(btn){ btn.disabled = true; }
  const r = await fetch('/admin/api/startup/bulk',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,action,startup,tasks})});
  if(!r.ok){ alert(await r.text()); }
  await loadStartup(true);
}
async function loadStartup(silent){
  const b = document.getElementById('dev-body');
  const prevScroll = b.scrollTop;
  if(!silent) b.innerHTML = '<div class="meta">Загрузка автозагрузки и планировщика задач...</div>';
  const r = await fetch('/admin/api/startup?id='+encodeURIComponent(curClientID));
  if(!r.ok){ b.innerHTML = '<pre>Ошибка: '+esc(await r.text())+'</pre>'; return; }
  const d = await r.json();
  renderStartup(b, d);
  if(silent) b.scrollTop = prevScroll;
}
async function toggleStartup(kind, source, name, disable, btn){
  if(btn){ btn.disabled = true; btn.textContent = '...'; }
  const r = await fetch('/admin/api/startup/toggle',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,kind,source,name,disable})});
  if(!r.ok){ alert(await r.text()); loadStartup(true); return; }
  await loadStartup(true);
}
async function delStartup(kind, source, name, btn){
  if(!confirm('Удалить из автозагрузки: '+name+'?')) return;
  if(btn){ btn.disabled = true; btn.textContent = '...'; }
  const r = await fetch('/admin/api/startup/delete',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,kind,source,name})});
  if(!r.ok){ alert(await r.text()); loadStartup(true); return; }
  await loadStartup(true);
}
async function taskAct(name, path, action, btn){
  if(btn){ btn.disabled = true; btn.textContent = '...'; }
  const r = await fetch('/admin/api/tasks/action',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:curClientID,name,path,action})});
  if(!r.ok){ alert(await r.text()); loadStartup(true); return; }
  await loadStartup(true);
}

async function loadNetMap(scan){
  const sel = document.getElementById('netmap-group');
  const grp = sel.value;
  const st = document.getElementById('netmap-status');
  st.textContent = scan ? 'Сканирование ЛВС...' : 'Загрузка...';
  const r = await fetch('/admin/api/netmap?group='+encodeURIComponent(grp)+'&scan='+(scan?'1':'0'));
  if(!r.ok){ st.textContent='Ошибка: '+await r.text(); return; }
  const d = await r.json();
  st.textContent = 'Узлов: '+(d.clients||[]).length + (d.lan_devices&&d.lan_devices.length ? (' · В ЛВС: '+d.lan_devices.length) : '');
  const curVal = sel.value;
  sel.innerHTML = '<option value="">Все компании / группы</option>' + (d.groups||[]).map(g=>'<option value="'+esc(g)+'"'+(g===curVal?' selected':'')+'>'+esc(g)+'</option>').join('');

  const clients = d.clients || [];
  const routers = clients.filter(c=>c.platform==='mikrotik');
  const hosts = clients.filter(c=>c.platform!=='mikrotik');
  const lan = d.lan_devices || [];

  const W = Math.max(920, Math.max(routers.length, hosts.length, Math.min(lan.length, 8)) * 175);
  const H = lan.length ? 390 : 270;
  let svg = '<svg width="'+W+'" height="'+H+'" viewBox="0 0 '+W+' '+H+'" style="font-family:system-ui,sans-serif">';
  const cx = W/2;
  svg += '<rect x="'+(cx-70)+'" y="14" width="140" height="36" rx="18" fill="#1e293b" stroke="#38bdf8" stroke-width="1.5"/>';
  svg += '<text x="'+cx+'" y="37" fill="#e2e8f0" font-size="13" text-anchor="middle">🌐 Интернет</text>';

  const drawNode = (x, y, title, sub, col, onClick)=>{
    return '<g style="cursor:pointer" onclick="'+onClick+'">'+
      '<rect x="'+(x-78)+'" y="'+y+'" width="156" height="54" rx="8" fill="#111827" stroke="'+col+'" stroke-width="1.8"/>'+
      '<text x="'+x+'" y="'+(y+22)+'" fill="#f8fafc" font-size="12" font-weight="600" text-anchor="middle">'+esc(title.slice(0,20))+'</text>'+
      '<text x="'+x+'" y="'+(y+40)+'" fill="#94a3b8" font-size="10" text-anchor="middle">'+esc(sub.slice(0,24))+'</text>'+
    '</g>';
  };

  const gwAnchors = [];
  if(routers.length){
    routers.forEach((rt, i)=>{
      const x = ((i+1)/(routers.length+1))*W;
      const y = 84;
      svg += '<line x1="'+cx+'" y1="50" x2="'+x+'" y2="'+y+'" stroke="#334155" stroke-width="1.5"/>';
      const col = rt.online ? '#10b981' : '#ef4444';
      const sub = (rt.telemetry&&rt.telemetry.wan_ip ? rt.telemetry.wan_ip : rt.remote_ip) + (rt.online?' · ON':' · OFF');
      svg += drawNode(x, y, '📡 '+rt.name, sub, col, "openMikroTikPanel('"+esc(rt.id)+"','"+esc(rt.name)+"')");
      gwAnchors.push({x, y: y+54});
    });
  } else {
    gwAnchors.push({x: cx, y: 50});
  }

  hosts.forEach((h, i)=>{
    const x = ((i+1)/(hosts.length+1))*W;
    const y = 175;
    const anc = gwAnchors[i % gwAnchors.length];
    svg += '<line x1="'+anc.x+'" y1="'+anc.y+'" x2="'+x+'" y2="'+y+'" stroke="#334155" stroke-width="1.3"/>';
    const col = h.online ? '#3b82f6' : '#475569';
    const icon = h.platform==='android' ? '📱 ' : '💻 ';
    const sub = (h.inventory&&h.inventory.local_ips ? h.inventory.local_ips.split(',')[0] : h.remote_ip) + (h.online?' · ON':' · OFF');
    const fn = h.platform==='android' ? "openAndroidPanel('"+esc(h.id)+"','"+esc(h.name)+"')" : "openDev('"+esc(h.id)+"','"+esc(h.name)+"')";
    svg += drawNode(x, y, icon+h.name, sub, col, h.online ? fn : '');
  });

  if(lan.length){
    const shown = lan.slice(0, 10);
    shown.forEach((ld, i)=>{
      const x = ((i+1)/(shown.length+1))*W;
      const y = 290;
      const anc = gwAnchors[0];
      svg += '<line x1="'+anc.x+'" y1="'+anc.y+'" x2="'+x+'" y2="'+y+'" stroke="#1e293b" stroke-dasharray="4 3" stroke-width="1.2"/>';
      const url = '/admin/pivot/'+encodeURIComponent(ld.pivot_id)+'/http/'+encodeURIComponent(ld.ip+':80')+'/';
      svg += drawNode(x, y, '🔌 '+(ld.hostname||ld.ip), (ld.vendor||ld.mac||ld.source), '#f59e0b', "window.open('"+url+"','_blank')");
    });
  }
  svg += '</svg>';
  document.getElementById('netmap-svg-box').innerHTML = svg;

  const lanBox = document.getElementById('netmap-lan-box');
  if(!lan.length){
    lanBox.innerHTML = '<div class="meta">Нажмите «🔍 Сканировать ЛВС (ARP / DHCP)», чтобы подтянуть принтеры, камеры и устройства локальной сети с кнопками LAN Pivot.</div>';
  } else {
    lanBox.innerHTML = '<h4 style="margin-bottom:8px">Устройства в ЛВС ('+lan.length+')</h4><table class="fit-table resp-table" style="font-size:12px"><thead><tr><th>IP</th><th>MAC</th><th>Имя</th><th>Производитель</th><th>Источник</th><th></th></tr></thead><tbody>'+
      lan.map(ld=>'<tr><td data-label="IP"><b>'+esc(ld.ip)+'</b></td><td data-label="MAC"><code>'+esc(ld.mac||'-')+'</code></td><td data-label="Имя">'+esc(ld.hostname||'-')+'</td><td data-label="Производитель">'+esc(ld.vendor||'-')+'</td><td data-label="Источник">'+esc(ld.source)+'</td><td data-label="Pivot"><a class="btn primary" target="_blank" href="/admin/pivot/'+encodeURIComponent(ld.pivot_id)+'/http/'+encodeURIComponent(ld.ip+':80')+'/">🌐 Pivot</a></td></tr>').join('')+'</tbody></table>';
  }
}
</script>
</body>
</html>`
