package kz.itstandart.supportagent;

import android.content.Context;
import android.content.SharedPreferences;
import android.provider.Settings;

public class Config {
    private static final String PREFS = "support_agent_prefs";

    public static void save(Context ctx, String url, String token) {
        SharedPreferences.Editor ed = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit();
        if (url != null && !url.isEmpty()) {
            ed.putString("url", url.replaceAll("/+$", ""));
        }
        if (token != null && !token.isEmpty()) {
            ed.putString("token", token.trim());
        }
        ed.apply();
    }

    public static String getUrl(Context ctx) {
        return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString("url", "https://support.example.com");
    }

    public static String getToken(Context ctx) {
        return ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString("token", "");
    }

    public static String getDeviceId(Context ctx) {
        String id = Settings.Secure.getString(ctx.getContentResolver(), Settings.Secure.ANDROID_ID);
        if (id == null || id.isEmpty()) {
            id = "android-dev";
        }
        return id;
    }
}
