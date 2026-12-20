package com.haraknic.mineute.android;

import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Only an unambiguous Mineute origin can become a preset or player address. */
final class Host {
    private static final Pattern ENDPOINT = Pattern.compile(
            "(?:(https?)://)?([a-z0-9.-]{1,253}):([1-9][0-9]{3,4})/?");
    private static final Pattern LABEL = Pattern.compile("[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?");

    final boolean global;
    final String origin;

    private Host(boolean global, String address, int port) {
        this.global = global;
        origin = (global ? "https://" : "http://") + address + ":" + port;
    }

    static Host parse(String input) {
        if (input == null || input.length() > 320) return null;
        Matcher parts = ENDPOINT.matcher(input.trim().toLowerCase(Locale.ROOT));
        if (!parts.matches()) return null;
        boolean global = "https".equals(parts.group(1));
        String host = parts.group(2);
        int port = Integer.parseInt(parts.group(3));
        if (port < 1024 || port > 65535) return null;
        String[] labels = host.split("\\.", -1);
        if (host.matches("[0-9.]+")) {
            if (labels.length != 4) return null;
            int[] address = new int[4];
            for (int i = 0; i < address.length; i++) {
                String label = labels[i];
                if (!label.matches("0|[1-9][0-9]{0,2}")) return null;
                address[i] = Integer.parseInt(label);
                if (address[i] > 255) return null;
            }
            boolean local = address[0] == 10
                    || (address[0] == 172 && address[1] >= 16 && address[1] <= 31)
                    || (address[0] == 192 && address[1] == 168);
            if (!global && !local) return null;
        } else {
            if (!global || labels.length < 2 || !labels[labels.length - 1].matches("[a-z].*")) return null;
            for (String label : labels) if (!LABEL.matcher(label).matches()) return null;
        }
        return new Host(global, host, port);
    }

    // WebView supplies fully qualified, normalized request URLs. Navigation
    // stays at the root player and subresources must share its exact origin.
    boolean allows(String url, boolean mainFrame, String method) {
        if (!"GET".equals(method) || url == null || url.indexOf('\\') >= 0) return false;
        if (url.equals(origin) || url.equals(origin + "/")) return true;
        return !mainFrame && url.startsWith(origin + "/");
    }
}
