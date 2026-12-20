package com.haraknic.mineute.android;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.res.ColorStateList;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.os.Bundle;
import android.text.InputFilter;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.inputmethod.EditorInfo;
import android.widget.Button;
import android.widget.EditText;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

import java.util.TreeMap;

import static android.view.ViewGroup.LayoutParams.MATCH_PARENT;
import static android.view.ViewGroup.LayoutParams.WRAP_CONTENT;

public final class MainActivity extends Activity {
    private static final int TEXT = 0xfff4f7ff, MUTED = 0xffb3c2d8, ACCENT = 0xff88d1ff;
    private static final int BASE = 0xff0e1420, PANEL = 0xff192334, SURFACE = 0xff26364e;
    private SharedPreferences presets;
    private EditText address;
    private LinearLayout saved;

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        presets = getSharedPreferences("hosts", Context.MODE_PRIVATE);
        ScrollView scroll = new ScrollView(this);
        scroll.setFitsSystemWindows(true);
        scroll.setFillViewport(true);
        LinearLayout page = column();
        int inset = Math.max(dp(20), (getResources().getDisplayMetrics().widthPixels - dp(580)) / 2);
        page.setPadding(inset, dp(30), inset, dp(30));
        scroll.addView(page, MATCH_PARENT, WRAP_CONTENT);

        LinearLayout brand = row();
        ImageView icon = new ImageView(this);
        icon.setImageResource(R.drawable.mineute);
        brand.addView(icon, dp(46), dp(46));
        TextView title = text("Mineute", 24, TEXT, true);
        title.setPadding(dp(12), 0, 0, 0);
        brand.addView(title, stretch());
        brand.addView(text("v" + BuildConfig.VERSION_NAME, 12, MUTED, false));
        page.addView(brand);

        add(page, text("Connect to a Mineute", 26, TEXT, true), 28);
        add(page, text("Play a game running on your own Windows or Linux PC.", 15, MUTED, false), 6);

        LinearLayout card = column();
        card.setBackground(surface(PANEL));
        card.setPadding(dp(16), dp(18), dp(16), dp(18));
        add(page, card, 20);
        TextView label = text("Host address", 15, TEXT, true);
        card.addView(label);
        address = field("192.168.1.20:9019", 320);
        address.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        address.setId(View.generateViewId());
        label.setLabelFor(address.getId());
        address.setImeOptions(EditorInfo.IME_ACTION_GO);
        address.setOnEditorActionListener((v, action, event) -> {
            if (action != EditorInfo.IME_ACTION_GO) return false;
            connect(validate());
            return true;
        });
        add(card, address, 8);
        add(card, text("Use a private IP and port on trusted Wi-Fi. For Global, enter the full HTTPS address with its port.", 13, MUTED, false), 10);
        add(card, button("Connect", true, v -> connect(validate())), 18);
        add(card, button("Save preset", false, v -> save(validate())), 8);
        add(page, text("Saved hosts", 19, TEXT, true), 26);
        saved = column();
        page.addView(saved);
        renderPresets();
        add(page, text("Android supports playback only. Use Touch in the player for on-screen controls. Going back or leaving the app disconnects you.", 13, MUTED, false), 22);
        setContentView(scroll);
    }

    private Host validate() {
        Host host = Host.parse(address.getText().toString());
        if (host == null) {
            address.setError("Use a private IPv4 address or HTTPS host with port 1024–65535. Leave out passwords and paths.");
            address.requestFocus();
        }
        return host;
    }

    private void connect(Host host) {
        if (host == null) return;
        address.setText(host.origin);
        if (!host.global) {
            play(host);
            return;
        }
        // Confirm before WebView makes even the initial request.
        new AlertDialog.Builder(this)
                .setTitle("Trust this Global host?")
                .setMessage(host.origin + "\n\nThe host can see and log your IP address. Only continue if you trust this device.")
                .setNegativeButton("Cancel", null)
                .setPositiveButton("I trust this host", (dialog, which) -> play(host))
                .show();
    }

    private void play(Host host) {
        startActivity(new Intent(this, PlayerActivity.class)
                .putExtra(PlayerActivity.ORIGIN, host.origin));
    }

    private void save(Host host) {
        if (host == null) return;
        EditText name = field("Name (optional)", 48);
        String previous = presets.getString(host.origin, "");
        name.setText(previous);
        name.setSelectAllOnFocus(true);
        new AlertDialog.Builder(this)
                .setTitle("Save preset")
                .setMessage(host.origin)
                .setView(name)
                .setNegativeButton("Cancel", null)
                .setPositiveButton("Save", (dialog, which) -> {
                    String alias = name.getText().toString().trim();
                    presets.edit().putString(host.origin, alias.isEmpty() ? previous : alias).apply();
                    renderPresets();
                }).show();
    }

    private void renderPresets() {
        saved.removeAllViews();
        for (String key : new TreeMap<>(presets.getAll()).keySet()) {
            Host host = Host.parse(key);
            if (host == null) continue;
            String name = presets.getString(key, "");
            LinearLayout item = row();
            LinearLayout info = column();
            info.setBackground(ripple(PANEL));
            info.setPadding(dp(14), dp(12), dp(14), dp(12));
            info.addView(text(host.global ? "Global" : "Local", 12, ACCENT, true));
            if (!name.isEmpty()) add(info, text(name, 16, TEXT, true), 3);
            add(info, text(host.origin, 13, MUTED, false), 3);
            info.setFocusable(true);
            info.setOnClickListener(v -> connect(host));
            item.addView(info, stretch());
            Button remove = button("Remove", false, v -> new AlertDialog.Builder(this)
                    .setTitle("Remove preset?")
                    .setMessage(host.origin)
                    .setNegativeButton("Cancel", null)
                    .setPositiveButton("Remove", (dialog, which) -> {
                        presets.edit().remove(key).apply();
                        renderPresets();
                    }).show());
            remove.setTextSize(13);
            remove.setContentDescription("Remove " + host.origin);
            LinearLayout.LayoutParams end = new LinearLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT);
            end.leftMargin = dp(8);
            item.addView(remove, end);
            add(saved, item, 12);
        }
        if (saved.getChildCount() == 0) {
            add(saved, text("Save a host above to reconnect with a tap.", 14, MUTED, false), 8);
        }
    }

    private int dp(int size) {
        return Math.round(size * getResources().getDisplayMetrics().density);
    }

    private LinearLayout.LayoutParams stretch() {
        return new LinearLayout.LayoutParams(0, WRAP_CONTENT, 1);
    }

    private LinearLayout column() {
        LinearLayout layout = new LinearLayout(this);
        layout.setOrientation(LinearLayout.VERTICAL);
        return layout;
    }

    private LinearLayout row() {
        LinearLayout layout = new LinearLayout(this);
        layout.setGravity(Gravity.CENTER_VERTICAL);
        return layout;
    }

    private void add(LinearLayout parent, View child, int margin) {
        LinearLayout.LayoutParams layout = new LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT);
        layout.topMargin = dp(margin);
        parent.addView(child, layout);
    }

    private GradientDrawable surface(int color) {
        GradientDrawable bg = new GradientDrawable();
        bg.setColor(color);
        bg.setCornerRadius(dp(10));
        return bg;
    }

    private RippleDrawable ripple(int color) {
        return new RippleDrawable(ColorStateList.valueOf(0x33ffffff), surface(color), null);
    }

    private Button button(String label, boolean primary, View.OnClickListener handler) {
        Button button = new Button(this);
        button.setAllCaps(false);
        button.setText(label);
        button.setTextSize(16);
        button.setTextColor(primary ? BASE : TEXT);
        button.setMinHeight(dp(48));
        button.setMinWidth(0);
        button.setPadding(dp(12), dp(8), dp(12), dp(8));
        button.setBackground(ripple(primary ? ACCENT : SURFACE));
        button.setOnClickListener(handler);
        return button;
    }

    private TextView text(String value, int size, int color, boolean emphasis) {
        TextView view = new TextView(this);
        view.setText(value);
        view.setTextSize(size);
        view.setTextColor(color);
        if (emphasis) view.setTypeface(Typeface.create("sans-serif-medium", Typeface.NORMAL));
        return view;
    }

    private EditText field(String hint, int limit) {
        EditText edit = new EditText(this);
        edit.setSingleLine(true);
        edit.setHint(hint);
        edit.setTextSize(16);
        edit.setTextColor(TEXT);
        edit.setHintTextColor(MUTED);
        edit.setFilters(new InputFilter[]{new InputFilter.LengthFilter(limit)});
        edit.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        edit.setBackground(surface(BASE));
        edit.setPadding(dp(12), dp(14), dp(12), dp(14));
        return edit;
    }
}
