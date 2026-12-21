import { answer, assembler } from "./udp";
import { soundQueue } from "./sound";
import { playback } from "./video";
import { gamePointer } from "./pointer";
import { useState, useRef, useEffect } from "react";
import {
  Button,
  FluentProvider,
  MessageBar,
  MessageBarBody,
  Toolbar,
  ToolbarButton,
  Tooltip,
  webDarkTheme,
} from "@fluentui/react-components";
import {
  Desktop20Regular,
  FullScreenMaximize20Regular,
  FullScreenMinimize20Regular,
  Globe20Regular,
  HandDraw20Regular,
  Maximize16Regular,
  SignOut20Regular,
  SquareMultiple16Regular,
  Subtract16Regular,
  Target16Regular,
  Timer16Regular,
  Warning16Regular,
  Window20Regular,
} from "@fluentui/react-icons";
import "./Player.css";
export const labels = ["↑", "←", "↓", "→", "A", "B", "X", "Y"];
const padNames = ["Up", "Left", "Down", "Right", "A", "B", "X", "Y"];
const windowActions = [
  ["Focus", Target16Regular],
  ["Minimize", Subtract16Regular],
  ["Maximize", Maximize16Regular],
  ["Restore", SquareMultiple16Regular],
] as const;
// Hide the stream overlay after this long without pointer activity.
const hudDelay = 3000;
export function ordinal(n: number) {
  return (
    n +
    (n % 100 >= 11 && n % 100 <= 13
      ? "th"
      : ["th", "st", "nd", "rd"][n % 10] || "th")
  );
}
export default function Player({
  origin = location.origin,
  back,
  native = false,
}: { native?: boolean; origin?: string; back?: () => void } = {}) {
  const host = new URL(origin).host;
  const remote = origin.startsWith("https:");
  const [focused, focus] = useState(true),
    [network, transport] = useState("TCP"),
    [capture, setCapture] = useState(""),
    [budget, setBudget] = useState(0),
    [connecting, dial] = useState(false);
  const [password, setPassword] = useState(""),
    [msg, message] = useState(""),
    [playing, setPlaying] = useState(false);
  const [fps, FPS] = useState(0),
    [ms, latency] = useState(0),
    [keys, setKeys] = useState<string[]>([]);
  const [touch, showTouch] = useState(navigator.maxTouchPoints > 0);
  const [encoder, setEncoder] = useState(""),
    [windows, setWindows] = useState(false),
    [mouse, setMouse] = useState(false);
  const [left, remaining] = useState(0);
  const [audioFailed, setAudioFailed] = useState(false);
  const [menu, setMenu] = useState(false);
  const [hud, showHud] = useState(true),
    [fullscreen, setFullscreen] = useState(!!document.fullscreenElement);
  const hudRef = useRef<HTMLDivElement>(null),
    menuRef = useRef<HTMLDivElement>(null),
    windowButton = useRef<HTMLButtonElement>(null);
  function send(event: object) {
    const c = ws.current;
    if (c?.readyState === 1) c.send(JSON.stringify(event));
  }
  const pointer = useRef(gamePointer(send)).current;

  const view = useRef<HTMLCanvasElement>(null),
    ws = useRef<WebSocket | null>(null),
    bits = useRef(0);
  useEffect(() => () => ws.current?.close(), []);
  async function join() {
    dial(true);
    if (native) {
      message(
        "Playing in Mineute · F11 fullscreen · Close the player to disconnect",
      );
      try {
        await (window as any).go.main.App.NativePlay(origin, password);
        message("Disconnected");
      } catch (e) {
        message(String(e));
      } finally {
        dial(false);
      }
      return;
    }
    let endpoint: string;
    try {
      endpoint = back
        ? await (window as any).go.main.App.DesktopSocket(origin)
        : (remote ? "wss" : "ws") + "://" + host + "/play";
    } catch (err) {
      message(String(err));
      dial(false);
      return;
    }
    dial(false);
    const c = new WebSocket(endpoint);
    focus(true);
    transport("TCP");
    setCapture("");
    setBudget(0);
    let peer: RTCPeerConnection | undefined;
    function accept(bytes: ArrayBuffer, reliable: boolean) {
      if (!view.current) return;
      player ??= playback(c, view.current, () => {
        message("");
        count++;
      });
      player.accept(bytes, reliable);
    }
    let udpSince = 0,
      minOffset = Infinity;
    const chunk = assembler((frame) => {
      udpSince = performance.now();
      accept(frame, false);
    });

    ws.current = c;
    c.binaryType = "arraybuffer";
    const ac = new AudioContext();
    ac.resume();
    let deadline = 0;
    remaining(0);
    setAudioFailed(false);
    const audio = soundQueue(ac);
    let delay = 100,
      count = 0,
      ping = 0,
      last = 0,
      keyboard = 0,
      controller = 0,
      passthrough = false,
      lastPad = "",
      mapping: string[] = [],
      error = "";
    setPlaying(true);
    message("Connecting…");
    setEncoder("");
    setMenu(false);
    setWindows(false);
    setMouse(false);
    let player: ReturnType<typeof playback> | undefined;
    const pressed = new Set<string>();
    c.onopen = () => {
      c.send(password);
      if (typeof VideoDecoder !== "undefined") c.send("gpu");
      if (back || typeof RTCPeerConnection !== "undefined") c.send("rtc");
    };

    const timer = setInterval(() => {
      if (c.readyState === 1) c.send("report:" + count);
      if (deadline)
        remaining(
          Math.max(0, Math.ceil((deadline - performance.now()) / 1000)),
        );
      FPS(count);
      count = 0;
      if (c.readyState === 1) {
        ping = performance.now();
        c.send("256");
      }
    }, 1000);
    function updateMask() {
      const mask = keyboard | (passthrough ? 0 : bits.current) | controller;
      if (c.readyState === 1 && mask !== last) {
        last = mask;
        c.send(String(mask));
      }
    }
    function inControls(target: EventTarget | null) {
      return target instanceof Node && hudRef.current?.contains(target);
    }
    function releaseKeyboard() {
      pressed.forEach((k) => send({ Key: k, Down: false }));
      pressed.clear();
      keyboard = 0;
    }
    function focusControls(e: FocusEvent) {
      if (!inControls(e.target)) return;
      releaseKeyboard();
      updateMask();
    }
    function key(e: KeyboardEvent) {
      // Capture runs before the toolbar or menu can consume navigation keys.
      const local = inControls(e.target);
      if (e.code === "F6" && !e.altKey && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        if (e.type !== "keydown" || e.repeat) return;
        if (local) {
          setMenu(false);
          view.current?.focus();
        } else {
          showHud(true);
          hudRef.current?.querySelector("button")?.focus();
        }
        return;
      }
      if (local) return;
      if (
        !mapping.length ||
        (e.type === "keydown" && (e.altKey || e.ctrlKey || e.metaKey))
      )
        return;
      const k = e.code
        .replace(/^Key|^Arrow|^Digit/, "")
        .replace(/^Shift(Left|Right)$/, "Shift")
        .replace(/^Enter$/, "Return")
        .replace(/^Backspace$/, "BackSpace");
      if (
        !mapping.includes(k) &&
        /^(?:[A-Z0-9]|Shift|Escape|Return|Tab|BackSpace|Space|Left|Right|Up|Down)$/.test(
          k,
        )
      ) {
        e.preventDefault();
        if (e.repeat) return;
        if (e.type === "keydown") pressed.add(k);
        else if (!pressed.delete(k)) return;
        send({ Key: k, Down: e.type === "keydown" });
      }
      mapping.forEach((name, i) => {
        if (k === name) {
          e.preventDefault();
          if (e.repeat) return;
          keyboard =
            e.type === "keydown" ? keyboard | (1 << i) : keyboard & ~(1 << i);
          updateMask();
        }
      });
    }
    function release() {
      pointer.release();
      releaseKeyboard();
      if (c.readyState === 1) c.send("0");
      if (passthrough) {
        send({ Pad: { Buttons: 0, Axes: [0, 0, 0, 0], Triggers: [0, 0] } });
        lastPad = "";
      }
      last = bits.current = controller = keyboard = 0;
    }
    window.addEventListener("keydown", key, true);
    window.addEventListener("keyup", key, true);
    window.addEventListener("focusin", focusControls, true);
    window.addEventListener("blur", release);
    function poll() {
      if (c.readyState >= 2) return;
      let mask = 0;
      let pad: Gamepad | null | undefined;
      try {
        pad = navigator.getGamepads?.()?.find((p) => p?.connected);
      } catch {
        // Browsers can deny gamepad access on HTTP. Keep touch and keyboard usable.
      }
      if (passthrough) {
        if (!document.hasFocus()) pad = null;
        let Buttons = 0;
        for (let i = 0; i < 16; i++)
          if (pad?.buttons[i]?.pressed) Buttons |= 1 << i;
        [12, 14, 13, 15, 0, 1, 2, 3].forEach((b, i) => {
          if (bits.current & (1 << i)) Buttons |= 1 << b;
        });
        const Pad = {
          Buttons,
          Axes: [0, 1, 2, 3].map((i) =>
            Math.round((pad?.axes[i] ?? 0) * 32767),
          ),
          Triggers: [6, 7].map((i) =>
            Math.round((pad?.buttons[i]?.value ?? 0) * 255),
          ),
        };
        const value = JSON.stringify(Pad);
        if (value !== lastPad) {
          send({ Pad });
          lastPad = value;
        }
      } else if (pad && document.hasFocus()) {
        const buttons = pad.buttons;
        [12, 14, 13, 15, 0, 1, 2, 3].forEach((b, i) => {
          if (buttons[b]?.pressed) mask |= 1 << i;
        });
        const [x, y] = pad.axes;
        mask |=
          (x < -0.45 ? 2 : x > 0.45 ? 8 : 0) |
          (y < -0.45 ? 1 : y > 0.45 ? 4 : 0);
      }
      controller = mask;
      updateMask();
      requestAnimationFrame(poll);
    }
    poll();
    c.onmessage = (e) => {
      if (typeof e.data === "string") {
        const data = JSON.parse(e.data);
        if (data.playSeconds !== undefined) {
          deadline = performance.now() + data.playSeconds * 1000;
          remaining(data.playSeconds);
          return;
        }
        if (data.error) {
          error = data.error;
          return;
        }
        if (data.offer) {
          if (!back && !peer)
            void answer(c, data.offer, chunk, (p) => (peer = p));
          return;
        }
        if (typeof data.focused === "boolean") {
          focus(data.focused);
          return;
        }
        if (data.pong) {
          transport(data.udp ? "WebRTC UDP" : "TCP");
          setBudget(data.mbps || 0);
          latency(Math.round(performance.now() - ping));
          return;
        }
        if (data.audioFailed) {
          setAudioFailed(true);
          return;
        }
        if (data.encoder) {
          setCapture(data.capture || "");
          setEncoder(
            data.encoder === "mjpeg"
              ? "CPU"
              : data.encoder.replace("h264_", "").toUpperCase(),
          );
          return;
        }
        delay = data.audioBuffer || 100;
        setWindows(data.windows);
        setMouse(data.mouse);
        passthrough = !!data.gamepad;
        mapping = data.keys;
        setKeys(passthrough ? [] : mapping);
        message(
          data.position
            ? "You are " + ordinal(data.position) + " in line. Please wait…"
            : "Waiting for the game window…",
        );
      } else if (new Uint8Array(e.data)[0] === 0) {
        audio(e.data, delay);
      } else if (new Uint8Array(e.data)[0] === 3) {
        const now = performance.now(),
          offset = now - Number(new DataView(e.data).getBigUint64(1));
        minOffset = Math.min(offset, minOffset + 0.05);
        if ((udpSince && now - udpSince < 100) || offset - minOffset > 55)
          c.send("ack");
        else accept(e.data.slice(9), true);
      } else if (new Uint8Array(e.data)[0] === 4) {
        chunk(e.data.slice(1));
      } else {
        accept(e.data, true);
      }
    };
    c.onclose = () => {
      clearInterval(timer);
      release();
      ac.close();
      peer?.close();
      player?.reset();
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("keyup", key, true);
      window.removeEventListener("focusin", focusControls, true);
      window.removeEventListener("blur", release);
      setPlaying(false);
      message(error || "Disconnected");
    };
  }
  const streaming = playing && !msg;
  useEffect(() => {
    const sync = () => setFullscreen(!!document.fullscreenElement);
    document.addEventListener("fullscreenchange", sync);
    return () => document.removeEventListener("fullscreenchange", sync);
  }, []);
  // Fade the overlay out while the stream plays and nobody is pointing at it.
  // Listeners are passive and only touch React state when visibility changes.
  useEffect(() => {
    showHud(true);
    if (!streaming || menu) return;
    let last = performance.now(),
      timer = 0;
    function check() {
      const bar = hudRef.current;
      if (bar?.matches(":hover, :focus-within"))
        last = performance.now();
      const idle = performance.now() - last;
      if (idle < hudDelay) {
        timer = window.setTimeout(check, hudDelay - idle);
        return;
      }
      timer = 0;
      showHud(false);
    }
    function wake(e: Event) {
      if (e.target instanceof Element && e.target.closest(".touchPad")) return;
      last = performance.now();
      showHud(true);
      if (!timer) timer = window.setTimeout(check, hudDelay);
    }
    timer = window.setTimeout(check, hudDelay);
    const options = { capture: true, passive: true };
    window.addEventListener("pointermove", wake, options);
    window.addEventListener("pointerdown", wake, options);
    window.addEventListener("focusin", wake, options);
    return () => {
      clearTimeout(timer);
      window.removeEventListener("pointermove", wake, options);
      window.removeEventListener("pointerdown", wake, options);
      window.removeEventListener("focusin", wake, options);
    };
  }, [streaming, menu]);
  useEffect(() => {
    if (!menu) return;
    menuRef.current?.querySelector("button")?.focus();
    function outside(e: Event) {
      const target = e.target as Node;
      if (
        !menuRef.current?.contains(target) &&
        !windowButton.current?.contains(target)
      )
        setMenu(false);
    }
    document.addEventListener("pointerdown", outside, true);
    return () => document.removeEventListener("pointerdown", outside, true);
  }, [menu]);
  function closeMenu() {
    setMenu(false);
    windowButton.current?.focus();
  }
  function menuKey(e: React.KeyboardEvent<HTMLDivElement>) {
    const items = Array.from(
      e.currentTarget.querySelectorAll<HTMLButtonElement>("[role=menuitem]"),
    );
    const at = items.indexOf(document.activeElement as HTMLButtonElement);
    const move = {
      ArrowDown: at + 1,
      ArrowUp: at - 1,
      Home: 0,
      End: items.length - 1,
    }[e.key];
    if (e.key === "Escape" || e.key === "Tab") closeMenu();
    else if (move !== undefined) {
      e.preventDefault();
      items[(move + items.length) % items.length]?.focus();
    }
  }
  const quality = ms < 30 ? "good" : ms < 80 ? "fair" : "poor";
  const intent =
    connecting || msg === "Disconnected" ? "info" : ("error" as const);
  // Stats are joined with plain spaces inside one <small> so its text reads as
  // a single line ("30 FPS 4 ms ... WebRTC UDP") for screen readers and tests.
  const stats = [
    left > 0 && (
      <span key="left">
        <Timer16Regular aria-hidden />
        <b>
          {Math.floor(left / 60)}:{String(left % 60).padStart(2, "0")}
        </b>{" "}
        left
      </span>
    ),
    <span key="fps">
      <b>{fps}</b> FPS
    </span>,
    <span key="ms" title="Network round trip">
      <i className={"hudDot " + quality} aria-hidden />
      <b>{ms}</b> ms
    </span>,
    !remote && <span key="host">{host}</span>,
    encoder && <span key="encoder">{encoder}</span>,
    capture && <span key="capture">{capture}</span>,
    <span key="network">{network}</span>,
    budget > 0 && <span key="budget">{budget} Mbps cap</span>,
  ].filter(Boolean);
  return (
    <div className={"player " + (playing ? "streaming" : "idle")}>
      {!playing ? (
        <section className="connectCard" aria-labelledby="connect-title">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (!connecting) join();
            }}
          >
            <div className="connectBrand">
              <img src="/mineute.svg" alt="" width={20} height={20} />
              Mineute
            </div>
            <h1 id="connect-title">
              Connect to a <em>Mineute</em>
            </h1>
            <div className="connectHost">
              <span className="connectHostIcon" aria-hidden>
                {remote ? <Globe20Regular /> : <Desktop20Regular />}
              </span>
              <span>
                <b>{host}</b>
                <span className="connectMeta">
                  {remote
                    ? "Over the internet · Encrypted with HTTPS"
                    : "Local network"}
                </span>
              </span>
            </div>
            {remote ? (
              <>
                <p>
                  The host can see and log your IP address for monitoring. Only
                  connect to a host you trust.
                </p>
                <label className="connectField">
                  Host password
                  <input
                    type="password"
                    autoComplete="current-password"
                    autoFocus
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                  />
                </label>
              </>
            ) : (
              <p>Play a game running on that PC from this device.</p>
            )}
            {msg && (
              <MessageBar intent={intent} layout="multiline">
                <MessageBarBody>{msg}</MessageBarBody>
              </MessageBar>
            )}
            <div className="connectActions">
              {back && (
                <Button type="button" disabled={connecting} onClick={back}>
                  Back
                </Button>
              )}
              <Button type="submit" disabled={connecting} appearance="primary">
                {remote ? "I trust this host · Connect" : "Connect"}
              </Button>
            </div>
          </form>
        </section>
      ) : (
        <>
          <canvas ref={view} tabIndex={-1} {...(mouse ? pointer.events : {})} />
          {msg && (
            <strong className="hudMessage" role="status">
              {msg}
            </strong>
          )}
          <FluentProvider
            theme={webDarkTheme}
            className={"hudTop" + (hud ? "" : " hudHidden")}
          >
            <div className="hudInfo">
              <small className="hudChip hudStats hudFade">
                {stats.flatMap((item, i) => (i ? [" ", item] : [item]))}
              </small>
              {(!focused || audioFailed) && (
                <div className="hudChip hudWarn" role="status">
                  <Warning16Regular aria-hidden />
                  <span>
                    {!focused &&
                      "Focus the game on your host for keyboard input"}
                    {!focused && audioFailed && ". "}
                    {audioFailed && "Audio capture failed"}
                  </span>
                </div>
              )}
            </div>
            <div
              className="hudControls hudFade"
              ref={hudRef}
              onClick={(e) => {
                // A pointer action should return the keyboard to the game.
                if (
                  e.detail &&
                  (menu || !windowButton.current?.contains(e.target as Node))
                )
                  view.current?.focus();
              }}
            >
              <Toolbar className="hudChip hudBar" aria-label="Stream controls">
                {windows && !msg && (
                  <Tooltip content="Window" relationship="label">
                    <ToolbarButton
                      ref={windowButton}
                      appearance="subtle"
                      icon={<Window20Regular />}
                      aria-haspopup="menu"
                      aria-expanded={menu}
                      onClick={() => setMenu(!menu)}
                    />
                  </Tooltip>
                )}
                <Tooltip
                  content={
                    touch ? "Hide touch controls" : "Show touch controls"
                  }
                  relationship="label"
                >
                  <ToolbarButton
                    appearance="subtle"
                    icon={<HandDraw20Regular />}
                    aria-pressed={touch}
                    className={touch ? "hudOn" : undefined}
                    onClick={() => showTouch(!touch)}
                  />
                </Tooltip>
                <Tooltip
                  content={fullscreen ? "Exit full screen" : "Full screen"}
                  relationship="label"
                >
                  <ToolbarButton
                    appearance="subtle"
                    icon={
                      fullscreen ? (
                        <FullScreenMinimize20Regular />
                      ) : (
                        <FullScreenMaximize20Regular />
                      )
                    }
                    onClick={() =>
                      document.fullscreenElement
                        ? document.exitFullscreen()
                        : document.documentElement.requestFullscreen?.()
                    }
                  />
                </Tooltip>
                <ToolbarButton
                  appearance="subtle"
                  icon={<SignOut20Regular />}
                  className="hudLeave"
                  onClick={() => ws.current?.close()}
                >
                  Leave
                </ToolbarButton>
              </Toolbar>
              {menu && windows && !msg && (
                <div
                  className="hudChip hudMenu"
                  role="menu"
                  aria-label="Window"
                  ref={menuRef}
                  onKeyDown={menuKey}
                >
                  {windowActions.map(([action, Icon]) => (
                    <Button
                      key={action}
                      role="menuitem"
                      appearance="subtle"
                      icon={<Icon />}
                      onClick={() => {
                        send({ Window: action.toLowerCase() });
                        closeMenu();
                      }}
                    >
                      {action}
                    </Button>
                  ))}
                </div>
              )}
            </div>
          </FluentProvider>
          {!msg &&
            touch &&
            labels.map((l, i) => (
              <button
                key={i}
                className={"touchPad p" + i}
                aria-label={padNames[i] + (keys[i] ? " (" + keys[i] + ")" : "")}
                style={{
                  [i < 4 ? "left" : "right"]:
                    "calc(var(--pad) * " +
                    [12, 2, 12, 22, 12, 2, 22, 12][i] +
                    " + var(--pad-x))",
                  bottom:
                    "calc(var(--pad) * " +
                    [22, 12, 2, 12, 2, 12, 12, 22][i] +
                    " + var(--pad-y))",
                }}
                onPointerDown={(e) => {
                  e.currentTarget.setPointerCapture(e.pointerId);
                  e.currentTarget.dataset.down = "";
                  bits.current |= 1 << i;
                }}
                onLostPointerCapture={(e) => {
                  delete e.currentTarget.dataset.down;
                  bits.current &= ~(1 << i);
                }}
              >
                {l}
                <sub>{keys[i]}</sub>
              </button>
            ))}
        </>
      )}
    </div>
  );
}
