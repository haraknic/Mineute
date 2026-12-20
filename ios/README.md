# Mineute for iPhone and iPad

This connect-only SwiftUI app runs the selected host's built-in player in WKWebView. It supports iOS and iPadOS 16 or newer. Use a Windows or Linux PC to host a game.

## Device package

`Mineute-unsigned.ipa` contains the arm64 iPhone and iPad build for v0.6.0-alpha.1 (build 60001). **The IPA requires signing before installation.** Supply your own Apple signing identity and a provisioning profile for your app identifier and device using your signing workflow. You can also build from source and let Xcode [manage development signing](https://developer.apple.com/documentation/xcode/distributing-apps-to-your-development-devices). Keep certificates and profiles private. The Simulator ZIP runs only in Xcode Simulator.

To reproduce the unsigned package on a Mac with Xcode 16 and XcodeGen, run these commands from the repository root.

```sh
(cd ios && xcodegen generate)
bash ios/package-device.sh
```

The script compiles for the device SDK without signing and verifies the extracted archive before writing `packages/Mineute-unsigned.ipa`. It checks the Payload layout, architecture, iOS platform, version, privacy manifest and absence of an embedded provisioning profile. These checks do not exercise gameplay on a physical device.

## Build and run

1. On a Mac, install Xcode 16 or newer and its iOS Simulator runtime. Install XcodeGen with `brew install xcodegen`.
2. From this folder, run `xcodegen generate`, then open `Mineute.xcodeproj`. Regenerate after changing `project.yml` or adding files.
3. Choose the Mineute scheme and an iPhone or iPad Simulator. Press Run. For a physical device, choose your own development team and a unique bundle identifier under Signing & Capabilities, then select the device. Keep signing credentials out of the repository.
4. The [iOS simulator workflow](../.github/workflows/ios.yml) runs the Swift address and navigation tests, generates the project with XcodeGen 2.49.1 and builds the Simulator app. Its ZIP is for Simulator only. Unzip it and run `xcrun simctl install booted Mineute.app` followed by `xcrun simctl launch booted com.haraknic.mineute.ios` with a matching simulator booted. Device builds require separate signing.

## Play

1. Start a game using **Start a Mineute** on your PC. For local play, connect to the same trusted network. Enter the host address including its port, such as `192.168.1.20:9019`. Allow Local Network access when iOS asks. Use Settings to restore access if denied.
2. Optionally add a name and tap **Save preset**. Tap a saved host to reuse it, or swipe left to delete it. Select **Update preset** with a new name to rename it. A blank name preserves its label. The app stores names and addresses in local preferences. Never put a password in a preset name.
3. Tap **Connect to a Mineute** and confirm the displayed address. Local HTTP is unencrypted and limited to private IPv4 addresses. For Global, use the full HTTPS address with its port and a certificate trusted by iOS. The host can record your IP even before you join. Only connect to your own trusted devices.
4. In the player, enter the Global password if required and tap **Connect**. Rotate to landscape for more room. Tap **Touch** to show or hide the D-pad and action buttons. The host controls mapping, video, audio, queue and playtime. WebKit capabilities determine codec and controller support.
5. Tap **Leave** to disconnect inside the player or **Close** to return to your hosts. Moving the app to the background closes the player to avoid holding a queue slot.

The app verifies the address before loading any page and rejects credentials in URLs, paths, redirects, popups and frame navigations. WebKit validates HTTPS certificates and uses an ephemeral site data store. The host supplies the page and can run web scripts inside it. Navigation checks cannot make an untrusted host safe.

## Device checks

Try LAN permission denied and granted, invalid TLS, two simultaneous touch buttons, rotation, closing a queued player and backgrounding an active stream. Check on real devices before distribution. A Simulator build alone cannot verify network permissions, physical controller behavior or gameplay latency.
