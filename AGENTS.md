# Working on Mineute

Mineute lets people play a game running on their own PC from another device over a LAN or a password-protected HTTPS connection. A Windows or Linux host runs one selected game at a time. One player controls the game while others wait in order. The project prioritizes responsive play, privacy and simple setup on personal hardware.

Read [README.md](README.md) for current platform support, dependencies, setup and known limitations. Keep it updated when user-facing behavior changes.

## Where to work

- Start with `main.go` and `app.go` for Wails bindings, hosting and session state. The launcher lives in `frontend/src/App.tsx`. Use React, TypeScript and Fluent UI for the WinUI 3 look.
- Follow a frame through `game_*.go`, `encoder.go`, `stream.go` and `transport.go`. WebRTC carries optional unordered video. Keep session control, input releases and queue membership on the authenticated, reliable connection.
- Check both player paths when changing the protocol. Windows and Linux use the native Go player in `native*.go`. The browser and macOS webview use `frontend/src/Player.tsx` and its media and input helpers.
- For controls, inspect `input.go`, `pad*.go` and the platform game implementations. Keep platform-specific calls in the appropriate OS files and check the other builds.

## Safety and responsiveness

- Keep executable selection on the host. Validate remote input, restrict control to the active player and release held inputs on disconnect, focus loss or handoff. Test what happens when a queued player takes over.
- Preserve local subnet checks, Global TLS and password checks, IP blocking and host warnings. Keep secrets out of logs. Treat process restrictions as partial safeguards. Document any change to what a remote player can access.
- Aim for low, consistent input-to-display latency. Bound media queues, prioritize fresh frames and preserve CPU fallback when hardware encoding is unavailable. Verify audio stays usable under load.
- Report network round-trip time and end-to-end latency separately. For performance claims, compare the same game, devices, resolution and frame rate. Report spikes as well as typical results. Identify hardware or gameplay paths that remain untested.

## Development and review

1. Work on a feature branch, normally `f/<short-name>`. Preserve unrelated changes. Open a PR against `main`.
2. Use the Go version in `go.mod`, Node 24 and the matching Wails 2 CLI. Run `wails dev` from the repository root for interactive checks. For a frontend build, run `npm ci` then `npm run build` in `frontend/`. Format changed Go files with `gofmt`.
3. Add regression tests alongside the affected code. Run the unit test suite primarily through GitHub Actions. [Checks](.github/workflows/test.yml) runs Go race tests and vet on Windows, Linux and macOS. Linux uses Xvfb and FFmpeg. Use targeted local checks when needed to diagnose a failure.
4. Review [Packages](.github/workflows/release.yml) for the Windows NSIS installer, Linux AppImage and macOS app. Wait for green checks before merging. A PR alone does not require a version bump or release.
5. For a requested release, use an annotated SemVer tag on the merged commit. The tag workflow sets `VERSION`, rebuilds and publishes the downloads. Check the published assets and prerelease status.
