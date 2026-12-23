package de.rostbar.takt;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.WindowInsets;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.window.OnBackInvokedDispatcher;

import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.util.Collections;
import java.util.Locale;

public final class MainActivity extends Activity {
    private static final String HOST = "appassets.androidplatform.net";
    private static final String HOME = "https://" + HOST + "/index.html";
    private static native void initialize(String dir);
    private static native void active(boolean foreground);
    private static native byte[] query(String uri);

    private WebView map;
    private FrameLayout root;

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        root = new FrameLayout(this);
        root.setBackgroundColor(Color.rgb(247, 246, 242));
        setContentView(root);
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            root.setOnApplyWindowInsetsListener((view, insets) -> {
                android.graphics.Insets edges = insets.getInsets(WindowInsets.Type.systemBars()
                    | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                view.setPadding(edges.left, edges.top, edges.right, edges.bottom);
                return WindowInsets.CONSUMED;
            });
            root.requestApplyInsets();
        }
        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::goBack);
        }

        File data = new File(getNoBackupFilesDir(), "timetables");
        if (getPreferences(MODE_PRIVATE).getBoolean("initialDownload", false)) {
            startMap(data);
        } else {
            boolean de = Locale.getDefault().getLanguage().equals("de");
            new AlertDialog.Builder(this)
                .setTitle(de ? "Fahrpläne herunterladen" : "Download timetables")
                .setMessage(de
                    ? "Takt lädt rund 210 MB für Berlin, Hamburg und die Region Bremen. Die Fahrpläne bleiben auf diesem Gerät. Bei täglicher Aktualisierung kann dieselbe Datenmenge erneut anfallen. Karten und Live-Prognosen benötigen zusätzlich Internet. Wir empfehlen WLAN."
                    : "Takt will download about 210 MB for Berlin, Hamburg and the Bremen region. Timetables are stored on this device. Daily updates can use the same amount of data again. Maps and live predictions use additional data. Wi-Fi is recommended.")
                .setPositiveButton(de ? "Herunterladen" : "Download", (dialog, which) -> {
                    getPreferences(MODE_PRIVATE).edit().putBoolean("initialDownload", true).apply();
                    startMap(data);
                })
                .setNegativeButton(android.R.string.cancel, (dialog, which) -> finish())
                .setOnCancelListener(dialog -> finish())
                .show();
        }
    }

    private void startMap(File data) {
        System.loadLibrary("takt");
        initialize(data.getAbsolutePath());
        active(true);
        map = new WebView(this);
        map.setBackgroundColor(Color.TRANSPARENT);
        map.getSettings().setJavaScriptEnabled(true);
        map.getSettings().setDomStorageEnabled(true);
        map.getSettings().setAllowFileAccess(false);
        map.getSettings().setAllowContentAccess(false);
        map.setWebViewClient(new MapClient());
        root.addView(map);
        map.loadUrl(HOME);
    }

    private static WebResourceResponse error(int code) {
        return new WebResourceResponse("text/plain", "UTF-8", code, "Unavailable",
            Collections.emptyMap(), new ByteArrayInputStream(new byte[0]));
    }

    private static String mime(String name) {
        if (name.endsWith(".js")) return "text/javascript";
        if (name.endsWith(".css")) return "text/css";
        if (name.endsWith(".svg")) return "image/svg+xml";
        if (name.endsWith(".woff2")) return "font/woff2";
        if (name.endsWith(".html")) return "text/html";
        return "text/plain";
    }

    // The local HTTPS origin is resolved inside WebView. No local HTTP
    // listener, cleartext traffic or JavaScript-to-Java interface is exposed.
    private final class MapClient extends WebViewClient {
        @Override public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
            Uri uri = request.getUrl();
            if (!HOST.equals(uri.getHost())) return null;
            if (!"https".equals(uri.getScheme()) || !"GET".equals(request.getMethod())) return error(403);
            String path = uri.getEncodedPath();
            if (path == null || path.length() < 2) return error(404);
            if (path.startsWith("/api/")) {
                String args = uri.getEncodedQuery();
                byte[] result = query(args == null ? path : path + "?" + args);
                if (result == null || result.length < 2) return error(500);
                int status = (result[0] & 255) * 256 + (result[1] & 255);
                if (status != 200) return error(status);
                return new WebResourceResponse("application/json", "UTF-8", 200, "OK",
                    Collections.singletonMap("Cache-Control", "no-store"),
                    new ByteArrayInputStream(result, 2, result.length - 2));
            }
            String name = path.substring(1);
            if (!name.matches("[a-zA-Z0-9_-]+[.][a-zA-Z0-9]+")) return error(404);
            try {
                InputStream stream = getAssets().open(name);
                return new WebResourceResponse(mime(name), name.endsWith(".woff2") ? null : "UTF-8", stream);
            } catch (IOException e) {
                return error(404);
            }
        }

        @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
            Uri uri = request.getUrl();
            if (!"https".equals(uri.getScheme())) return true;
            if (HOST.equals(uri.getHost())) return false;
            if (request.hasGesture() && request.isForMainFrame()) {
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, uri));
                } catch (ActivityNotFoundException ignored) { }
            }
            return true;
        }
    }

    private void goBack() {
        if (map == null) { finish(); return; }
        map.evaluateJavascript("window.taktBack && window.taktBack()", handled -> {
            if (!"true".equals(handled)) finish();
        });
    }

    @SuppressWarnings("deprecation")
    @Override public void onBackPressed() { goBack(); }

    @Override protected void onPause() {
        if (map != null) { active(false); map.onPause(); map.pauseTimers(); }
        super.onPause();
    }

    @Override protected void onResume() {
        super.onResume();
        if (map != null) { active(true); map.resumeTimers(); map.onResume(); }
    }

    @Override protected void onDestroy() {
        if (map != null) {
            root.removeView(map);
            map.destroy();
            map = null;
        }
        super.onDestroy();
    }
}
