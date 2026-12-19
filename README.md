# Mineute

An experimental personal game streamer built with Go, Wails 2, React and Fluent UI. Host one windowed game at a time. Play in a browser on another device. The desktop launcher opens the player in the system browser.

| Device | Hosting | Playing |
| --- | --- | --- |
| Windows x64 | FFmpeg with gdigrab and hwnd support | Browser or desktop launcher |
| Linux x64 | X11, Bubblewrap, xdotool and FFmpeg with x11grab | Browser or desktop launcher |
| macOS Apple silicon | Disabled | Browser or desktop launcher |
| iOS and Android | Disabled | Mobile browser with touch controls |

## First local session

1. Install the desktop package on the host. Windows requires WebView2. On Linux install WebKitGTK 4.1 and GTK 3, make the AppImage executable and ensure Bubblewrap has permission to create namespaces. Use an unprivileged account.
2. Install FFmpeg on the host and put it on PATH. For Linux, install xdotool and bubblewrap too. Restart Mineute after changing PATH.
3. Pick **Add game** and select a trusted executable directly. Choose a simple windowed game with keyboard controls. Launchers, anti-cheat, exclusive fullscreen, raw input, games that spawn helpers, and games that require network or writable installation files may fail.
4. Select **Start a Mineute**, choose Local, then set the eight unique control keys. Review the warning. Keep the game visible and unminimized. Stopping the session terminates the game, so save first.
5. On the second device, open the displayed HTTP address for your router's subnet, including the port, or paste it into **Connect to a Mineute**. The first player gets control. Later players wait in order and take over the same game state when the current player leaves.

**Only use Local on a trusted, isolated network.** Local HTTP has no encryption or password. Mineute checks private IPv4 subnets on all interfaces, including virtual and VPN adapters. This cannot prove devices share a physical router. Everyone with access can see and control the game. Never expose a local session through a proxy, tunnel or port forwarding.

## Remote access

Global is for your own devices. Sharing with friends is unsupported. Never give access to strangers. Prefer private routing between your devices. Mineute does not configure routers, issue certificates, host a relay or traverse NAT.

Set MINEUTE_CERT and MINEUTE_KEY in the host process environment to paths to a PEM certificate chain and its private key. Choose Global, enter the matching DNS hostname without a scheme or port, and supply a strong unique password of at least 12 characters. Use the full HTTPS URL from the host. The browser must trust the certificate. The listener accepts up to 30 Global connection attempts per minute across all clients.

The server sees the connecting address on the initial page request, before the browser can display its warning. Up to 40 recent playing addresses, IP blocks and daily totals persist in Mineute/history.json under the OS user config directory. Blocking disconnects that address. Shared addresses can affect multiple players. Hours update on disconnect and count toward the session's start day.

## Controls and quality

- Use the mapped keys, touchscreen, or a browser-recognized Xbox or PlayStation controller. The D-pad, left stick directions and four face buttons translate into key events. This is digital input only. Some browsers require HTTPS for gamepads. Press a controller button after connecting.
- The overlay shows incoming frames per second, WebSocket round-trip time and the local address for LAN sessions only. Video is MJPEG over WebSocket up to 1280 pixels wide. Try 15 FPS over slower links. This alpha has no adaptive bitrate.
- Audio defaults to off. Enter an exact DirectShow loopback device name or PulseAudio monitor source under Settings. A wrong device can result in silence or share unintended audio. Stereo PCM uses about 1.54 Mbps in addition to video.
- Game selection is manual. There is no Steam scan, mouse forwarding, native virtual controller, native mobile package or automatic game artwork yet.

## Security limits

Treat every game and every client as trusted. Mineute sends a limited set of keys to a game window, with no remote shell or arbitrary executable selection. Windows uses a single-process Job Object with UI restrictions. Linux uses Bubblewrap with read-only host files, a private temporary directory and network namespace. **These are partial safeguards.** Windows games still run as your user. Linux games can read host files and access X11 and devices. Game consoles, file dialogs and game vulnerabilities could still enable code execution or leak data. Use a dedicated account or disposable machine with no sensitive data. This alpha has not undergone a security audit.

## Development and releases

Install Go as specified in go.mod, Node 24, Wails 2.17.4 and the platform build dependencies. Use `wails dev` or `wails build`. For Linux add `-tags webkit2_41`. For the Windows installer install NSIS and use `wails build -nsis`.

Work on feature branches and open a pull request against main. GitHub Actions runs race-enabled Go tests and vet on three operating systems. Linux also tests the FFmpeg stream and input cleanup. Packages builds unsigned desktop artifacts for review. After green checks and merge, push an annotated SemVer tag such as `v0.1.0-alpha.1` on the merged commit. Actions rebuilds and publishes the three desktop downloads, marking prerelease tags accordingly.
