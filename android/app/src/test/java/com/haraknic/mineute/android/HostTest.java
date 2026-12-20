package com.haraknic.mineute.android;

import org.junit.Test;
import static org.junit.Assert.*;

public class HostTest {
    @Test public void normalizesPrivateAddressesForPresets() {
        for (String ip : new String[]{"10.0.0.3", "172.16.0.1", "172.31.255.1", "192.168.10.22"}) {
            Host local = Host.parse(ip + ":9019");
            assertFalse(local.global);
            assertEquals("http://" + ip + ":9019", local.origin);
            assertEquals(local.origin, Host.parse(" HTTP://" + ip + ":9019/ ").origin);
        }
    }

    @Test public void requiresTrustForAllHttpsOrigins() {
        Host secure = Host.parse("HTTPS://PC.Example.Org:1024/");
        assertTrue(secure.global);
        assertEquals("https://pc.example.org:1024", secure.origin);
        assertTrue(Host.parse("https://192.168.1.1:65535").global);
    }

    @Test public void rejectsUnsafeOrAmbiguousAddresses() {
        for (String invalid : new String[]{null, "", "http://pc.example.org:9019",
                "8.8.8.8:9019", "127.0.0.1:9019", "169.254.1.1:9019", "172.32.0.1:9019",
                "172.15.0.1:9019", "10.1:9019", "10.1.1.256:9019", "010.0.0.1:9019",
                "10.1.1.1:1023", "192.168.0.1:65536", "10.1.1.1", "10.1.1.1:09019",
                "https://user:pass@pc.example.org:9019", "https://pc..example:9019",
                "https://pc.example:9019?q=secret", "10.0.0.1:9019/#token",
                "10.0.0.1:9019/play", "file:///test", "javascript:alert(1)"}) {
            assertNull(invalid, Host.parse(invalid));
        }
    }

    @Test public void blocksNavigationAwayFromPlayer() {
        Host host = Host.parse("https://pc.example:9019");
        assertTrue(host.allows(host.origin + "/", true, "GET"));
        assertTrue(host.allows(host.origin + "/assets/main.js", false, "GET"));
        assertFalse(host.allows(host.origin + "/assets/main.js", true, "GET"));
        assertFalse(host.allows(host.origin + "/", true, "POST"));
        for (String invalid : new String[]{"http://pc.example:9019/", "https://pc.example:9018/",
                "https://pc.example:9019@evil.example/", "file:///sdcard/example",
                "intent://pc.example:9019", "content://pc.example:9019/", "javascript:alert(1)"}) {
            assertFalse(host.allows(invalid, false, "GET"));
            assertFalse(host.allows(invalid, true, "GET"));
        }
    }
}
