package kz.itstandart.supportagent;

import android.accessibilityservice.AccessibilityService;
import android.accessibilityservice.GestureDescription;
import android.graphics.Bitmap;
import android.graphics.Matrix;
import android.graphics.Path;
import android.hardware.HardwareBuffer;
import android.os.Build;
import android.os.Bundle;
import android.util.DisplayMetrics;
import android.view.Display;
import android.view.accessibility.AccessibilityEvent;
import android.view.accessibility.AccessibilityNodeInfo;

import java.io.ByteArrayOutputStream;
import java.util.function.Consumer;

public class RemoteAccessibilityService extends AccessibilityService {
    public static volatile RemoteAccessibilityService instance;
    public static volatile long autoInstallUntilMs = 0;
    public static volatile String currentPkg = "";

    @Override
    protected void onServiceConnected() {
        super.onServiceConnected();
        instance = this;
    }

    @Override
    public void onAccessibilityEvent(AccessibilityEvent event) {
        if (event == null) return;
        CharSequence pkg = event.getPackageName();
        if (pkg != null) {
            String ps = pkg.toString();
            if (!ps.isEmpty() && !ps.contains("systemui")) {
                currentPkg = ps;
            }
            if (System.currentTimeMillis() < autoInstallUntilMs &&
                    (ps.contains("packageinstaller") || ps.contains("permissioncontroller") || ps.contains("systemui"))) {
                AccessibilityNodeInfo root = getRootInActiveWindow();
                if (root != null) {
                    clickInstallButton(root);
                }
            }
        }
    }

    private boolean clickInstallButton(AccessibilityNodeInfo node) {
        if (node == null) return false;
        CharSequence txt = node.getText();
        if (txt != null && node.isClickable()) {
            String s = txt.toString().trim().toLowerCase();
            if (s.equals("установить") || s.equals("обновить") || s.equals("готово") ||
                    s.equals("install") || s.equals("update") || s.equals("done") ||
                    s.equals("разрешить") || s.equals("allow") ||
                    s.equals("начать") || s.equals("start now")) {
                node.performAction(AccessibilityNodeInfo.ACTION_CLICK);
                return true;
            }
        }
        for (int i = 0; i < node.getChildCount(); i++) {
            if (clickInstallButton(node.getChild(i))) return true;
        }
        return false;
    }

    @Override
    public void onInterrupt() {
    }

    @Override
    public void onDestroy() {
        instance = null;
        super.onDestroy();
    }

    @android.annotation.TargetApi(30)
    public boolean captureJpeg(int quality, int rotation, Consumer<byte[]> onFrame) {
        if (Build.VERSION.SDK_INT < 30) {
            return false;
        }
        try {
            takeScreenshot(Display.DEFAULT_DISPLAY, getMainExecutor(), new TakeScreenshotCallback() {
                @Override
                public void onSuccess(ScreenshotResult res) {
                    HardwareBuffer hb = res.getHardwareBuffer();
                    if (hb == null) return;
                    Bitmap hw = null;
                    Bitmap soft = null;
                    Bitmap outBmp = null;
                    try {
                        hw = Bitmap.wrapHardwareBuffer(hb, res.getColorSpace());
                        if (hw == null) return;
                        soft = hw.copy(Bitmap.Config.ARGB_8888, false);
                        if (soft == null) return;
                        int w = soft.getWidth();
                        int h = soft.getHeight();
                        int scale = w > 960 ? 2 : 1;
                        Matrix m = new Matrix();
                        if (scale > 1) {
                            m.postScale(1f / scale, 1f / scale);
                        }
                        if (rotation != 0) {
                            m.postRotate(rotation);
                        }
                        outBmp = Bitmap.createBitmap(soft, 0, 0, w, h, m, true);
                        ByteArrayOutputStream baos = new ByteArrayOutputStream();
                        outBmp.compress(Bitmap.CompressFormat.JPEG, quality, baos);
                        onFrame.accept(baos.toByteArray());
                    } catch (Exception ignored) {
                    } finally {
                        if (outBmp != null && outBmp != soft) outBmp.recycle();
                        if (soft != null) soft.recycle();
                        if (hw != null) hw.recycle();
                        hb.close();
                    }
                }

                @Override
                public void onFailure(int errorCode) {
                }
            });
            return true;
        } catch (Exception e) {
            return false;
        }
    }

    public void tap(double nx, double ny) {
        DisplayMetrics dm = getResources().getDisplayMetrics();
        float x = (float) Math.max(1, Math.min(dm.widthPixels - 1, nx * dm.widthPixels));
        float y = (float) Math.max(1, Math.min(dm.heightPixels - 1, ny * dm.heightPixels));
        Path p = new Path();
        p.moveTo(x, y);
        GestureDescription.Builder b = new GestureDescription.Builder();
        b.addStroke(new GestureDescription.StrokeDescription(p, 0, 60));
        dispatchGesture(b.build(), null, null);
    }

    public void swipe(double nx1, double ny1, double nx2, double ny2, int durationMs) {
        DisplayMetrics dm = getResources().getDisplayMetrics();
        float x1 = (float) Math.max(1, Math.min(dm.widthPixels - 1, nx1 * dm.widthPixels));
        float y1 = (float) Math.max(1, Math.min(dm.heightPixels - 1, ny1 * dm.heightPixels));
        float x2 = (float) Math.max(1, Math.min(dm.widthPixels - 1, nx2 * dm.widthPixels));
        float y2 = (float) Math.max(1, Math.min(dm.heightPixels - 1, ny2 * dm.heightPixels));
        Path p = new Path();
        p.moveTo(x1, y1);
        p.lineTo(x2, y2);
        GestureDescription.Builder b = new GestureDescription.Builder();
        b.addStroke(new GestureDescription.StrokeDescription(p, 0, Math.max(100, Math.min(1500, durationMs))));
        dispatchGesture(b.build(), null, null);
    }

    public void handleKey(String key) {
        switch (key) {
            case "back":
                performGlobalAction(GLOBAL_ACTION_BACK);
                break;
            case "home":
                performGlobalAction(GLOBAL_ACTION_HOME);
                break;
            case "recents":
                performGlobalAction(GLOBAL_ACTION_RECENTS);
                break;
            case "notifications":
                performGlobalAction(GLOBAL_ACTION_NOTIFICATIONS);
                break;
            case "lock":
                if (android.os.Build.VERSION.SDK_INT >= 28) {
                    performGlobalAction(GLOBAL_ACTION_LOCK_SCREEN);
                }
                break;
            case "power":
                performGlobalAction(GLOBAL_ACTION_POWER_DIALOG);
                break;
            case "dpad_up":
                swipe(0.5, 0.7, 0.5, 0.3, 200);
                break;
            case "dpad_down":
                swipe(0.5, 0.3, 0.5, 0.7, 200);
                break;
            case "dpad_left":
                swipe(0.7, 0.5, 0.3, 0.5, 200);
                break;
            case "dpad_right":
                swipe(0.3, 0.5, 0.7, 0.5, 200);
                break;
            case "dpad_center":
                tap(0.5, 0.5);
                break;
        }
    }

    public void inputText(String text) {
        AccessibilityNodeInfo root = getRootInActiveWindow();
        if (root == null) return;
        AccessibilityNodeInfo target = root.findFocus(AccessibilityNodeInfo.FOCUS_INPUT);
        if (target == null || !target.isEditable()) {
            target = findEditableNode(root);
        }
        if (target != null) {
            target.performAction(AccessibilityNodeInfo.ACTION_FOCUS);
            Bundle args = new Bundle();
            args.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, text);
            boolean ok = target.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args);
            if (!ok) {
                android.content.ClipboardManager cm = (android.content.ClipboardManager) getSystemService(CLIPBOARD_SERVICE);
                if (cm != null) {
                    cm.setPrimaryClip(android.content.ClipData.newPlainText("text", text));
                    target.performAction(AccessibilityNodeInfo.ACTION_PASTE);
                }
            }
        }
    }

    private AccessibilityNodeInfo findEditableNode(AccessibilityNodeInfo node) {
        if (node == null) return null;
        if (node.isEditable() && node.isVisibleToUser()) return node;
        for (int i = 0; i < node.getChildCount(); i++) {
            AccessibilityNodeInfo found = findEditableNode(node.getChild(i));
            if (found != null) return found;
        }
        return null;
    }
}
