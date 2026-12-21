# Mineute

An experimental personal game streamer built with Go, Wails 2, React and Fluent UI. Host one windowed game at a time. Play directly in the launcher or open the host address in a browser. Windows and Linux open a native Mineute player window with Go networking, input, graphics and audio. Install FFmpeg on the client for H.264 playback. JPEG works without it. macOS and the mobile apps use a built-in webview.

| Device | Hosting | Playing |
| --- | --- | --- |
| Windows x64 | FFmpeg with gfxcapture and hwnd support, or gdigrab fallback | Browser or desktop launcher |
| Linux x64 | X11, Bubblewrap, xdotool and FFmpeg with x11grab | Browser or desktop launcher |
| macOS Intel and Apple silicon | Disabled | Browser or desktop launcher |
| iPhone and iPad | Disabled | Mobile browser or [SwiftUI client](ios/README.md) with touch controls |
| Android | Disabled | Mobile browser or Android app with touch controls |

## Runtime setup

Download the [release](https://github.com/haraknic/Mineute/releases) for your platform. Restart Mineute after setup so it sees PATH changes.

- **Windows x64** · Install Mineute-Setup.exe and open **Mineute Dependencies** in the Start menu. The installer includes [Setup-Mineute.ps1](scripts/Setup-Mineute.ps1), also available separately. It checks WebView2 and FFmpeg and uses Microsoft App Installer (WinGet) for missing packages. The prompts offer ViGEmBus for virtual gamepads and VB-CABLE for audio routing. Accept only the drivers you need. The script checks each download against a pinned SHA-256 hash and validates the publisher signature before opening the vendor installer. Complete the installer and reboot if requested. No driver is installed at app startup.
- **PowerShell** · Run `./Setup-Mineute.ps1 -CheckOnly` for a local inventory or `./Setup-Mineute.ps1 -VerifyDownloads` to check both driver packages without installing them. Running it without switches installs missing core packages. Add `-Gamepad` or `-Cable` to request the respective driver. The [ViGEmBus project is retired](https://docs.nefarius.at/projects/ViGEm/End-of-Life/).
- **Ubuntu 24.04 or Debian** · Download [setup-mineute.sh](scripts/setup-mineute.sh) and run `bash setup-mineute.sh` as your desktop user. It installs missing APT packages including FFmpeg, WebKitGTK, GTK, X11 libraries, ALSA, FUSE, Bubblewrap and xdotool. Use `--check` for a dry run. Add `--gamepad` on the host to load uinput and grant your account write access for this boot. This allows programs running as that account to generate system-wide input. Repeat after reboot if needed. Other distributions can use the package list in the script as a reference.
- **Android 8 or later** · Download the signed `Mineute.apk` on your phone or tablet. Open it and allow installation from your download app if prompted. Keep Android System WebView current. Use the same release source for upgrades.
- **iPhone and iPad on iOS 16 or later** · [Sign and provision](ios/README.md) `Mineute-unsigned.ipa` before installing it, or use Safari to play without signing.
- **macOS** · Playback uses system WebKit.

On either mobile app, enter the host address with its port, save an optional preset and tap **Connect to a Mineute**. Use Local only on a trusted LAN. For Global, enter the full HTTPS address with a trusted certificate. Confirm the host before connecting and enter the password in the player. Rotate your device and tap **Touch** for on-screen controls. Leaving the app disconnects the session.

## Saved hosts

In **Connect to a Mineute**, enter an address with the port, add an optional name and click **Save preset**. Select a saved host to fill the address, then click **Connect**. Re-entering a saved LAN address with or without `http://` recalls its name. Choose **Update preset** with a new name to rename it. A blank name keeps the existing one. The × button removes it. Presets stay in the launcher on that device. They exclude credentials and Global connections still require trust confirmation.

## First local session

1. Install the desktop package on the host. Windows requires WebView2. On Linux install WebKitGTK 4.1 and GTK 3, make the AppImage executable and ensure Bubblewrap has permission to create namespaces. Use an unprivileged account.
2. Install FFmpeg on the host and put it on PATH. For Linux, install xdotool and bubblewrap too. Restart Mineute after changing PATH.
3. Pick **Add game** and select a trusted executable directly. Choose a simple windowed game with keyboard controls. Launchers, anti-cheat, exclusive fullscreen, raw input, games that spawn helpers, and games that require network or writable installation files may fail.
4. Select **Start a Mineute**, choose Local, then choose a per-IP playtime limit and configure Controls. Unlimited is the default. Time starts with the first frame, includes pauses, and carries across reconnects until the host stops this Mineute. Waiting in line is free. Devices sharing a public IP share the limit. Review the warning. Keep the game visible while playing. In the Windows player menu, Minimize pauses capture until Focus, Restore or Maximize. Stopping the session terminates the game, so save first.
5. On the second device, open the displayed HTTP address for your router's subnet, including the port, or paste it into **Connect to a Mineute**. The first player gets control. Later players wait in order and take over the same game state when the current player leaves.

**Only use Local on a trusted, isolated network.** Local HTTP has no encryption or password. Mineute checks private IPv4 subnets on all interfaces, including virtual and VPN adapters. This cannot prove devices share a physical router. Everyone with access can see and control the game. Never expose a local session through a proxy, tunnel or port forwarding.

## Remote access

Global is for your own devices. Sharing with friends is unsupported. Never give access to strangers. Prefer private routing between your devices. Mineute does not configure routers, issue certificates, host a relay or traverse NAT.

Read **Before you host** before selecting **Yeah sure I agree**. Choosing **Go Local (much safer)?** returns to the session settings with Local selected. You still need to review and confirm the local session before it starts.

Set MINEUTE_CERT and MINEUTE_KEY in the host process environment to paths to a PEM certificate chain and its private key. Choose Global, enter the matching DNS hostname without a scheme or port, and supply a strong unique password of at least 12 characters. Use the full HTTPS URL from the host. The browser must trust the certificate. The listener accepts up to 30 Global connection attempts per minute across all clients.

The server sees the connecting address on the initial page request, before the browser can display its warning. Up to 40 recent playing addresses, IP blocks and daily totals persist in Mineute/history.json under the OS user config directory. Blocking disconnects that address. Shared addresses can affect multiple players. Hours update on disconnect and count toward the session's start day.

## Controls and quality

- In the browser or embedded web player, press **F6** to switch between the game and stream toolbar. Entering the toolbar releases held keyboard inputs. Use the arrow keys to navigate, Enter or Space to activate a control and Escape to close the Window menu.

- Under **Start a Mineute → Touch & controller**, turn on **Virtual gamepad** before starting for Xbox-style input with both sticks, analog triggers, shoulders, face buttons, D-pad, stick clicks, Start and Back. The first recognized Xbox or PlayStation controller supplies input. Touch maps to the D-pad and A/B/X/Y. The virtual controller is system-wide. Windows x64 requires an existing [ViGEmBus installation](https://docs.nefarius.at/projects/ViGEm/End-of-Life/) (retired driver). The installer includes only the client DLL and license. Linux requires access to /dev/uinput. Leave the switch off for keyboard mapping without a driver. Some browsers require HTTPS for controllers.
- In the native window use F7 to minimize the game, F8 to focus, F9 to maximize, F10 to restore (Windows hosts), and F11 to toggle fullscreen. Close the player to disconnect. The host requests focus back from other apps during active play, except when Mineute has focus or the game was deliberately minimized. The OS can refuse. Remote Win, Ctrl and Alt keys are blocked.
- Click, drag, scroll or tap inside the picture. The player also forwards letters, digits, arrows, Escape, Enter, Tab, Backspace and Space. Windows hosts support Focus, Minimize, Maximize and Restore in the Window menu. Keep the game in the foreground on the host. Windows sends foreground scan codes and Linux uses X11 key events. Shift is available for sprinting. Use Window → Focus or click the game on the host if a focus warning appears. Turn off Foreground keyboard input for window messages only. The host releases held keys after a focus change or disconnect. Games using raw input, relative mouse motion or rejecting synthetic messages may ignore it. Hosts can disable mouse or Windows window commands under Settings before starting.
- CPU Motion JPEG is the default. For direct H.264 decoding, enable GPU encoding on the host and use the desktop client or a browser with WebCodecs in a secure context. Plain LAN HTTP can fall back to JPEG. Chrome, Edge and system webviews vary by device. Refresh both ends after upgrading.
- Windows Graphics Capture targets the selected HWND. For compatible NVENC and AMF encoders, the host first tries D3D11 scaling and hardware encoding without downloading the captured surface. If that fails, Mineute retries with conversion in system memory and hardware encoding, then CPU encoding. Older FFmpeg builds can fall back to GDI. Turn off Windows Graphics Capture if needed. On Linux, X11 capture can feed Quick Sync, NVENC, AMF or VA-API through system memory.
- Video starts over WebSocket and switches to an unordered WebRTC data channel over UDP when direct connectivity succeeds. No STUN or TURN servers are configured. On connection failure or sustained loss of displayed frames, playback continues on the reliable connection. Input, audio and authentication stay on WebSocket. WebRTC can expose network interface addresses to the peer.
- The overlay reports displayed frame submissions per second, control round-trip time, capture path, encoder and transport. Adaptive bitrate uses delivery feedback to adjust the transmitted video budget by skipping independent frames. GPU bitrate controls the initial encoder target. No platform guarantees 120 FPS. Try a 960 px maximum width and 60 FPS before raising the ceiling to 90 or 120 FPS.
- Audio defaults to off. Enter an exact DirectShow loopback device name or PulseAudio monitor source under Settings. A wrong device can result in silence or share unintended audio. Stereo PCM uses about 1.54 Mbps in addition to video.
- Game selection is manual. There is no Steam scan or automatic game artwork yet.

### Audio and cursor troubleshooting

For VB-CABLE, route the game to CABLE Input and set Mineute's capture device to `CABLE Output (VB-Audio Virtual Cable)`. Start with the 100 ms buffer. Try 160 ms for intermittent gaps or 60 ms for less delay on a steady connection. Restart the hosting session after changing settings. If the overlay reports a capture failure, check the device name and that FFmpeg can open it.

If clicks work but the game ignores movement, enable **Sync host cursor** under Settings on Windows. This lets the player move your physical cursor only over the foreground game window. Leave it off if you need independent control of the host cursor. It does not emulate raw mouse input.

## Desktop updates

The title bar, sidebar and Settings show your installed version. Settings remembers the release stream, initially matching your installed build. Stable follows final releases. Beta includes release candidates and stable builds. Alpha also includes alpha builds. Switching streams never downgrades your installation.

At startup the desktop app checks the latest 100 GitHub releases, downloads the newest compatible upgrade to your user cache and verifies the size and SHA-256 digest from the release metadata. Choose **Restart now** or **Later**. After deferring, use Settings to apply it. Hosting must be stopped before restarting. The updater trusts this GitHub repository and its release metadata. Desktop packages do not have an independent publisher signature.

Windows requires an installed copy and may ask for administrator approval. Linux requires a writable AppImage location. macOS requires a writable folder containing Mineute.app. Older builds without the updater need a manual installation first.

## Measuring latency

H.264 uses length-delimited FLV tags inside both local FFmpeg pipes. The network still carries an independently decodable AVC sample and its configuration per frame. On Windows Mineute tries a D3D11 NV12 upload for AMD after direct scaling fails. Intel Quick Sync and VA-API use an asynchronous depth of one. NVIDIA uses zero encoder delay and no lookahead. With GPU encoding off, try **Low-latency CPU H.264** for libx264 with the ultrafast preset and zerolatency tune. These settings prioritize responsiveness and can reduce detail at a given bitrate.

To compare paths on Windows with AMF and FFmpeg 8.1, run `python scripts/measure.py 60 --bgra` or replace 60 with 120. The synthetic 720p benchmark reports median and 95th percentile frame submission to complete packet receipt, including pipes and color conversion. Omit `--bgra` for preconverted NV12. The benchmark does not capture your screen.

The 13–53 ms target is input-to-display time. The overlay measures network round trip, which excludes game rendering, capture, encoding, decoding and display refresh. To measure the full path, film a button and the receiving screen together at high speed, then count the frames from the press to the first visible response. Compare multiple runs including spikes, using the same game, hardware and resolution. For transport comparisons, toggle WebRTC in Settings before starting each session.

## Security limits

Treat every game and every client as trusted. Mineute checks the selected window before sending a limited set of keys, pointer events and window commands. Foreground keyboard input uses system-level events and can interact with local input or race a focus change. Disable it when other people are using the host. Sessions run with no remote shell or arbitrary executable selection. Windows uses a single-process Job Object with UI restrictions. Linux uses Bubblewrap with read-only host files, a private temporary directory and network namespace. **These are partial safeguards.** Windows games still run as your user. Linux games can read host files and access X11 and devices. Game consoles, file dialogs and game vulnerabilities could still enable code execution or leak data. Use a dedicated account or disposable machine with no sensitive data. This alpha has not undergone a security audit.

## Development and releases

Set `VERSION` for development builds. Tagged Actions builds embed the tag automatically. Install Go as specified in go.mod, Node 24, Wails 2.17.4 and the platform build dependencies. Use `wails dev` or `wails build`. Linux builds also require ALSA, X11, Xrandr, Xcursor, Xinerama, Xi, OpenGL and Xxf86vm development packages. For Linux add `-tags webkit2_41`. For the Windows installer install NSIS and use `wails build -nsis`.

Work on feature branches and open a pull request against main. GitHub Actions runs race-enabled Go tests and vet on three operating systems. Linux also tests the FFmpeg stream and input cleanup. Packages builds desktop artifacts, runs Swift and Java tests, builds the iOS Simulator app and checks both mobile packages. For Android, use JDK 17, Android SDK 35 and Gradle 8.11.1 with `gradle -p android :app:testDebugUnitTest :app:assembleRelease`.

Before tagging, update `VERSION`, desktop metadata, Android version name and code, and iOS project and archive versions together. After green checks and merge, push an annotated SemVer tag matching `VERSION` on the merged commit. Actions rebuilds all five targets and publishes the packages and two setup scripts, marking prerelease tags accordingly.

Only the tag signing job uses the `android-release` environment with `ANDROID_KEYSTORE_BASE64` and `ANDROID_STORE_PASSWORD`. Preserve the original PKCS12 key (alias `mineute`) for upgrades. The workflow verifies the APK signer certificate SHA-256 fingerprint `93:B5:2D:F2:05:47:B1:1F:28:A8:5A:FF:75:04:88:9E:D2:6C:8C:9E:97:D3:92:12:1C:4D:61:B5:62:0E:B6:7B` before publishing.
