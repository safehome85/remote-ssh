package kz.itstandart.supportagent;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.graphics.Color;
import android.media.projection.MediaProjectionManager;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.provider.Settings;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

public class MainActivity extends Activity {
    private static final int REQ_PROJ = 1001;
    private TextView statusView;
    private final Handler uiHandler = new Handler(Looper.getMainLooper());
    private boolean headless = false;

    private final Runnable statusTick = new Runnable() {
        @Override
        public void run() {
            updateStatus();
            uiHandler.postDelayed(this, 2000);
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        if (handleAdbIntent(getIntent())) {
            return;
        }
        buildUI();
        Intent svc = new Intent(this, SupportService.class);
        SupportService.start(this, svc);
        uiHandler.post(statusTick);
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        handleAdbIntent(intent);
    }

    @Override
    protected void onDestroy() {
        uiHandler.removeCallbacks(statusTick);
        super.onDestroy();
    }

    private boolean handleAdbIntent(Intent intent) {
        if (intent == null) return false;
        String url = intent.getStringExtra("url");
        String token = intent.getStringExtra("token");
        boolean reqProj = intent.getBooleanExtra("request_projection", false);
        if (url != null || token != null || reqProj) {
            headless = true;
            if (url != null || token != null) {
                Config.save(this, url, token);
            }
            Intent svc = new Intent(this, SupportService.class);
            SupportService.start(this, svc);
            if (!SupportService.hasProjection()) {
                requestScreenPerm();
            } else {
                finish();
            }
            return true;
        }
        return false;
    }

    private void buildUI() {
        ScrollView scroll = new ScrollView(this);
        scroll.setBackgroundColor(Color.parseColor("#0F172A"));
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(40, 48, 40, 48);
        scroll.addView(root);

        TextView title = new TextView(this);
        title.setText("IT Standart Support Agent");
        title.setTextSize(20);
        title.setTextColor(Color.WHITE);
        root.addView(title);

        statusView = new TextView(this);
        statusView.setPadding(0, 14, 0, 24);
        statusView.setTextSize(14);
        root.addView(statusView);

        TextView lblUrl = new TextView(this);
        lblUrl.setText("URL сервера:");
        lblUrl.setTextColor(Color.parseColor("#94A3B8"));
        root.addView(lblUrl);

        EditText etUrl = new EditText(this);
        etUrl.setText(Config.getUrl(this));
        etUrl.setTextColor(Color.WHITE);
        etUrl.setBackgroundColor(Color.parseColor("#1E293B"));
        etUrl.setPadding(24, 20, 24, 20);
        root.addView(etUrl);

        TextView lblTok = new TextView(this);
        lblTok.setText("Enroll Token:");
        lblTok.setTextColor(Color.parseColor("#94A3B8"));
        lblTok.setPadding(0, 20, 0, 0);
        root.addView(lblTok);

        EditText etTok = new EditText(this);
        etTok.setText(Config.getToken(this));
        etTok.setHint("Вставьте HUB_ENROLL_TOKEN");
        etTok.setHintTextColor(Color.parseColor("#64748B"));
        etTok.setTextColor(Color.WHITE);
        etTok.setBackgroundColor(Color.parseColor("#1E293B"));
        etTok.setPadding(24, 20, 24, 20);
        root.addView(etTok);

        Button btnSave = makeBtn("Сохранить и подключиться", "#2563EB");
        btnSave.setOnClickListener(v -> {
            Config.save(this, etUrl.getText().toString(), etTok.getText().toString());
            Intent svc = new Intent(this, SupportService.class);
            svc.putExtra("url", etUrl.getText().toString());
            svc.putExtra("token", etTok.getText().toString());
            SupportService.start(this, svc);
            Toast.makeText(this, "Сохранено, подключаюсь...", Toast.LENGTH_SHORT).show();
            updateStatus();
        });
        root.addView(btnSave);

        TextView lblPerms = new TextView(this);
        lblPerms.setText("Разрешения (для ручной настройки без ADB):");
        lblPerms.setTextColor(Color.parseColor("#94A3B8"));
        lblPerms.setPadding(0, 32, 0, 8);
        root.addView(lblPerms);

        Button b1 = makeBtn("1. Разрешить трансляцию экрана", "#334155");
        b1.setOnClickListener(v -> requestScreenPerm());
        root.addView(b1);

        Button b2 = makeBtn("2. Включить управление (Спец. возможности)", "#334155");
        b2.setOnClickListener(v -> startActivity(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)));
        root.addView(b2);

        Button b3 = makeBtn("3. Доступ ко всем файлам", "#334155");
        b3.setOnClickListener(v -> {
            if (Build.VERSION.SDK_INT >= 30) {
                try {
                    startActivity(new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                            Uri.parse("package:" + getPackageName())));
                } catch (Exception e) {
                    startActivity(new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION));
                }
            } else {
                requestPermissions(new String[]{
                        android.Manifest.permission.READ_EXTERNAL_STORAGE,
                        android.Manifest.permission.WRITE_EXTERNAL_STORAGE
                }, 1002);
            }
        });
        root.addView(b3);

        Button b4 = makeBtn("4. Не усыплять в фоне (Батарея)", "#334155");
        b4.setOnClickListener(v -> {
            try {
                startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                        Uri.parse("package:" + getPackageName())));
            } catch (Exception e) {
                startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS));
            }
        });
        root.addView(b4);

        setContentView(scroll);
        updateStatus();
    }

    private Button makeBtn(String text, String colorHex) {
        Button b = new Button(this);
        b.setText(text);
        b.setTextColor(Color.WHITE);
        b.setBackgroundColor(Color.parseColor(colorHex));
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        lp.topMargin = 16;
        b.setLayoutParams(lp);
        return b;
    }

    private void updateStatus() {
        if (statusView == null) return;
        boolean online = SupportService.sConnected;
        boolean acc = RemoteAccessibilityService.instance != null;
        boolean proj = SupportService.hasProjection();
        boolean files = Build.VERSION.SDK_INT < 30 || Environment.isExternalStorageManager();
        PowerManager pm = (PowerManager) getSystemService(POWER_SERVICE);
        boolean bat = pm != null && pm.isIgnoringBatteryOptimizations(getPackageName());

        statusView.setTextColor(online ? Color.parseColor("#4ADE80") : Color.parseColor("#FBBF24"));
        statusView.setText(
                (online ? "● Онлайн (подключён к серверу)" : "○ Офлайн (ожидание подключения)") +
                "\nID: " + Config.getDeviceId(this) +
                "\nПрава: Экран=" + (proj ? "OK" : "Нет") +
                " · Управление=" + (acc ? "OK" : "Нет") +
                " · Файлы=" + (files ? "OK" : "Нет") +
                " · Батарея=" + (bat ? "OK" : "Нет")
        );
    }

    private void requestScreenPerm() {
        MediaProjectionManager mpm = (MediaProjectionManager) getSystemService(Context.MEDIA_PROJECTION_SERVICE);
        if (mpm != null) {
            try {
                startActivityForResult(mpm.createScreenCaptureIntent(), REQ_PROJ);
                return;
            } catch (Exception ignored) {
            }
        }
        if (headless) {
            finish();
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQ_PROJ && resultCode == RESULT_OK && data != null) {
            Intent svc = new Intent(this, SupportService.class);
            svc.setAction(SupportService.ACTION_SET_PROJECTION);
            svc.putExtra("resultCode", resultCode);
            svc.putExtra("data", data);
            SupportService.start(this, svc);
        }
        if (headless) {
            finish();
        } else {
            updateStatus();
        }
    }
}
