import { playback } from "./video";
import { gamePointer } from "./pointer";
import { useState, useRef, useEffect } from "react";
import { Button } from "@fluentui/react-components";
export const labels = ["↑", "←", "↓", "→", "A", "B", "X", "Y"];
export function ordinal(n: number) {
  return (
    n +
    (n % 100 >= 11 && n % 100 <= 13
      ? "th"
      : ["th", "st", "nd", "rd"][n % 10] || "th")
  );
}
export default function Player() {
  const remote = location.protocol === "https:";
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
  const [menu, setMenu] = useState(false);
  function send(event: object) {
    const c = ws.current;
    if (c?.readyState === 1) c.send(JSON.stringify(event));
  }
  const pointer = useRef(gamePointer(send)).current;
  const movie = useRef<HTMLVideoElement>(null);
  const view = useRef<HTMLCanvasElement>(null),
    ws = useRef<WebSocket | null>(null),
    bits = useRef(0);
  useEffect(() => () => ws.current?.close(), []);
  function join() {
    const c = new WebSocket(
      (remote ? "wss" : "ws") + "://" + location.host + "/play",
    );
    ws.current = c;
    c.binaryType = "arraybuffer";
    const ac = new AudioContext();
    ac.resume();
    let next = 0,
      count = 0,
      ping = 0,
      last = 0,
      keyboard = 0,
      controller = 0,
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
      if (
        window.MediaSource?.isTypeSupported('video/mp4; codecs="avc1.640028"')
      )
        c.send("gpu");
    };

    const timer = setInterval(() => {
      FPS(count);
      count = 0;
      if (c.readyState === 1) {
        ping = performance.now();
        c.send("256");
      }
    }, 1000);
    function updateMask() {
      const mask = keyboard | bits.current | controller;
      if (c.readyState === 1 && mask !== last) {
        last = mask;
        c.send(String(mask));
      }
    }
    function key(e: KeyboardEvent) {
      if (
        !mapping.length ||
        (e.type === "keydown" && (e.altKey || e.ctrlKey || e.metaKey))
      )
        return;
      const k = e.code
        .replace(/^Key|^Arrow|^Digit/, "")
        .replace(/^Enter$/, "Return")
        .replace(/^Backspace$/, "BackSpace");
      if (
        !mapping.includes(k) &&
        /^(?:[A-Z0-9]|Escape|Return|Tab|BackSpace|Space|Left|Right|Up|Down)$/.test(
          k,
        )
      ) {
        e.preventDefault();
        if (e.repeat) return;
        if (e.type === "keydown") pressed.add(k);
        else pressed.delete(k);
        send({ Key: k, Down: e.type === "keydown" });
      }
      mapping.forEach((name, i) => {
        if (k === name) {
          e.preventDefault();
          keyboard =
            e.type === "keydown" ? keyboard | (1 << i) : keyboard & ~(1 << i);
          updateMask();
        }
      });
    }
    function release() {
      pointer.release();
      pressed.forEach((k) => send({ Key: k, Down: false }));
      pressed.clear();
      if (c.readyState === 1) c.send("0");
      last = bits.current = controller = keyboard = 0;
    }
    window.addEventListener("keydown", key);
    window.addEventListener("keyup", key);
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
      if (pad && document.hasFocus()) {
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
        if (data.error) {
          error = data.error;
          return;
        }
        if (data.pong) {
          latency(Math.round(performance.now() - ping));
          return;
        }
        if (data.encoder) {
          setEncoder(
            data.encoder === "mjpeg"
              ? "CPU"
              : data.encoder.replace("h264_", "").toUpperCase(),
          );
          return;
        }
        setWindows(data.windows);
        setMouse(data.mouse);
        mapping = data.keys;
        setKeys(mapping);
        message(
          data.position
            ? "You are " + ordinal(data.position) + " in line. Please wait…"
            : "Waiting for the game window…",
        );
      } else if (new Uint8Array(e.data)[0] === 0) {
        const samples = new Int16Array(e.data.slice(1)),
          buf = ac.createBuffer(2, samples.length / 2, 48000);
        for (let j = 0; j < 2; j++) {
          const d = buf.getChannelData(j);
          for (let i = 0; i < d.length; i++) d[i] = samples[2 * i + j] / 32768;
        }
        const src = ac.createBufferSource();
        src.buffer = buf;
        src.connect(ac.destination);
        if (next > ac.currentTime + 0.08) return;
        next = Math.max(next, ac.currentTime);
        src.start(next);
        next += buf.duration;
      } else if (view.current && movie.current) {
        player ??= playback(c, view.current, movie.current, () => {
          message("");
          count++;
        });
        void player.accept(e.data);
      }
    };
    c.onclose = () => {
      clearInterval(timer);
      release();
      ac.close();
      player?.reset();
      window.removeEventListener("keydown", key);
      window.removeEventListener("keyup", key);
      window.removeEventListener("blur", release);
      setPlaying(false);
      message(error || "Disconnected");
    };
  }
  return (
    <div className="player">
      {!playing ? (
        <section>
          <h1>
            Connect to a <em>Mineute</em>
          </h1>
          {remote ? (
            <>
              <p>
                The host can see and log your IP address for monitoring. Only
                connect to a host you trust.
              </p>
              <input
                type="password"
                placeholder="Host password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </>
          ) : (
            <p>Play over your local network at {location.host}</p>
          )}
          <p>{msg}</p>
          <Button appearance="primary" onClick={join}>
            {remote ? "I trust this host · Connect" : "Connect"}
          </Button>
        </section>
      ) : (
        <>
          <canvas ref={view} {...(mouse ? pointer.events : {})} />
          <video
            muted
            playsInline
            hidden
            ref={movie}
            {...(mouse ? pointer.events : {})}
          />
          <strong>{msg}</strong>
          <small>
            {fps} FPS · {remote ? "" : location.host + " · "}
            {ms} ms · {encoder}
          </small>
          <div className="exit">
            {windows && !msg && (
              <>
                <Button onClick={() => setMenu(!menu)}>Window</Button>
                {menu && (
                  <div className="windowMenu">
                    {["Focus", "Minimize", "Maximize", "Restore"].map(
                      (action) => (
                        <Button
                          key={action}
                          onClick={() => {
                            send({ Window: action.toLowerCase() });
                            setMenu(false);
                          }}
                        >
                          {action}
                        </Button>
                      ),
                    )}
                  </div>
                )}
              </>
            )}
            <Button onClick={() => showTouch(!touch)}>Touch</Button>
            <Button
              onClick={() =>
                document.fullscreenElement
                  ? document.exitFullscreen()
                  : document.documentElement.requestFullscreen?.()
              }
            >
              Fullscreen
            </Button>
            <Button onClick={() => ws.current?.close()}>Leave</Button>
          </div>
          {!msg &&
            touch &&
            labels.map((l, i) => (
              <button
                key={i}
                className={"pad p" + i}
                style={{
                  [i < 4 ? "left" : "right"]:
                    [10, 2, 10, 18, 10, 2, 18, 10][i] + "vmin",
                  bottom: [18, 10, 2, 10, 2, 10, 10, 18][i] + "vmin",
                }}
                onPointerDown={(e) => {
                  e.currentTarget.setPointerCapture(e.pointerId);
                  bits.current |= 1 << i;
                }}
                onLostPointerCapture={() => (bits.current &= ~(1 << i))}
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
