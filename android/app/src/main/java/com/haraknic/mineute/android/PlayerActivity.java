package com.haraknic.mineute.android;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.app.AlertDialog;
import android.graphics.Bitmap;
import android.graphics.Color;
import android.os.Build;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.CookieManager;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebStorage;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import android.widget.ProgressBar;

import java.io.ByteArrayInputStream;
import java.util.Collections;

import static android.view.ViewGroup.LayoutParams.MATCH_PARENT;
import static android.view.ViewGroup.LayoutParams.WRAP_CONTENT;

/** A single connection. The app supplies no JavaScript bridge or password store. */
public final class PlayerActivity extends Activity {
    static final String ORIGIN = "origin";
    private Host host;
    private FrameLayout stage;
    private WebView browser;
    private ProgressBar spinner;
    private View fullscreen;
    private boolean failed;
    private final Runnable timeout = () -> fail("The host did not respond. Check the address and network.");

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        host = Host.parse(getIntent().getStringExtra(ORIGIN));
        // Never re-enter a session after process death without a fresh connection.
        if (state != null || host == null) {
            finish();
            return;
        }
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        stage = new FrameLayout(this);
        stage.setFitsSystemWindows(true);
        stage.setBackgroundColor(Color.BLACK);
        setContentView(stage);

        browser = new WebView(this);
        configure(browser);
        stage.addView(browser, MATCH_PARENT, MATCH_PARENT);
        spinner = new ProgressBar(this);
        spinner.setContentDescription("Opening Mineute player");
        stage.addView(spinner, new FrameLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT, Gravity.CENTER));
        browser.postDelayed(timeout, 20000);
        browser.loadUrl(host.origin + "/");
    }

    @SuppressLint("SetJavaScriptEnabled")
    @SuppressWarnings("deprecation")
    private void configure(WebView player) {
        player.setBackgroundColor(Color.BLACK);
        player.setSaveEnabled(false);
        player.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
        player.setOverScrollMode(View.OVER_SCROLL_NEVER);
        player.setOnLongClickListener(v -> true);
        player.setDownloadListener((url, agent, disposition, type, length) -> {});
        CookieManager.getInstance().setAcceptCookie(false);
        WebSettings settings = player.getSettings();
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setAllowFileAccessFromFileURLs(false);
        settings.setAllowUniversalAccessFromFileURLs(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        settings.setSupportMultipleWindows(false);
        settings.setJavaScriptCanOpenWindowsAutomatically(false);
        settings.setGeolocationEnabled(false);
        settings.setCacheMode(WebSettings.LOAD_NO_CACHE);
        settings.setSupportZoom(false);
        // The host's React player reads the theme in localStorage. Controls,
        // WebRTC, canvas and audio all run inside this unprivileged WebView.
        settings.setDomStorageEnabled(true);
        settings.setJavaScriptEnabled(true);
        player.setWebViewClient(new PlayerClient());
        player.setWebChromeClient(new WebChromeClient() {
            @Override public void onShowCustomView(View view, CustomViewCallback callback) {
                if (fullscreen != null || failed) {
                    callback.onCustomViewHidden();
                    return;
                }
                fullscreen = view;
                stage.addView(view, MATCH_PARENT, MATCH_PARENT);
            }

            @Override public void onHideCustomView() {
                if (fullscreen != null) stage.removeView(fullscreen);
                fullscreen = null;
            }
        });
    }

    private final class PlayerClient extends WebViewClient {
        @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
            return !request.isForMainFrame() || request.isRedirect()
                    || !host.allows(request.getUrl().toString(), true, request.getMethod());
        }

        @Override public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
            if (host.allows(request.getUrl().toString(), request.isForMainFrame(), request.getMethod())) {
                return null;
            }
            return new WebResourceResponse("text/plain", "utf-8", 403, "Blocked",
                    Collections.emptyMap(), new ByteArrayInputStream(new byte[0]));
        }

        @Override public void onPageStarted(WebView view, String url, Bitmap favicon) {
            if (!host.allows(url, true, "GET")) fail("The host tried to leave the player page.");
        }

        @Override public void onPageFinished(WebView view, String url) {
            if (view == browser && !failed) {
                view.removeCallbacks(timeout);
                spinner.setVisibility(View.GONE);
            }
        }

        @Override public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
            if (request.isForMainFrame()) {
                fail(host.global ? "Check the address and the HTTPS certificate on the host."
                        : "Check the address, Wi-Fi network and firewall on the host.");
            }
        }

        @Override public void onReceivedHttpError(WebView view, WebResourceRequest request,
                                                  WebResourceResponse response) {
            if (request.isForMainFrame()) fail("The host returned HTTP " + response.getStatusCode() + ".");
        }

        @Override public boolean onRenderProcessGone(WebView view, RenderProcessGoneDetail detail) {
            releasePlayer();
            fail("The Android player stopped. Reconnect to resume.");
            return true;
        }
    }

    private void fail(String message) {
        if (failed || isFinishing() || isDestroyed()) return;
        failed = true;
        if (browser != null) browser.stopLoading();
        spinner.setVisibility(View.GONE);
        new AlertDialog.Builder(this).setTitle("Could not open Mineute")
                .setMessage(message)
                .setPositiveButton("Back", (dialog, which) -> finish())
                .setOnCancelListener(dialog -> finish()).show();
    }

    @Override @SuppressWarnings("deprecation")
    public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (!focused || stage == null) return;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            WindowInsetsController bars = getWindow().getInsetsController();
            if (bars != null) {
                bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                bars.hide(WindowInsets.Type.systemBars());
            }
        } else {
            stage.setSystemUiVisibility(View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                    | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_FULLSCREEN);
        }
    }

    private void releasePlayer() {
        if (browser == null) return;
        WebView player = browser;
        browser = null;
        player.removeCallbacks(timeout);
        stage.removeAllViews();
        fullscreen = null;
        player.destroy();
        WebStorage.getInstance().deleteOrigin(host.origin);
    }

    @Override protected void onStop() {
        // Rotation uses configChanges, keeping the stream alive. Actually
        // leaving the app closes the socket and lets the host release inputs.
        if (!isChangingConfigurations()) {
            releasePlayer();
            finish();
        }
        super.onStop();
    }

    @Override protected void onDestroy() {
        releasePlayer();
        super.onDestroy();
    }
}
