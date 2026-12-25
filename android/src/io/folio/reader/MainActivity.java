package io.folio.reader;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ClipData;
import android.content.Intent;
import android.content.res.AssetManager;
import android.graphics.Color;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.util.Base64;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.webkit.DownloadListener;
import android.webkit.JavascriptInterface;
import android.webkit.MimeTypeMap;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.Toast;

import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;

public class MainActivity extends Activity {
    private static final String APP_HOST = "appassets.androidplatform.net";
    private static final String APP_ORIGIN = "https://" + APP_HOST;
    // ?dev skips Service Worker registration because all assets are bundled in the APK.
    private static final String START_URL = APP_ORIGIN + "/?dev";
    private static final String WEB_ROOT = "web/";
    private static final int PAPER_COLOR = Color.parseColor("#e6e3db");

    private static final int REQ_FILE_CHOOSER = 1001;
    private static final int REQ_CREATE_DOCUMENT = 1002;

    private static final Map<String, String> EXTRA_MIME = new HashMap<>();
    static {
        EXTRA_MIME.put("html", "text/html");
        EXTRA_MIME.put("css", "text/css");
        EXTRA_MIME.put("js", "text/javascript");
        EXTRA_MIME.put("mjs", "text/javascript");
        EXTRA_MIME.put("json", "application/json");
        EXTRA_MIME.put("webmanifest", "application/manifest+json");
        EXTRA_MIME.put("wasm", "application/wasm");
        EXTRA_MIME.put("woff2", "font/woff2");
        EXTRA_MIME.put("ttf", "font/ttf");
        EXTRA_MIME.put("pfb", "application/octet-stream");
        EXTRA_MIME.put("bcmap", "application/octet-stream");
        EXTRA_MIME.put("bin", "application/octet-stream");
        EXTRA_MIME.put("webp", "image/webp");
        EXTRA_MIME.put("png", "image/png");
        EXTRA_MIME.put("svg", "image/svg+xml");
        EXTRA_MIME.put("ico", "image/x-icon");
        EXTRA_MIME.put("txt", "text/plain");
        EXTRA_MIME.put("md", "text/markdown");
    }

    private WebView webView;
    private ValueCallback<Uri[]> filePathCallback;

    private final Object exportLock = new Object();
    private File pendingExportFile;
    private OutputStream activeExportStream;

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(PAPER_COLOR);
        setContentView(root);
        applySystemBarsAndInsets(root);

        try {
            webView = new WebView(this);
            webView.setBackgroundColor(PAPER_COLOR);
            webView.setOverScrollMode(View.OVER_SCROLL_NEVER);

            WebSettings settings = webView.getSettings();
            settings.setJavaScriptEnabled(true);
            settings.setDomStorageEnabled(true);
            settings.setDatabaseEnabled(true);
            settings.setAllowFileAccess(false);
            settings.setAllowContentAccess(true);
            settings.setUseWideViewPort(true);
            settings.setLoadWithOverviewMode(true);
            settings.setBuiltInZoomControls(false);
            settings.setDisplayZoomControls(false);
            settings.setMediaPlaybackRequiresUserGesture(false);
            settings.setSupportMultipleWindows(false);

            webView.addJavascriptInterface(new SaveBridge(), "FolioAndroid");
            webView.setWebViewClient(new LocalAssetClient(getAssets()));
            webView.setWebChromeClient(new FileChooserChromeClient());
            webView.setDownloadListener(new ExportDownloadListener());

            root.addView(webView, new FrameLayout.LayoutParams(
                    FrameLayout.LayoutParams.MATCH_PARENT,
                    FrameLayout.LayoutParams.MATCH_PARENT));

            if (savedInstanceState != null) {
                webView.restoreState(savedInstanceState);
            } else {
                webView.loadUrl(START_URL);
            }
        } catch (Throwable t) {
            showStartupError(root, t);
        }
    }

    private void showStartupError(FrameLayout root, Throwable t) {
        android.widget.ScrollView scroll = new android.widget.ScrollView(this);
        scroll.setBackgroundColor(PAPER_COLOR);
        android.widget.TextView tv = new android.widget.TextView(this);
        tv.setTextColor(Color.parseColor("#222222"));
        tv.setTextSize(14f);
        tv.setPadding(48, 48, 48, 48);
        tv.setTextIsSelectable(true);
        java.io.StringWriter sw = new java.io.StringWriter();
        t.printStackTrace(new java.io.PrintWriter(sw));
        tv.setText("Folio could not start WebView on this device.\n\n"
                + "Try updating \"Android System WebView\" in Google Play Store.\n\n"
                + "Details:\n" + sw.toString());
        scroll.addView(tv);
        root.removeAllViews();
        root.addView(scroll, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT,
                FrameLayout.LayoutParams.MATCH_PARENT));
    }

    private void applySystemBarsAndInsets(View root) {
        try {
            getWindow().setStatusBarColor(PAPER_COLOR);
            getWindow().setNavigationBarColor(PAPER_COLOR);
        } catch (Throwable ignored) {
        }

        View decor = getWindow().getDecorView();
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            try {
                // Must run after setContentView() so PhoneWindow.mDecor is initialized (avoids NPE on API 30+/One UI 9.0).
                WindowInsetsController controller = decor != null ? decor.getWindowInsetsController() : null;
                if (controller == null) {
                    controller = getWindow().getInsetsController();
                }
                if (controller != null) {
                    int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                            | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                    controller.setSystemBarsAppearance(mask, mask);
                }
            } catch (Throwable ignored) {
            }
            root.setOnApplyWindowInsetsListener((v, insets) -> {
                Insets bars = insets.getInsets(
                        WindowInsets.Type.systemBars()
                                | WindowInsets.Type.displayCutout()
                                | WindowInsets.Type.ime());
                v.setPadding(bars.left, bars.top, bars.right, bars.bottom);
                return WindowInsets.CONSUMED;
            });
        } else {
            int flags = View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                flags |= View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
            }
            if (decor != null) {
                decor.setSystemUiVisibility(flags);
            }
            root.setOnApplyWindowInsetsListener((v, insets) -> {
                v.setPadding(
                        insets.getSystemWindowInsetLeft(),
                        insets.getSystemWindowInsetTop(),
                        insets.getSystemWindowInsetRight(),
                        insets.getSystemWindowInsetBottom());
                return insets.consumeSystemWindowInsets();
            });
        }
        root.requestApplyInsets();
    }

    private final class LocalAssetClient extends WebViewClient {
        private final AssetManager assets;

        LocalAssetClient(AssetManager assets) {
            this.assets = assets;
        }

        @Override
        public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
            Uri uri = request.getUrl();
            if (uri == null || !"https".equalsIgnoreCase(uri.getScheme()) || !APP_HOST.equalsIgnoreCase(uri.getHost())) {
                return null;
            }

            String reqPath = uri.getPath();
            if (reqPath == null || reqPath.isEmpty() || "/".equals(reqPath)) {
                reqPath = "index.html";
            } else if (reqPath.startsWith("/")) {
                reqPath = reqPath.substring(1);
            }

            if (reqPath.contains("..") || reqPath.contains("\\")) {
                return errorResponse(403, "Forbidden");
            }

            String assetPath = WEB_ROOT + reqPath;
            try {
                InputStream is = assets.open(assetPath);
                String mime = mimeTypeFor(reqPath);
                String encoding = isTextMime(mime) ? "UTF-8" : null;
                Map<String, String> headers = new HashMap<>();
                headers.put("Access-Control-Allow-Origin", APP_ORIGIN);
                if ("index.html".equals(reqPath) || "manifest.webmanifest".equals(reqPath) || "sw.js".equals(reqPath)) {
                    headers.put("Cache-Control", "no-cache");
                } else {
                    headers.put("Cache-Control", "public, max-age=86400");
                }
                return new WebResourceResponse(mime, encoding, 200, "OK", headers, is);
            } catch (IOException e) {
                return errorResponse(404, "Not Found");
            }
        }

        @Override
        public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
            Uri uri = request.getUrl();
            if (uri != null && APP_HOST.equalsIgnoreCase(uri.getHost())) {
                return false;
            }
            if (uri != null && ("http".equalsIgnoreCase(uri.getScheme()) || "https".equalsIgnoreCase(uri.getScheme()))) {
                try {
                    startActivity(new Intent(Intent.ACTION_VIEW, uri));
                } catch (Exception ignored) {
                }
            }
            return true;
        }

        @Override
        public boolean onRenderProcessGone(WebView view, android.webkit.RenderProcessGoneDetail detail) {
            if (view == webView && view.getParent() instanceof FrameLayout) {
                FrameLayout parent = (FrameLayout) view.getParent();
                view.destroy();
                webView = null;
                boolean crashed = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && detail != null && detail.didCrash();
                showStartupError(parent, new RuntimeException(
                        crashed ? "WebView renderer process crashed." : "WebView renderer process was terminated by the system."));
            }
            return true;
        }
    }

    private final class FileChooserChromeClient extends WebChromeClient {
        @Override
        public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback, FileChooserParams params) {
            if (filePathCallback != null) {
                filePathCallback.onReceiveValue(null);
                filePathCallback = null;
            }
            filePathCallback = callback;

            Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
            intent.addCategory(Intent.CATEGORY_OPENABLE);
            // Use */* so Android file managers always show .epub, .md, and .zip backups.
            intent.setType("*/*");

            boolean allowMultiple = params != null && params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE;
            intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, allowMultiple);

            try {
                startActivityForResult(Intent.createChooser(intent, "Selecionar arquivo"), REQ_FILE_CHOOSER);
                return true;
            } catch (Exception e) {
                filePathCallback = null;
                Toast.makeText(MainActivity.this, "Não foi possível abrir o seletor de arquivos.", Toast.LENGTH_SHORT).show();
                return false;
            }
        }
    }

    private final class ExportDownloadListener implements DownloadListener {
        @Override
        public void onDownloadStart(String url, String userAgent, String contentDisposition, String mimetype, long contentLength) {
            String filename = URLUtil.guessFileName(url, contentDisposition, mimetype);
            if (filename == null || filename.trim().isEmpty()) {
                filename = "folio-export";
            }
            String safeMime = (mimetype == null || mimetype.trim().isEmpty()) ? "application/octet-stream" : mimetype;

            if (url.startsWith("blob:") || url.startsWith("data:")) {
                String js = "(async function(u, name, mime) {"
                        + "  try {"
                        + "    const res = await fetch(u);"
                        + "    const buf = new Uint8Array(await res.arrayBuffer());"
                        + "    if (!FolioAndroid.beginSave(name, mime)) return;"
                        + "    const chunk = 196608;" // divisible by 3 for clean base64 chunks
                        + "    for (let i = 0; i < buf.length; i += chunk) {"
                        + "      const slice = buf.subarray(i, Math.min(i + chunk, buf.length));"
                        + "      let bin = '';"
                        + "      for (let j = 0; j < slice.length; j += 8192) {"
                        + "        bin += String.fromCharCode.apply(null, slice.subarray(j, Math.min(j + 8192, slice.length)));"
                        + "      }"
                        + "      if (!FolioAndroid.writeChunk(btoa(bin))) return;"
                        + "    }"
                        + "    FolioAndroid.finishSave(name, mime);"
                        + "  } catch (e) {"
                        + "    FolioAndroid.abortSave(String(e));"
                        + "  }"
                        + "})(" + JSONObject.quote(url) + "," + JSONObject.quote(filename) + "," + JSONObject.quote(safeMime) + ");";
                webView.evaluateJavascript(js, null);
            }
        }
    }

    private final class SaveBridge {
        @JavascriptInterface
        public boolean beginSave(String filename, String mime) {
            synchronized (exportLock) {
                closeExportStreamLocked();
                deletePendingExportLocked();
                try {
                    File tmp = File.createTempFile("folio-export-", ".tmp", getCacheDir());
                    activeExportStream = new FileOutputStream(tmp);
                    pendingExportFile = tmp;
                    return true;
                } catch (IOException e) {
                    runOnUiThread(() -> Toast.makeText(MainActivity.this,
                            "Erro ao preparar arquivo: " + e.getMessage(), Toast.LENGTH_SHORT).show());
                    return false;
                }
            }
        }

        @JavascriptInterface
        public boolean writeChunk(String base64Chunk) {
            synchronized (exportLock) {
                if (activeExportStream == null) {
                    return false;
                }
                try {
                    byte[] bytes = Base64.decode(base64Chunk, Base64.DEFAULT);
                    activeExportStream.write(bytes);
                    return true;
                } catch (Exception e) {
                    closeExportStreamLocked();
                    deletePendingExportLocked();
                    runOnUiThread(() -> Toast.makeText(MainActivity.this,
                            "Erro ao gravar arquivo: " + e.getMessage(), Toast.LENGTH_SHORT).show());
                    return false;
                }
            }
        }

        @JavascriptInterface
        public void finishSave(String filename, String mime) {
            synchronized (exportLock) {
                closeExportStreamLocked();
                if (pendingExportFile == null) {
                    return;
                }
            }
            runOnUiThread(() -> {
                Intent intent = new Intent(Intent.ACTION_CREATE_DOCUMENT);
                intent.addCategory(Intent.CATEGORY_OPENABLE);
                intent.setType((mime == null || mime.isEmpty()) ? "application/octet-stream" : mime);
                intent.putExtra(Intent.EXTRA_TITLE, filename);
                try {
                    startActivityForResult(intent, REQ_CREATE_DOCUMENT);
                } catch (Exception e) {
                    cleanupPendingExport();
                    Toast.makeText(MainActivity.this,
                            "Não foi possível abrir o seletor para salvar.", Toast.LENGTH_SHORT).show();
                }
            });
        }

        @JavascriptInterface
        public void abortSave(String reason) {
            cleanupPendingExport();
            runOnUiThread(() -> Toast.makeText(MainActivity.this,
                    "Falha ao exportar arquivo.", Toast.LENGTH_SHORT).show());
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);

        if (requestCode == REQ_FILE_CHOOSER) {
            if (filePathCallback == null) {
                return;
            }
            Uri[] results = null;
            if (resultCode == RESULT_OK && data != null) {
                ClipData clip = data.getClipData();
                if (clip != null && clip.getItemCount() > 0) {
                    results = new Uri[clip.getItemCount()];
                    for (int i = 0; i < clip.getItemCount(); i++) {
                        results[i] = clip.getItemAt(i).getUri();
                    }
                } else if (data.getData() != null) {
                    results = new Uri[]{data.getData()};
                }
            }
            filePathCallback.onReceiveValue(results);
            filePathCallback = null;
            return;
        }

        if (requestCode == REQ_CREATE_DOCUMENT) {
            if (resultCode == RESULT_OK && data != null && data.getData() != null) {
                Uri target = data.getData();
                File src;
                synchronized (exportLock) {
                    src = pendingExportFile;
                    pendingExportFile = null;
                }
                if (src != null) {
                    new Thread(() -> copyExportFile(src, target)).start();
                }
            } else {
                cleanupPendingExport();
            }
        }
    }

    private void copyExportFile(File src, Uri target) {
        try (InputStream in = new FileInputStream(src);
             OutputStream out = getContentResolver().openOutputStream(target)) {
            if (out == null) {
                throw new IOException("Destino indisponível");
            }
            byte[] buf = new byte[65536];
            int n;
            while ((n = in.read(buf)) >= 0) {
                out.write(buf, 0, n);
            }
            out.flush();
            runOnUiThread(() -> Toast.makeText(MainActivity.this, "Arquivo salvo.", Toast.LENGTH_SHORT).show());
        } catch (IOException e) {
            runOnUiThread(() -> Toast.makeText(MainActivity.this,
                    "Erro ao salvar arquivo: " + e.getMessage(), Toast.LENGTH_SHORT).show());
        } finally {
            //noinspection ResultOfMethodCallIgnored
            src.delete();
        }
    }

    private void cleanupPendingExport() {
        synchronized (exportLock) {
            closeExportStreamLocked();
            deletePendingExportLocked();
        }
    }

    private void closeExportStreamLocked() {
        if (activeExportStream != null) {
            try {
                activeExportStream.close();
            } catch (IOException ignored) {
            }
            activeExportStream = null;
        }
    }

    private void deletePendingExportLocked() {
        if (pendingExportFile != null) {
            //noinspection ResultOfMethodCallIgnored
            pendingExportFile.delete();
            pendingExportFile = null;
        }
    }

    private static WebResourceResponse errorResponse(int statusCode, String reason) {
        Map<String, String> headers = new HashMap<>();
        headers.put("Cache-Control", "no-store");
        return new WebResourceResponse(
                "text/plain",
                "UTF-8",
                statusCode,
                reason,
                headers,
                new ByteArrayInputStream(reason.getBytes(StandardCharsets.UTF_8)));
    }

    private static String mimeTypeFor(String path) {
        int dot = path.lastIndexOf('.');
        if (dot >= 0 && dot + 1 < path.length()) {
            String ext = path.substring(dot + 1).toLowerCase(Locale.ROOT);
            String custom = EXTRA_MIME.get(ext);
            if (custom != null) {
                return custom;
            }
            String system = MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext);
            if (system != null) {
                return system;
            }
        }
        return "application/octet-stream";
    }

    private static boolean isTextMime(String mime) {
        return mime.startsWith("text/")
                || mime.equals("application/json")
                || mime.equals("application/manifest+json")
                || mime.equals("image/svg+xml");
    }

    @Override
    public void onBackPressed() {
        if (webView != null && webView.canGoBack()) {
            webView.goBack();
        } else {
            super.onBackPressed();
        }
    }

    @Override
    protected void onSaveInstanceState(Bundle outState) {
        super.onSaveInstanceState(outState);
        if (webView != null) {
            webView.saveState(outState);
        }
    }

    @Override
    protected void onPause() {
        if (webView != null) {
            webView.onPause();
        }
        super.onPause();
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (webView != null) {
            webView.onResume();
        }
    }

    @Override
    protected void onDestroy() {
        cleanupPendingExport();
        if (filePathCallback != null) {
            filePathCallback.onReceiveValue(null);
            filePathCallback = null;
        }
        if (webView != null) {
            webView.destroy();
            webView = null;
        }
        super.onDestroy();
    }
}
