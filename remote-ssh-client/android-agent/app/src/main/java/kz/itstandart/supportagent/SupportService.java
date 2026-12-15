package kz.itstandart.supportagent;

import android.app.ActivityManager;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.app.admin.DevicePolicyManager;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageInfo;
import android.content.pm.PackageInstaller;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Matrix;
import android.graphics.PixelFormat;
import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.media.AudioManager;
import android.media.Image;
import android.media.ImageReader;
import android.media.projection.MediaProjection;
import android.media.projection.MediaProjectionManager;
import android.net.ConnectivityManager;
import android.net.LinkAddress;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.RouteInfo;
import android.net.Uri;
import android.net.wifi.WifiInfo;
import android.net.wifi.WifiManager;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Environment;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.IBinder;
import android.os.PowerManager;
import android.os.StatFs;
import android.util.Base64;
import android.util.DisplayMetrics;
import android.view.WindowManager;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.InputStreamReader;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.NetworkInterface;
import java.nio.ByteBuffer;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

import okhttp3.OkHttpClient;
import okhttp3.Request;
import okhttp3.Response;
import okhttp3.WebSocket;
import okhttp3.WebSocketListener;
import okio.ByteString;

public class SupportService extends Service {
    public static final String ACTION_SET_PROJECTION = "kz.itstandart.supportagent.SET_PROJECTION";
    private static final String CHANNEL_ID = "support_agent_channel";

    private static volatile MediaProjection sProjection;
    private static volatile int sProjCode = 0;
    private static volatile Intent sProjData = null;
    public static volatile boolean sConnected = false;

    private final OkHttpClient http = new OkHttpClient.Builder()
            .pingInterval(20, TimeUnit.SECONDS)
            .readTimeout(0, TimeUnit.MILLISECONDS)
            .build();
    private final ExecutorService pool = Executors.newCachedThreadPool();

    private volatile WebSocket ws;
    private volatile boolean running = true;
    private volatile boolean streaming = false;
    private volatile long lastFrameMs = 0;
    private volatile int screenFps = 7;
    private volatile int screenQuality = 55;
    private volatile int screenRotation = 0;
    private volatile byte[] lastFrameBytes = null;
    private volatile String cachedWifiSsid = "";
    private volatile String cachedWifiPass = "";
    private PowerManager.WakeLock wakeLock;
    private PowerManager.WakeLock cpuWakeLock;

    private HandlerThread screenThread;
    private Handler screenHandler;
    private VirtualDisplay virtualDisplay;
    private ImageReader imageReader;

    public static boolean hasProjection() {
        return sProjection != null || sProjData != null;
    }

    @Override
    public void onCreate() {
        super.onCreate();
        startForegroundNotification();
        try {
            PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
            if (pm != null) {
                cpuWakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "SupportAgent:CPU");
                cpuWakeLock.acquire();
            }
        } catch (Exception ignored) {
        }
        WatchdogJobService.schedule(this);
        screenThread = new HandlerThread("ScreenCapture");
        screenThread.start();
        screenHandler = new Handler(screenThread.getLooper());
        pool.execute(this::connectLoop);
        pool.execute(this::telemetryLoop);
    }

    @Override
    public void onTaskRemoved(Intent rootIntent) {
        WatchdogJobService.schedule(this);
        super.onTaskRemoved(rootIntent);
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent != null) {
            String url = intent.getStringExtra("url");
            String token = intent.getStringExtra("token");
            if (url != null || token != null) {
                Config.save(this, url, token);
                if (ws != null) {
                    ws.close(1000, "reconfig");
                }
            }
            if (ACTION_SET_PROJECTION.equals(intent.getAction())) {
                sProjCode = intent.getIntExtra("resultCode", 0);
                sProjData = intent.getParcelableExtra("data");
                if (sProjData != null) {
                    MediaProjectionManager mpm = (MediaProjectionManager) getSystemService(Context.MEDIA_PROJECTION_SERVICE);
                    if (mpm != null) {
                        sProjection = mpm.getMediaProjection(sProjCode, sProjData);
                        if (streaming) {
                            startCapture();
                        }
                    }
                }
            }
        }
        return START_STICKY;
    }

    @Override
    public void onDestroy() {
        running = false;
        stopCapture();
        if (cpuWakeLock != null && cpuWakeLock.isHeld()) cpuWakeLock.release();
        if (ws != null) ws.close(1000, "destroy");
        if (screenThread != null) screenThread.quitSafely();
        pool.shutdownNow();
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    public static void start(Context ctx, Intent svc) {
        if (Build.VERSION.SDK_INT >= 26) {
            ctx.startForegroundService(svc);
        } else {
            ctx.startService(svc);
        }
    }

    private void startForegroundNotification() {
        Notification.Builder nb;
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            if (nm != null && nm.getNotificationChannel(CHANNEL_ID) == null) {
                NotificationChannel ch = new NotificationChannel(CHANNEL_ID, "Support Agent", NotificationManager.IMPORTANCE_LOW);
                nm.createNotificationChannel(ch);
            }
            nb = new Notification.Builder(this, CHANNEL_ID);
        } else {
            nb = new Notification.Builder(this).setPriority(Notification.PRIORITY_LOW);
        }
        Notification n = nb
                .setContentTitle("IT Standart Support")
                .setContentText("Удалённое управление активно")
                .setSmallIcon(android.R.drawable.stat_sys_data_bluetooth)
                .build();
        startForeground(1, n);
    }

    private void connectLoop() {
        while (running) {
            try {
                String baseUrl = Config.getUrl(this);
                String token = Config.getToken(this);
                if (token.isEmpty()) {
                    Thread.sleep(5000);
                    continue;
                }
                String wsUrl = baseUrl.replaceFirst("^http", "ws") + "/ws-android?token=" + Uri.encode(token);
                Request req = new Request.Builder().url(wsUrl).build();
                final Object lock = new Object();
                final boolean[] closed = {false};

                ws = http.newWebSocket(req, new WebSocketListener() {
                    @Override
                    public void onOpen(WebSocket webSocket, Response response) {
                        sConnected = true;
                        sendHello(webSocket);
                    }

                    @Override
                    public void onMessage(WebSocket webSocket, String text) {
                        pool.execute(() -> handleCommand(webSocket, text));
                    }

                    @Override
                    public void onClosed(WebSocket webSocket, int code, String reason) {
                        sConnected = false;
                        synchronized (lock) { closed[0] = true; lock.notifyAll(); }
                    }

                    @Override
                    public void onFailure(WebSocket webSocket, Throwable t, Response response) {
                        sConnected = false;
                        synchronized (lock) { closed[0] = true; lock.notifyAll(); }
                    }
                });

                synchronized (lock) {
                    while (!closed[0] && running) {
                        lock.wait(10000);
                    }
                }
            } catch (Exception ignored) {
            }
            try { Thread.sleep(5000); } catch (InterruptedException ignored) { break; }
        }
    }

    private void telemetryLoop() {
        while (running) {
            try {
                Thread.sleep(25000);
                WebSocket cur = ws;
                if (cur != null) {
                    JSONObject obj = buildTelemetry("telemetry");
                    if (!cur.send(obj.toString())) {
                        sConnected = false;
                        cur.cancel();
                        ws = null;
                    }
                }
            } catch (InterruptedException e) {
                break;
            } catch (Exception ignored) {
            }
        }
    }

    private void sendHello(WebSocket webSocket) {
        try {
            JSONObject obj = buildTelemetry("hello");
            obj.put("id", Config.getDeviceId(this));
            obj.put("model", Build.MANUFACTURER + " " + Build.MODEL);
            obj.put("local_ip", getLocalIP());
            webSocket.send(obj.toString());
        } catch (Exception ignored) {
        }
    }

    private JSONObject buildTelemetry(String type) throws Exception {
        JSONObject obj = new JSONObject();
        obj.put("type", type);
        obj.put("android_version", Build.VERSION.RELEASE);
        try {
            PackageInfo pi = getPackageManager().getPackageInfo(getPackageName(), 0);
            obj.put("agent_version", pi.versionName != null ? pi.versionName : "1.2");
        } catch (Exception e) {
            obj.put("agent_version", "1.2");
        }
        obj.put("battery", getBatteryPercent());
        obj.put("disk_free_gb", getDiskFreeGB());
        obj.put("ram_percent", getRamPercent());
        obj.put("foreground_app", RemoteAccessibilityService.currentPkg);
        fillWifiInfo(obj);
        return obj;
    }

    private void fillWifiInfo(JSONObject obj) {
        try {
            WifiManager wm = (WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE);
            if (wm != null) {
                WifiInfo wi = wm.getConnectionInfo();
                if (wi != null) {
                    String ssid = wi.getSSID();
                    if (ssid != null && !ssid.equals("<unknown ssid>")) {
                        String cleanSsid = ssid.replace("\"", "");
                        obj.put("wifi_ssid", cleanSsid);
                        String wp = tryReadWifiPassRoot(cleanSsid);
                        if (!wp.isEmpty()) obj.put("wifi_pass", wp);
                    }
                    if (wi.getRssi() != -127) {
                        obj.put("wifi_rssi", wi.getRssi());
                    }
                    if (wi.getLinkSpeed() > 0) {
                        obj.put("link_speed_mbps", wi.getLinkSpeed());
                    }
                }
            }
            ConnectivityManager cm = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
            if (cm != null) {
                Network net = cm.getActiveNetwork();
                if (net != null) {
                    NetworkCapabilities nc = cm.getNetworkCapabilities(net);
                    if (nc != null) {
                        if (nc.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) obj.put("net_type", "Ethernet");
                        else if (nc.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) obj.put("net_type", "Wi-Fi");
                        else if (nc.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) obj.put("net_type", "Cellular");
                    }
                    LinkProperties lp = cm.getLinkProperties(net);
                    if (lp != null) {
                        for (LinkAddress la : lp.getLinkAddresses()) {
                            if (la.getAddress() instanceof Inet4Address) {
                                int pfx = la.getPrefixLength();
                                int mask = pfx == 0 ? 0 : (0xffffffff << (32 - pfx));
                                obj.put("net_mask", String.format("%d.%d.%d.%d", (mask >> 24) & 0xff, (mask >> 16) & 0xff, (mask >> 8) & 0xff, mask & 0xff));
                                break;
                            }
                        }
                        for (RouteInfo ri : lp.getRoutes()) {
                            if (ri.isDefaultRoute() && ri.getGateway() instanceof Inet4Address) {
                                obj.put("gateway", ri.getGateway().getHostAddress());
                                break;
                            }
                        }
                        StringBuilder dnsSb = new StringBuilder();
                        for (InetAddress dns : lp.getDnsServers()) {
                            if (dns instanceof Inet4Address) {
                                if (dnsSb.length() > 0) dnsSb.append(", ");
                                dnsSb.append(dns.getHostAddress());
                            }
                        }
                        if (dnsSb.length() > 0) obj.put("dns_servers", dnsSb.toString());
                    }
                }
            }
            for (NetworkInterface nif : Collections.list(NetworkInterface.getNetworkInterfaces())) {
                byte[] mac = nif.getHardwareAddress();
                if (mac != null && mac.length == 6 && !nif.isLoopback()) {
                    StringBuilder sb = new StringBuilder();
                    for (int i = 0; i < mac.length; i++) {
                        if (i > 0) sb.append(':');
                        sb.append(String.format("%02X", mac[i]));
                    }
                    obj.put("mac_addr", sb.toString());
                    break;
                }
            }
        } catch (Exception ignored) {
        }
    }

    private String tryReadWifiPassRoot(String ssid) {
        if (ssid.isEmpty()) return "";
        if (ssid.equals(cachedWifiSsid)) return cachedWifiPass;
        cachedWifiSsid = ssid;
        cachedWifiPass = "";
        try {
            String cmd = "cat /data/misc/apexdata/com.android.wifi/WifiConfigStore.xml /data/misc/wifi/WifiConfigStore.xml 2>/dev/null";
            Process p = new ProcessBuilder("su", "-c", cmd).start();
            StringBuilder sb = new StringBuilder();
            try (BufferedReader br = new BufferedReader(new InputStreamReader(p.getInputStream()))) {
                String line;
                while ((line = br.readLine()) != null) {
                    sb.append(line).append('\n');
                    if (sb.length() > 512000) break;
                }
            }
            waitForProcess(p, 3000);
            String xml = sb.toString();
            int idx = xml.indexOf(">" + ssid + "<");
            if (idx < 0) idx = xml.indexOf("\"" + ssid + "\"");
            if (idx >= 0) {
                String tail = xml.substring(idx, Math.min(xml.length(), idx + 1500));
                java.util.regex.Matcher m = java.util.regex.Pattern.compile("name=\"PreSharedKey\">([^<]+)<").matcher(tail);
                if (m.find()) {
                    cachedWifiPass = m.group(1).replace("&quot;", "\"").replaceAll("^\"|\"$", "");
                }
            }
        } catch (Exception ignored) {
        }
        return cachedWifiPass;
    }

    private int getBatteryPercent() {
        try {
            Intent bi = registerReceiver(null, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));
            if (bi == null) return -1;
            int level = bi.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
            int scale = bi.getIntExtra(BatteryManager.EXTRA_SCALE, 100);
            if (level < 0 || scale <= 0) return -1;
            return (level * 100) / scale;
        } catch (Exception e) {
            return -1;
        }
    }

    private double getDiskFreeGB() {
        try {
            StatFs st = new StatFs(Environment.getDataDirectory().getPath());
            return Math.round((st.getAvailableBytes() / (1024.0 * 1024.0 * 1024.0)) * 10.0) / 10.0;
        } catch (Exception e) {
            return 0;
        }
    }

    private double getRamPercent() {
        try {
            ActivityManager am = (ActivityManager) getSystemService(ACTIVITY_SERVICE);
            ActivityManager.MemoryInfo mi = new ActivityManager.MemoryInfo();
            if (am != null) {
                am.getMemoryInfo(mi);
                if (mi.totalMem > 0) {
                    return Math.round(((mi.totalMem - mi.availMem) * 1000.0) / mi.totalMem) / 10.0;
                }
            }
        } catch (Exception ignored) {
        }
        return 0;
    }

    private String getLocalIP() {
        try {
            for (NetworkInterface nif : Collections.list(NetworkInterface.getNetworkInterfaces())) {
                for (InetAddress addr : Collections.list(nif.getInetAddresses())) {
                    if (!addr.isLoopbackAddress() && addr instanceof Inet4Address) {
                        return addr.getHostAddress();
                    }
                }
            }
        } catch (Exception ignored) {
        }
        return "";
    }

    private void handleCommand(WebSocket webSocket, String raw) {
        String reqId = "";
        try {
            JSONObject cmd = new JSONObject(raw);
            reqId = cmd.optString("req_id", "");
            String action = cmd.optString("action", "");
            JSONObject params = cmd.optJSONObject("params");
            if (params == null) params = new JSONObject();

            switch (action) {
                case "exec":
                    sendResp(webSocket, reqId, true, execBest(params.optString("command", "")), "");
                    break;
                case "files_list":
                    sendResp(webSocket, reqId, true, listFiles(params.optString("path", "/sdcard")), "");
                    break;
                case "files_read":
                    sendResp(webSocket, reqId, true, readFileB64(params.optString("path", "")), "");
                    break;
                case "files_write":
                    writeFileB64(params.optString("path", ""), params.optString("b64", ""), params.optBoolean("append", false));
                    sendResp(webSocket, reqId, true, "OK", "");
                    break;
                case "files_delete":
                    deleteFileRec(new File(params.optString("path", "")));
                    sendResp(webSocket, reqId, true, "OK", "");
                    break;
                case "packages":
                    sendResp(webSocket, reqId, true, listPackages(), "");
                    break;
                case "install_apk":
                    sendResp(webSocket, reqId, true, installApk(params.optString("path", "")), "");
                    break;
                case "app_action":
                    sendResp(webSocket, reqId, true, handleAppAction(params.optString("package", ""), params.optString("action", "")), "");
                    break;
                case "device_action":
                    sendResp(webSocket, reqId, true, handleDeviceAction(params.optString("action", "")), "");
                    break;
                case "logcat":
                    sendResp(webSocket, reqId, true, execShell("logcat -d -t 200"), "");
                    break;
                case "screenshot":
                    sendResp(webSocket, reqId, true, takeScreenshotB64(), "");
                    break;
                case "lan_scan":
                    sendResp(webSocket, reqId, true, scanLan(), "");
                    break;
                case "screen_config":
                    if (params.has("fps")) screenFps = Math.max(1, Math.min(20, params.optInt("fps", 7)));
                    if (params.has("quality")) screenQuality = Math.max(20, Math.min(95, params.optInt("quality", 55)));
                    if (params.has("rotation")) screenRotation = params.optInt("rotation", 0) % 360;
                    break;
                case "screen_start":
                    streaming = true;
                    startCapture();
                    sendResp(webSocket, reqId, true, "OK", "");
                    break;
                case "screen_stop":
                    streaming = false;
                    stopCapture();
                    sendResp(webSocket, reqId, true, "OK", "");
                    break;
                case "input":
                    handleInput(params);
                    break;
                default:
                    if (!reqId.isEmpty()) sendResp(webSocket, reqId, false, "", "unknown action: " + action);
            }
        } catch (Exception e) {
            if (!reqId.isEmpty()) sendResp(webSocket, reqId, false, "", e.getMessage());
        }
    }

    private void sendResp(WebSocket webSocket, String reqId, boolean ok, String data, String err) {
        if (reqId == null || reqId.isEmpty()) return;
        try {
            JSONObject r = new JSONObject();
            r.put("type", "resp");
            r.put("req_id", reqId);
            r.put("ok", ok);
            r.put("data", data != null ? data : "");
            r.put("error", err != null ? err : "");
            webSocket.send(r.toString());
        } catch (Exception ignored) {
        }
    }

    private Boolean cachedRoot = null;

    private boolean hasRoot() {
        if (cachedRoot != null) return cachedRoot;
        boolean ok = false;
        try {
            Process p = new ProcessBuilder("su", "-c", "id").redirectErrorStream(true).start();
            try (BufferedReader br = new BufferedReader(new java.io.InputStreamReader(p.getInputStream()))) {
                String line = br.readLine();
                if (line != null && line.contains("uid=0")) ok = true;
            }
            waitForProcess(p, 2000);
        } catch (Exception ignored) {
        }
        cachedRoot = ok;
        return ok;
    }

    private DevicePolicyManager dpm() {
        return (DevicePolicyManager) getSystemService(DEVICE_POLICY_SERVICE);
    }

    private ComponentName adminComp() {
        return new ComponentName(this, AdminReceiver.class);
    }

    private boolean isDeviceOwner() {
        DevicePolicyManager d = dpm();
        return d != null && d.isDeviceOwnerApp(getPackageName());
    }

    private boolean isAdminActive() {
        DevicePolicyManager d = dpm();
        return d != null && d.isAdminActive(adminComp());
    }

    private String execRoot(String command) throws Exception {
        Process p = new ProcessBuilder("su", "-c", command).redirectErrorStream(true).start();
        StringBuilder sb = new StringBuilder();
        try (BufferedReader br = new BufferedReader(new java.io.InputStreamReader(p.getInputStream()))) {
            String line;
            while ((line = br.readLine()) != null) {
                if (sb.length() > 0) sb.append('\n');
                sb.append(line);
                if (sb.length() > 128000) break;
            }
        }
        waitForProcess(p, 25000);
        return sb.toString();
    }

    private String execBest(String command) throws Exception {
        return hasRoot() ? execRoot(command) : execShell(command);
    }

    private String execShell(String command) throws Exception {
        Process p = new ProcessBuilder("sh", "-c", command).redirectErrorStream(true).start();
        StringBuilder sb = new StringBuilder();
        try (BufferedReader br = new BufferedReader(new InputStreamReader(p.getInputStream()))) {
            String line;
            while ((line = br.readLine()) != null) {
                if (sb.length() > 0) sb.append('\n');
                sb.append(line);
                if (sb.length() > 128000) break;
            }
        }
        waitForProcess(p, 25000);
        return sb.toString();
    }

    private static void waitForProcess(Process p, long timeoutMs) {
        if (Build.VERSION.SDK_INT >= 26) {
            try {
                p.waitFor(timeoutMs, TimeUnit.MILLISECONDS);
            } catch (InterruptedException ignored) {
            }
            return;
        }
        long deadline = System.currentTimeMillis() + timeoutMs;
        while (System.currentTimeMillis() < deadline) {
            try {
                p.exitValue();
                return;
            } catch (IllegalThreadStateException ignored) {
                try {
                    Thread.sleep(50);
                } catch (InterruptedException e) {
                    break;
                }
            }
        }
        p.destroy();
    }

    private String listFiles(String path) throws Exception {
        File dir = new File(path.isEmpty() ? "/sdcard" : path);
        File[] files = dir.listFiles();
        JSONArray items = new JSONArray();
        if (files != null) {
            for (File f : files) {
                JSONObject it = new JSONObject();
                it.put("name", f.getName());
                it.put("path", f.getAbsolutePath());
                it.put("is_dir", f.isDirectory());
                it.put("size", f.length());
                it.put("mod_time", new java.text.SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'").format(new java.util.Date(f.lastModified())));
                items.put(it);
            }
        }
        JSONObject out = new JSONObject();
        out.put("path", dir.getAbsolutePath());
        out.put("items", items);
        return out.toString();
    }

    private String readFileB64(String path) throws Exception {
        File f = new File(path);
        if (f.length() > 16 * 1024 * 1024) throw new Exception("File too large (>16MB)");
        byte[] buf = new byte[(int) f.length()];
        try (FileInputStream fis = new FileInputStream(f)) {
            int off = 0;
            while (off < buf.length) {
                int r = fis.read(buf, off, buf.length - off);
                if (r < 0) break;
                off += r;
            }
        }
        return Base64.encodeToString(buf, Base64.NO_WRAP);
    }

    private void writeFileB64(String path, String b64, boolean append) throws Exception {
        File f = new File(path);
        File parent = f.getParentFile();
        if (parent != null) parent.mkdirs();
        byte[] raw = Base64.decode(b64, Base64.DEFAULT);
        try (FileOutputStream fos = new FileOutputStream(f, append)) {
            fos.write(raw);
        }
    }

    private void deleteFileRec(File f) {
        if (f.isDirectory()) {
            File[] c = f.listFiles();
            if (c != null) for (File ch : c) deleteFileRec(ch);
        }
        f.delete();
    }

    private String listPackages() throws Exception {
        PackageManager pm = getPackageManager();
        List<PackageInfo> list = pm.getInstalledPackages(0);
        JSONArray arr = new JSONArray();
        for (PackageInfo pi : list) {
            if ((pi.applicationInfo.flags & ApplicationInfo.FLAG_SYSTEM) != 0) continue;
            JSONObject o = new JSONObject();
            o.put("package", pi.packageName);
            o.put("label", pi.applicationInfo.loadLabel(pm).toString());
            o.put("version", pi.versionName != null ? pi.versionName : "");
            arr.put(o);
        }
        return arr.toString();
    }

    private String installApk(String path) throws Exception {
        String safePath = path.replace("'", "'\\''");
        if (hasRoot()) {
            String out = execRoot("pm install -r -g '" + safePath + "'");
            if (out.contains("Success")) return "Установлено тихо (root): " + out;
        }
        if (isDeviceOwner()) {
            try {
                installApkDeviceOwner(new File(path));
                return "Установлено тихо (Device Owner)";
            } catch (Exception ignored) {
            }
        }
        String out = execShell("pm install -r -d '" + safePath + "'");
        if (out.contains("Success")) return "Установлено тихо: " + out;
        RemoteAccessibilityService.autoInstallUntilMs = System.currentTimeMillis() + 30000L;
        Uri contentUri = new Uri.Builder()
                .scheme("content")
                .authority("kz.itstandart.supportagent.apkprovider")
                .path(path)
                .build();
        Intent i = new Intent(Intent.ACTION_VIEW);
        i.setDataAndType(contentUri, "application/vnd.android.package-archive");
        i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_GRANT_READ_URI_PERMISSION);
        startActivity(i);
        return "Запущен установщик APK с авто-подтверждением (" + out + ")";
    }

    private void installApkDeviceOwner(File apkFile) throws Exception {
        PackageInstaller pi = getPackageManager().getPackageInstaller();
        PackageInstaller.SessionParams params = new PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL);
        int sid = pi.createSession(params);
        try (PackageInstaller.Session session = pi.openSession(sid)) {
            try (java.io.OutputStream os = session.openWrite("base.apk", 0, apkFile.length());
                 FileInputStream fis = new FileInputStream(apkFile)) {
                byte[] buf = new byte[65536];
                int n;
                while ((n = fis.read(buf)) > 0) os.write(buf, 0, n);
                session.fsync(os);
            }
            int flags = Build.VERSION.SDK_INT >= 31 ? PendingIntent.FLAG_MUTABLE : 0;
            PendingIntent piIntent = PendingIntent.getBroadcast(this, sid, new Intent("kz.itstandart.supportagent.INSTALL_COMPLETE"), flags);
            session.commit(piIntent.getIntentSender());
        }
    }

    private String takeScreenshotB64() throws Exception {
        boolean wasStreaming = streaming;
        if (!wasStreaming) {
            lastFrameBytes = null;
            streaming = true;
            startCapture();
            long deadline = System.currentTimeMillis() + 4000;
            while (lastFrameBytes == null && System.currentTimeMillis() < deadline) {
                Thread.sleep(100);
            }
            streaming = false;
            stopCapture();
        }
        byte[] frame = lastFrameBytes;
        if (frame == null) throw new Exception("Не удалось получить кадр экрана (проверьте разрешение MediaProjection)");
        return Base64.encodeToString(frame, Base64.NO_WRAP);
    }

    private String scanLan() throws Exception {
        String ip = getLocalIP();
        if (ip.isEmpty() || !ip.contains(".")) throw new Exception("Локальный IP не определён");
        String prefix = ip.substring(0, ip.lastIndexOf('.') + 1);
        int[] ports = new int[]{80, 443, 445, 5555, 8080, 9100};
        List<JSONObject> found = Collections.synchronizedList(new java.util.ArrayList<>());
        ExecutorService scanPool = Executors.newFixedThreadPool(32);
        for (int i = 1; i <= 254; i++) {
            final String host = prefix + i;
            scanPool.execute(() -> {
                JSONArray openPorts = new JSONArray();
                for (int p : ports) {
                    try (java.net.Socket s = new java.net.Socket()) {
                        s.connect(new java.net.InetSocketAddress(host, p), 250);
                        openPorts.put(p);
                    } catch (Exception ignored) {}
                }
                boolean alive = openPorts.length() > 0;
                if (!alive) {
                    try { alive = InetAddress.getByName(host).isReachable(200); } catch (Exception ignored) {}
                }
                if (alive) {
                    try {
                        JSONObject o = new JSONObject();
                        o.put("ip", host);
                        String hn = "";
                        try {
                            String h = InetAddress.getByName(host).getCanonicalHostName();
                            if (!h.equals(host)) hn = h;
                        } catch (Exception ignored) {}
                        o.put("hostname", hn);
                        o.put("ports", openPorts);
                        found.add(o);
                    } catch (Exception ignored) {}
                }
            });
        }
        scanPool.shutdown();
        scanPool.awaitTermination(12, TimeUnit.SECONDS);
        JSONObject res = new JSONObject();
        res.put("subnet", prefix + "0/24");
        res.put("local_ip", ip);
        res.put("hosts", new JSONArray(found));
        return res.toString();
    }

    private void handleInput(JSONObject p) {
        RemoteAccessibilityService acc = RemoteAccessibilityService.instance;
        String t = p.optString("type", "");
        if ("key".equals(t) && hasRoot()) {
            String k = p.optString("key", "");
            int kc = mapKeyCode(k);
            if (kc > 0) {
                pool.execute(() -> {
                    try { execRoot("input keyevent " + kc); } catch (Exception ignored) {}
                });
                return;
            }
        }
        if (acc == null) return;
        switch (t) {
            case "tap":
                acc.tap(p.optDouble("x", 0.5), p.optDouble("y", 0.5));
                break;
            case "swipe":
                acc.swipe(p.optDouble("x1", 0.5), p.optDouble("y1", 0.7), p.optDouble("x2", 0.5), p.optDouble("y2", 0.3), p.optInt("duration", 250));
                break;
            case "key":
                acc.handleKey(p.optString("key", ""));
                break;
            case "text":
                acc.inputText(p.optString("text", ""));
                break;
        }
    }

    private static int mapKeyCode(String k) {
        switch (k) {
            case "back": return 4;
            case "home": return 3;
            case "recents": return 187;
            case "dpad_up": return 19;
            case "dpad_down": return 20;
            case "dpad_left": return 21;
            case "dpad_right": return 22;
            case "dpad_center": return 23;
            case "menu": return 82;
            case "play_pause": return 85;
            default: return 0;
        }
    }

    private String handleAppAction(String pkg, String act) throws Exception {
        if (pkg.isEmpty()) throw new Exception("package required");
        switch (act) {
            case "launch": {
                Intent li = getPackageManager().getLaunchIntentForPackage(pkg);
                if (li == null) throw new Exception("У приложения нет Activity для запуска");
                li.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                startActivity(li);
                return "Запущено: " + pkg;
            }
            case "stop": {
                String out = execBest("am force-stop '" + pkg.replace("'", "'\\''") + "'");
                return out.isEmpty() ? "Остановлено: " + pkg : out;
            }
            case "uninstall": {
                String out = execBest("pm uninstall '" + pkg.replace("'", "'\\''") + "'");
                if (out.contains("Success")) return "Удалено: " + pkg;
                if (isDeviceOwner()) {
                    try {
                        PackageInstaller pi = getPackageManager().getPackageInstaller();
                        int flags = Build.VERSION.SDK_INT >= 31 ? PendingIntent.FLAG_MUTABLE : 0;
                        PendingIntent piIntent = PendingIntent.getBroadcast(this, 99, new Intent("kz.itstandart.supportagent.UNINSTALL_COMPLETE"), flags);
                        pi.uninstall(pkg, piIntent.getIntentSender());
                        return "Удалено тихо (Device Owner): " + pkg;
                    } catch (Exception ignored) {
                    }
                }
                Intent di = new Intent(Intent.ACTION_DELETE, Uri.parse("package:" + pkg));
                di.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                startActivity(di);
                return "Запрошено удаление " + pkg + " (" + out + ")";
            }
            case "kiosk_on": {
                if (isDeviceOwner()) {
                    dpm().setLockTaskPackages(adminComp(), new String[]{pkg, getPackageName()});
                    Intent li = getPackageManager().getLaunchIntentForPackage(pkg);
                    if (li != null) {
                        li.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                        startActivity(li);
                    }
                    return "Киоск-режим разрешён для " + pkg + " (Device Owner)";
                }
                if (hasRoot()) {
                    execRoot("monkey -p '" + pkg.replace("'", "'\\''") + "' -c android.intent.category.LAUNCHER 1");
                    return "Запущено в режиме киоска (root): " + pkg;
                }
                throw new Exception("Киоск-режим требует Device Owner или root");
            }
            case "clear_cache": {
                String out = execBest("rm -rf /data/data/" + pkg.replaceAll("[^a-zA-Z0-9._]", "") + "/cache/* 2>/dev/null; pm trim-caches 512M");
                return out.isEmpty() ? "Кэш очищен" : out;
            }
            default:
                throw new Exception("unknown app action: " + act);
        }
    }

    private String handleDeviceAction(String act) throws Exception {
        AudioManager am = (AudioManager) getSystemService(AUDIO_SERVICE);
        switch (act) {
            case "vol_up":
                if (am != null) am.adjustStreamVolume(AudioManager.STREAM_MUSIC, AudioManager.ADJUST_RAISE, AudioManager.FLAG_SHOW_UI);
                return "Громкость +";
            case "vol_down":
                if (am != null) am.adjustStreamVolume(AudioManager.STREAM_MUSIC, AudioManager.ADJUST_LOWER, AudioManager.FLAG_SHOW_UI);
                return "Громкость -";
            case "mute":
                if (am != null) am.adjustStreamVolume(AudioManager.STREAM_MUSIC, AudioManager.ADJUST_TOGGLE_MUTE, AudioManager.FLAG_SHOW_UI);
                return "Звук переключён (Mute)";
            case "lock":
                if (isAdminActive()) {
                    dpm().lockNow();
                    return "Экран заблокирован (Admin)";
                }
                if (RemoteAccessibilityService.instance != null) {
                    RemoteAccessibilityService.instance.handleKey("lock");
                    return "Экран заблокирован";
                }
                return execBest("input keyevent 26");
            case "reboot":
                if (isDeviceOwner() && Build.VERSION.SDK_INT >= 24) {
                    dpm().reboot(adminComp());
                    return "Перезагрузка (Device Owner)...";
                }
                return execBest("svc power reboot || reboot");
            case "wifi_on": {
                if (hasRoot()) return execRoot("svc wifi enable").isEmpty() ? "Wi-Fi включён (root)" : "Wi-Fi включён";
                WifiManager wm = (WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE);
                if (wm != null) {
                    wm.setWifiEnabled(true);
                    return "Wi-Fi включён";
                }
                return "Wi-Fi недоступен";
            }
            case "wifi_off": {
                if (hasRoot()) return execRoot("svc wifi disable").isEmpty() ? "Wi-Fi выключен (root)" : "Wi-Fi выключен";
                WifiManager wm = (WifiManager) getApplicationContext().getSystemService(WIFI_SERVICE);
                if (wm != null) {
                    wm.setWifiEnabled(false);
                    return "Wi-Fi выключен";
                }
                return "Wi-Fi недоступен";
            }
            case "kiosk_off": {
                if (isDeviceOwner()) {
                    dpm().setLockTaskPackages(adminComp(), new String[0]);
                    return "Киоск-режим отключён (Device Owner)";
                }
                return execBest("am start -a android.intent.action.MAIN -c android.intent.category.HOME");
            }
            case "wakelock_on": {
                PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
                if (pm != null) {
                    if (wakeLock == null) {
                        wakeLock = pm.newWakeLock(PowerManager.SCREEN_BRIGHT_WAKE_LOCK | PowerManager.ACQUIRE_CAUSES_WAKEUP, "SupportAgent:KeepAwake");
                    }
                    if (!wakeLock.isHeld()) wakeLock.acquire(4 * 3600 * 1000L);
                }
                return "Удержание экрана включено (4ч)";
            }
            case "wakelock_off":
                if (wakeLock != null && wakeLock.isHeld()) wakeLock.release();
                return "Удержание экрана отключено";
            default:
                throw new Exception("unknown device action: " + act);
        }
    }

    private volatile boolean accCaptureRunning = false;
    private volatile boolean rootCaptureRunning = false;

    private synchronized void startCapture() {
        if (sProjection == null) {
            if (Build.VERSION.SDK_INT < 30 && hasRoot()) {
                if (rootCaptureRunning) return;
                rootCaptureRunning = true;
                pool.execute(() -> {
                    while (running && streaming && rootCaptureRunning && sProjection == null) {
                        try {
                            Process p = new ProcessBuilder("su", "-c", "screencap -p").start();
                            ByteArrayOutputStream raw = new ByteArrayOutputStream();
                            try (java.io.InputStream is = p.getInputStream()) {
                                byte[] buf = new byte[32768];
                                int n;
                                while ((n = is.read(buf)) > 0) raw.write(buf, 0, n);
                            }
                            waitForProcess(p, 4000);
                            byte[] png = raw.toByteArray();
                            if (png.length > 0) {
                                Bitmap src = BitmapFactory.decodeByteArray(png, 0, png.length);
                                if (src != null) {
                                    int w = src.getWidth(), h = src.getHeight();
                                    int scale = w > 960 ? 2 : 1;
                                    Matrix m = new Matrix();
                                    if (scale > 1) m.postScale(1f / scale, 1f / scale);
                                    if (screenRotation != 0) m.postRotate(screenRotation);
                                    Bitmap outBmp = Bitmap.createBitmap(src, 0, 0, w, h, m, true);
                                    if (outBmp != src) src.recycle();
                                    ByteArrayOutputStream baos = new ByteArrayOutputStream();
                                    outBmp.compress(Bitmap.CompressFormat.JPEG, screenQuality, baos);
                                    outBmp.recycle();
                                    byte[] jpg = baos.toByteArray();
                                    lastFrameBytes = jpg;
                                    WebSocket cur = ws;
                                    if (cur != null) cur.send(ByteString.of(jpg));
                                }
                            }
                        } catch (Exception ignored) {
                        }
                        try {
                            Thread.sleep(Math.max(250, 1000L / Math.max(1, screenFps)));
                        } catch (InterruptedException e) {
                            break;
                        }
                    }
                    rootCaptureRunning = false;
                });
                return;
            }
            if (Build.VERSION.SDK_INT >= 30 && RemoteAccessibilityService.instance != null) {
                if (accCaptureRunning) return;
                accCaptureRunning = true;
                pool.execute(() -> {
                    while (running && streaming && accCaptureRunning && sProjection == null) {
                        RemoteAccessibilityService acc = RemoteAccessibilityService.instance;
                        if (acc == null) break;
                        acc.captureJpeg(screenQuality, screenRotation, jpg -> {
                            lastFrameBytes = jpg;
                            WebSocket cur = ws;
                            if (cur != null) {
                                cur.send(ByteString.of(jpg));
                            }
                        });
                        try {
                            long delay = Math.max(250, 1000L / Math.max(1, screenFps));
                            Thread.sleep(delay);
                        } catch (InterruptedException e) {
                            break;
                        }
                    }
                    accCaptureRunning = false;
                });
                return;
            }
            RemoteAccessibilityService.autoInstallUntilMs = System.currentTimeMillis() + 10000L;
            Intent i = new Intent(this, MainActivity.class);
            i.putExtra("request_projection", true);
            i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            startActivity(i);
            return;
        }
        if (virtualDisplay != null) return;

        DisplayMetrics dm = new DisplayMetrics();
        WindowManager wm = (WindowManager) getSystemService(WINDOW_SERVICE);
        if (wm != null) wm.getDefaultDisplay().getRealMetrics(dm);
        int w = dm.widthPixels > 0 ? dm.widthPixels : 1080;
        int h = dm.heightPixels > 0 ? dm.heightPixels : 1920;
        int scale = w > 720 ? 2 : 1;
        int cw = Math.max(320, w / scale);
        int ch = Math.max(240, h / scale);

        imageReader = ImageReader.newInstance(cw, ch, PixelFormat.RGBA_8888, 2);
        imageReader.setOnImageAvailableListener(reader -> {
            if (!streaming) return;
            long now = System.currentTimeMillis();
            long minInterval = Math.max(40, 1000L / Math.max(1, screenFps));
            if (now - lastFrameMs < minInterval) {
                try (Image img = reader.acquireLatestImage()) {} catch (Exception ignored) {}
                return;
            }
            lastFrameMs = now;
            try (Image img = reader.acquireLatestImage()) {
                if (img == null) return;
                Image.Plane[] planes = img.getPlanes();
                ByteBuffer buf = planes[0].getBuffer();
                int pixelStride = planes[0].getPixelStride();
                int rowStride = planes[0].getRowStride();
                int rowPadding = rowStride - pixelStride * cw;
                Bitmap bmp = Bitmap.createBitmap(cw + rowPadding / pixelStride, ch, Bitmap.Config.ARGB_8888);
                bmp.copyPixelsFromBuffer(buf);
                Bitmap outBmp;
                if (screenRotation != 0) {
                    Matrix m = new Matrix();
                    m.postRotate(screenRotation);
                    outBmp = Bitmap.createBitmap(bmp, 0, 0, cw, ch, m, true);
                } else {
                    outBmp = Bitmap.createBitmap(bmp, 0, 0, cw, ch);
                }
                bmp.recycle();
                ByteArrayOutputStream baos = new ByteArrayOutputStream();
                outBmp.compress(Bitmap.CompressFormat.JPEG, screenQuality, baos);
                outBmp.recycle();
                byte[] jpg = baos.toByteArray();
                lastFrameBytes = jpg;
                WebSocket cur = ws;
                if (cur != null) {
                    cur.send(ByteString.of(jpg));
                }
            } catch (Exception ignored) {
            }
        }, screenHandler);

        virtualDisplay = sProjection.createVirtualDisplay(
                "SupportScreen", cw, ch, dm.densityDpi > 0 ? dm.densityDpi : 160,
                DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR,
                imageReader.getSurface(), null, screenHandler
        );
    }

    private synchronized void stopCapture() {
        accCaptureRunning = false;
        rootCaptureRunning = false;
        if (virtualDisplay != null) {
            virtualDisplay.release();
            virtualDisplay = null;
        }
        if (imageReader != null) {
            imageReader.close();
            imageReader = null;
        }
    }
}
