import { useEffect, useRef, useState } from "react";
import {
  Button,
  FluentProvider,
  Switch,
  Tab,
  TabList,
} from "@fluentui/react-components";
import {
  Games24Regular,
  Home24Regular,
  ChartMultiple24Regular,
  Settings24Regular,
  Add24Regular,
  PlugConnected24Regular,
  Dismiss24Regular,
  Shield24Regular,
  Play24Filled,
  Globe20Regular,
} from "@fluentui/react-icons";
import Player, { labels } from "./Player";
import { darkTheme, lightTheme } from "./theme";
import "./App.css";

type Status = {
  Version: string;
  Platform: string;
  Address: string;
  Error: string;
  Blocked: Record<string, boolean>;
  Recent: string[] | null;
  Uses: Record<string, number>;
  Seconds: Record<string, number>;
};
const api = (window as any).go?.main.App;
function saved<T>(key: string, initial: T): [T, (value: T) => void] {
  const [v, set] = useState<T>(
    () => JSON.parse(localStorage.getItem(key) ?? "null") ?? initial,
  );
  return [
    v,
    (value) => {
      localStorage.setItem(key, JSON.stringify(value));
      set(value);
    },
  ];
}
const pages = ["Home", "My games", "Statistics", "Settings"];
const icons = [
  <Home24Regular />,
  <Games24Regular />,
  <ChartMultiple24Regular />,
  <Settings24Regular />,
];
const name = (p: string) =>
  p
    .split(/[\\/]/)
    .pop()!
    .replace(/\.exe$/i, "");
// Stable cover colours per game, so a tile keeps its look when the library reorders.
const cover = (p: string) => {
  let h = 0;
  for (const c of p) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  const a = 200 + (h % 70),
    b = (a + 40 + ((h >> 8) % 60)) % 360;
  return `linear-gradient(140deg, hsl(${a} 62% 18%), hsl(${b} 45% 42%) 60%, hsl(${(b + 30) % 360} 70% 66%))`;
};
const hours = (sec: number) => {
  const m = Math.round(sec / 60);
  return m < 60 ? m + " min" : Math.floor(m / 60) + " h " + (m % 60) + " min";
};
function Stats({ s }: { s: Status }) {
  const days = Array.from({ length: 7 }, (_, i) => {
    let d = new Date();
    d.setDate(d.getDate() - 6 + i);
    return d.toLocaleDateString("sv-SE");
  });
  const sum = (o: Record<string, number>) =>
    Object.values(o).reduce((a, b) => a + b, 0);
  const ips = [...new Set([...(s.Recent || []), ...Object.keys(s.Blocked)])];
  return (
    <>
      <div className="charts">
        {[s.Uses, s.Seconds].map((series, i) => (
          <section key={i}>
            <b>{i ? "Time played" : "Sessions"}</b>
            <strong>{i ? hours(sum(series)) : sum(series)}</strong>
            <div className="bars">
              {days.map((d) => (
                <div
                  key={d}
                  title={
                    d +
                    " · " +
                    (i ? hours(series[d] || 0) : (series[d] || 0) + " sessions")
                  }
                >
                  <i
                    style={{
                      height:
                        2 +
                        (95 * (series[d] || 0)) /
                          Math.max(1, ...days.map((x) => series[x] || 0)),
                    }}
                  />
                  {new Date(d + "T12:00").toLocaleDateString(undefined, {
                    weekday: "short",
                  })}
                </div>
              ))}
            </div>
          </section>
        ))}
      </div>
      <h2>Recent players</h2>
      {!s.Recent?.length && (
        <p>Addresses appear here after the first stream.</p>
      )}
      {ips.length > 0 && (
        <section className="list">
          {ips.map((ip) => (
            <div className="row" key={ip}>
              <span>
                <Globe20Regular />
                {ip}
                {s.Blocked[ip] && <span className="tag">Blocked</span>}
              </span>
              <Button
                appearance="subtle"
                onClick={() => api.Block(ip, !s.Blocked[ip])}
              >
                {s.Blocked[ip] ? "Unblock" : "Block"}
              </Button>
            </div>
          ))}
        </section>
      )}
    </>
  );
}
export default function App() {
  const [light, setLight] = saved("light", false);
  return (
    <FluentProvider
      theme={light ? lightTheme : darkTheme}
      className={light ? "light" : "dark"}
    >
      {api ? <Launcher light={light} setLight={setLight} /> : <Player />}
    </FluentProvider>
  );
}
function Launcher({
  light,
  setLight,
}: {
  light: boolean;
  setLight: (x: boolean) => void;
}) {
  const [page, go] = useState(0),
    [modal, open] = useState(""),
    [tab, change] = useState(0),
    [global, remote] = useState(false),
    [error, fail] = useState("");
  const [s, status] = useState<Status>({
    Version: "",
    Platform: "",
    Address: "",
    Error: "",
    Recent: null,
    Blocked: {},
    Uses: {},
    Seconds: {},
  });
  const [games, library] = saved<string[]>("library", []),
    [path, choose] = useState(games[0] || "");
  const [presets, savePresets] = saved<{ name: string; origin: string }[]>(
    "connectionPresets",
    [],
  );
  const [presetName, setPresetName] = useState<string>();
  const connectTrigger = useRef<HTMLElement>(null);
  const addressField = useRef<HTMLInputElement>(null);
  const connecting = modal === "Connect to a Mineute" || modal === "Trust host";
  useEffect(() => {
    if (!connecting && connectTrigger.current) {
      connectTrigger.current.focus();
      connectTrigger.current = null;
    }
  }, [connecting]);
  const [playing, play] = useState(""),
    [gamepad, setGamepad] = saved("gamepad", false),
    [external, setExternal] = saved("external", false);
  const [udp, setUDP] = saved("udp", true),
    [adaptive, setAdaptive] = saved("adaptive", true),
    [nativeKeys, setNativeKeys] = saved("nativeKeys", true),
    [wgc, setWGC] = saved("wgc", true);
  const [playtime, setPlaytime] = useState(0);
  const [port, setPort] = saved("port", 9019),
    [gpu, setGPU] = saved("gpu", false),
    [softwareAVC, setSoftwareAVC] = saved("softwareAVC", false),
    [width, setWidth] = saved("width", 1280),
    [quality, setQuality] = saved("quality", 6),
    [bitrate, setBitrate] = saved("bitrate", 12),
    [mouse, setMouse] = saved("mouse", true),
    [manage, setManage] = saved("manage", true),
    [fps, setFPS] = saved("fps", 30),
    [audioBuffer, setAudioBuffer] = saved("audioBuffer", 100),
    [syncCursor, setSyncCursor] = saved("syncCursor", false),
    [audio, setAudio] = saved("audio", "");
  const [keys, map] = saved("keys", [
    "W",
    "A",
    "S",
    "D",
    "Space",
    "E",
    "Q",
    "R",
  ]);
  const [pw, password] = useState(""),
    [domain, host] = saved("host", ""),
    [address, connect] = useState("");
  const supported = ["windows", "linux"].includes(s.Platform);
  const target = endpoint(address);
  const savedHost = (url?: URL) => presets.find((p) => p.origin === url?.origin);
  const selectedHost = savedHost(target);
  const [channel, setChannel] = saved("channel", "");
  const stream =
    channel ||
    (s.Version.includes("-alpha")
      ? "alpha"
      : s.Version.includes("-")
        ? "beta"
        : "stable");
  const [check, recheck] = useState(0),
    [checking, busy] = useState(false),
    [ready, stage] = useState(""),
    [updateNote, note] = useState(""),
    [ask, prompt] = useState(false),
    [installing, apply] = useState(false);
  useEffect(() => {
    if (!s.Version) return;
    if (!channel) setChannel(stream);
    let stopped = false;
    busy(true);
    stage("");
    prompt(false);
    note("Checking GitHub and downloading any newer release…");
    const timer = setTimeout(
      () =>
        api
          .CheckUpdates(stream)
          .then((tag: string) => {
            if (stopped) return;
            stage(tag);
            prompt(!!tag);
            note(
              tag
                ? "Downloaded and verified " + tag
                : "Up to date on this stream.",
            );
          })
          .catch((e: unknown) => {
            if (!stopped) note("Update check failed. " + String(e));
          })
          .finally(() => {
            if (!stopped) busy(false);
          }),
      100,
    );
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [s.Version, stream, check]);
  async function install() {
    apply(true);
    try {
      await api.ApplyUpdate(ready);
    } catch (e) {
      apply(false);
      prompt(false);
      note(String(e));
      go(3);
    }
  }
  const refresh = () => api.Status().then(status);
  useEffect(() => {
    refresh();
    let t = setInterval(refresh, 2000);
    return () => clearInterval(t);
  }, []);
  function dialog(m: string) {
    fail("");
    change(0);
    password("");
    remote(false);
    open(m);
  }
  async function add() {
    try {
      let p = await api.Pick();
      if (p) {
        library([...new Set([p, ...games])]);
        choose(p);
      }
    } catch (e) {
      fail(String(e));
    }
  }
  async function start() {
    try {
      await api.Start({
        Path: path,
        Domain: global ? domain.trim().toLowerCase() : "",
        Password: global ? pw : "",
        Port: port,
        FPS: fps,
        Playtime: playtime,
        DisableRTC: !udp,
        DisableAdaptive: !adaptive,
        Gamepad: gamepad,
        MessageKeys: !nativeKeys,
        LegacyCapture: !wgc,
        GPU: gpu,
        SoftwareAVC: !gpu && softwareAVC,
        Width: width,
        Quality: quality,
        Bitrate: bitrate,
        DisableMouse: !mouse,
        DisableWindow: !manage,
        Keys: keys,
        Audio: audio.trim(),
        AudioBuffer: audioBuffer,
        SyncCursor: mouse && syncCursor,
      });
      dialog("");
      refresh();
    } catch (e) {
      fail(String(e));
    }
  }
  function endpoint(input: string) {
    if (!input.trim()) return;
    let u: URL;
    try {
      u = new URL(input.includes("://") ? input : "http://" + input);
    } catch {
      return;
    }
    if (
      !["http:", "https:"].includes(u.protocol) ||
      !u.port ||
      u.username ||
      u.password ||
      u.pathname !== "/" ||
      u.search ||
      u.hash
    )
      return;
    if (
      u.protocol === "http:" &&
      !/^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)\d+(\.\d+)*$/.test(
        u.hostname,
      )
    )
      return;
    return u;
  }
  function savePreset() {
    if (!target)
      return fail(
        "Enter a private IPv4 address and port or an HTTPS host and port.",
      );
    try {
      const { origin } = target;
      const name =
        presetName?.trim() ||
        selectedHost?.name ||
        origin.replace(/^http:\/\//, "");
      savePresets([
        { origin, name },
        ...presets.filter((p) => p.origin !== origin),
      ]);
      setPresetName(undefined);
      connect(origin);
      fail("");
    } catch {
      fail("Could not save this preset on this device.");
    }
  }
  function join() {
    if (!target)
      return fail(
        "Enter a private IPv4 address and port or an HTTPS host and port.",
      );
    try {
      if (target.protocol === "https:" && modal !== "Trust host") {
        connect(target.origin);
        open("Trust host");
        return;
      }
      if (!supported && external)
        (window as any).runtime.BrowserOpenURL(target.href);
      else play(target.origin);
      dialog("");
    } catch {
      fail("Enter a private IPv4 address and port or an HTTPS URL.");
    }
  }
  if (playing)
    return <Player native={supported} origin={playing} back={() => play("")} />;
  const disabled = !supported || !!s.Address;
  const tip = !supported
    ? "Hosting is available on Windows and Linux only."
    : s.Address
      ? "Stop the current Mineute first."
      : "";
  const controls = (
    <div className="actions">
      <span title={tip}>
        <Button
          appearance="primary"
          disabled={disabled}
          icon={<Add24Regular />}
          onClick={() => dialog("Start a Mineute")}
        >
          Start a <em>Mineute</em>
        </Button>
      </span>
      <Button
        icon={<PlugConnected24Regular />}
        onClick={(e) => {
          connectTrigger.current = e.currentTarget;
          dialog("Connect to a Mineute");
        }}
      >
        Connect to a <em>Mineute</em>
      </Button>
    </div>
  );
  return (
    <div className="layout">
      <aside inert={connecting}>
        <header>
          <img src="/mineute.svg" width={36} height={36} alt="" />
          <span>
            Mineute<small className="version">{s.Version}</small>
          </span>
        </header>
        <nav aria-label="Main">
          {pages.map((p, i) => (
            <button
              className={page === i ? "selected" : ""}
              aria-current={page === i ? "page" : undefined}
              title={p}
              onClick={() => go(i)}
              key={p}
            >
              {icons[i]}
              <span>{p}</span>
            </button>
          ))}
        </nav>
        <footer
          title={
            s.Address ? "Hosting" : supported ? "Host ready" : "Client mode"
          }
        >
          <i className={s.Address ? "on" : ""} />
          <span>
            {s.Address ? "Hosting" : supported ? "Host ready" : "Client mode"}
          </span>
        </footer>
      </aside>
      <main inert={connecting}>
        <div className="row">
          <h1>{pages[page]}</h1>
          {page !== 0 && controls}
        </div>
        {s.Address && (
          <section className="row live">
            <div>
              <i />
              <div>
                <b>Hosting now</b>
                <code>{s.Address}</code>
              </div>
            </div>
            <Button onClick={() => api.Stop().then(refresh)}>
              Stop Mineute
            </Button>
          </section>
        )}
        {(s.Error || (!modal && error)) && (
          <p role="alert">{error || s.Error}</p>
        )}
        {page === 0 && (
          <article>
            <div className="sky">
              <div className="sun" />
              <div className="ridge" />
              <div className="near" />
            </div>
            <div className="copy">
              <b>Personal cloud gaming</b>
              <h1>Your games, anywhere.</h1>
              <p>Play on another device using the power of your PC.</p>
              {controls}
            </div>
          </article>
        )}
        {page < 2 && (
          <>
            <div className="row shelf">
              <h2>
                {page ? "Library" : "My games"} <small>{games.length}</small>
              </h2>
              <Button
                icon={<Add24Regular />}
                disabled={!supported}
                onClick={add}
              >
                Add game
              </Button>
            </div>
            <div className="grid">
              {games.map((p) => (
                <div className="tile" key={p}>
                  <button
                    className="cover"
                    disabled={disabled}
                    title={tip || p}
                    aria-label={"Start a Mineute with " + name(p)}
                    style={{ background: cover(p) }}
                    onClick={() => {
                      choose(p);
                      dialog("Start a Mineute");
                    }}
                  >
                    <span className="mono" aria-hidden>
                      {name(p).slice(0, 1).toUpperCase()}
                    </span>
                    <span className="play" aria-hidden>
                      <Play24Filled />
                    </span>
                  </button>
                  <div className="row">
                    <b title={p}>{name(p)}</b>
                    <Button
                      appearance="subtle"
                      title="Remove from library"
                      aria-label={"Remove " + name(p) + " from library"}
                      icon={<Dismiss24Regular />}
                      onClick={() => {
                        const rest = games.filter((g) => g !== p);
                        library(rest);
                        if (path === p) choose(rest[0] || "");
                      }}
                    />
                  </div>
                </div>
              ))}
              {supported && (
                <button className="cover empty" onClick={add}>
                  <Add24Regular />
                  {games.length ? "Add another game" : "Add your first game"}
                </button>
              )}
            </div>
            {!supported && (
              <p>Connect to your Windows or Linux PC to start playing.</p>
            )}
          </>
        )}
        {page === 2 && <Stats s={s} />}
        {page === 3 && (
          <>
            <h2>Updates</h2>
            <section>
              <div className="row">
                <b>Mineute {s.Version}</b>
                <Button
                  disabled={checking || installing}
                  onClick={() => (ready ? prompt(true) : recheck(check + 1))}
                >
                  {checking
                    ? "Checking…"
                    : ready
                      ? "Restart to update"
                      : "Check for updates"}
                </Button>
              </div>
              <label>
                Release stream
                <select
                  value={stream}
                  disabled={installing || checking}
                  onChange={(e) => {
                    stage("");
                    setChannel(e.target.value);
                  }}
                >
                  <option value="stable">Stable</option>
                  <option value="beta">Beta + stable</option>
                  <option value="alpha">Alpha + beta + stable</option>
                </select>
              </label>
              <p role="status">{updateNote}</p>
              <p>
                Mineute checks at startup. Newer versions download
                automatically. You choose when to restart.
              </p>
            </section>
            <h2>Appearance</h2>
            <section className="row">
              Light theme
              <Switch checked={light} onChange={() => setLight(!light)} />
            </section>
            {!supported && (
              <section className="row">
                Open connections in external browser
                <Switch
                  checked={external}
                  onChange={() => setExternal(!external)}
                />
              </section>
            )}
            {supported && (
              <>
                <h2>Dependencies</h2>
                <section>
                  {s.Platform === "windows"
                    ? "Open Mineute Dependencies from the Start menu to set up FFmpeg, WebView2 and optional controller and audio drivers."
                    : "Run setup-mineute.sh from the release downloads on Ubuntu or Debian. Add --gamepad for virtual controller access."}
                </section>
              </>
            )}
            <h2>Hosting defaults</h2>
            <section>
              <label>
                Foreground keyboard input
                <Switch
                  checked={nativeKeys}
                  onChange={() => setNativeKeys(!nativeKeys)}
                />
              </label>
              <p>
                Keep the game focused on the host. Turn off to use window
                messages only.
              </p>
              {s.Platform === "windows" && (
                <label>
                  Windows Graphics Capture
                  <Switch checked={wgc} onChange={() => setWGC(!wgc)} />
                </label>
              )}
              <label>
                WebRTC video over UDP
                <Switch checked={udp} onChange={() => setUDP(!udp)} />
              </label>
              <label>
                Adaptive video bitrate
                <Switch
                  checked={adaptive}
                  onChange={() => setAdaptive(!adaptive)}
                />
              </label>
              <p>
                Automatically reduce video traffic when the player falls behind.
              </p>
            </section>
            <section>
              <label>
                GPU encoding
                <Switch checked={gpu} onChange={() => setGPU(!gpu)} />
              </label>
              <p>
                {gpu
                  ? "Try NVIDIA, Intel, AMD or VA-API H.264. Falls back to CPU if unavailable"
                  : softwareAVC
                    ? "CPU · H.264 with zero lookahead. Falls back to JPEG for incompatible players"
                    : "CPU · Motion JPEG"}
                . Changes apply to new sessions.
              </p>
              {!gpu && (
                <label>
                  Low-latency CPU H.264
                  <Switch
                    checked={softwareAVC}
                    onChange={() => setSoftwareAVC(!softwareAVC)}
                  />
                </label>
              )}
              {(gpu || softwareAVC) && (
                <label>
                  H.264 bitrate
                  <select
                    value={bitrate}
                    onChange={(e) => setBitrate(+e.target.value)}
                  >
                    {[4, 8, 12, 20, 35, 50].map((n) => (
                      <option key={n} value={n}>
                        {n} Mbps
                      </option>
                    ))}
                  </select>
                </label>
              )}
              <label>
                Motion JPEG quality
                <select
                  value={quality}
                  onChange={(e) => setQuality(+e.target.value)}
                >
                  <option value={10}>Low bandwidth</option>
                  <option value={6}>Balanced</option>
                  <option value={3}>High detail</option>
                </select>
              </label>
              <label>
                Maximum width
                <select
                  value={width}
                  onChange={(e) => setWidth(+e.target.value)}
                >
                  {[960, 1280, 1920].map((n) => (
                    <option key={n} value={n}>
                      {n} px
                    </option>
                  ))}
                </select>
              </label>
              <label>
                Mouse movement and clicks
                <Switch checked={mouse} onChange={() => setMouse(!mouse)} />
              </label>
              {s.Platform === "windows" && mouse && (
                <>
                  <label>
                    Sync host cursor
                    <Switch
                      checked={syncCursor}
                      onChange={() => setSyncCursor(!syncCursor)}
                    />
                  </label>
                  <p>
                    Enable for games that read the physical cursor. Players can
                    move your cursor inside the foreground game window.
                  </p>
                </>
              )}
              {s.Platform === "windows" && (
                <label>
                  Game window controls
                  <Switch
                    checked={manage}
                    onChange={() => setManage(!manage)}
                  />
                </label>
              )}
              <label>
                Frame rate
                <select value={fps} onChange={(e) => setFPS(+e.target.value)}>
                  {[15, 24, 30, 45, 60, 90, 120].map((f) => (
                    <option key={f}>{f}</option>
                  ))}
                </select>
              </label>
              <label>
                Network port
                <input
                  type="number"
                  min="1024"
                  max="65535"
                  value={port}
                  onChange={(e) => setPort(+e.target.value)}
                />
              </label>
              <label>
                Audio buffer
                <select
                  value={audioBuffer}
                  onChange={(e) => setAudioBuffer(+e.target.value)}
                >
                  <option value={60}>60 ms · Low latency</option>
                  <option value={100}>100 ms · Balanced</option>
                  <option value={160}>160 ms · Smoother</option>
                </select>
              </label>
              <label>
                Audio capture device
                <input
                  placeholder="Silent by default"
                  value={audio}
                  onChange={(e) => setAudio(e.target.value)}
                />
              </label>
              <p>
                If sound cuts out, try the 160 ms buffer. Use a DirectShow
                loopback device on Windows or a PulseAudio monitor on Linux.
                This can share all system audio.
              </p>
            </section>
          </>
        )}
      </main>
      {ready && ask && !modal && (
        <div className="shade">
          <section role="dialog" aria-modal="true">
            <h2>Restart Mineute to Apply Update {ready}?</h2>
            <p>
              {s.Address
                ? "Stop hosting before restarting."
                : "The update is downloaded and verified. Mineute will close and reopen."}
            </p>
            <div className="actions">
              <Button
                appearance="primary"
                disabled={!!s.Address || installing}
                onClick={install}
              >
                {installing ? "Restarting…" : "Restart now"}
              </Button>
              <Button disabled={installing} onClick={() => prompt(false)}>
                Later
              </Button>
            </div>
          </section>
        </div>
      )}
      {modal && (
        <div className="shade">
          <section
            role="dialog"
            aria-modal="true"
            aria-labelledby="modal-title"
            className={connecting ? "connectDialog" : undefined}
            onKeyDown={(e) => {
              if (
                connecting &&
                e.key === "Escape" &&
                !e.nativeEvent.isComposing
              ) {
                dialog("");
              }
            }}
          >
            <div className="row">
              <h2 id="modal-title">{modal}</h2>
              <Button
                aria-label="Close"
                appearance="subtle"
                icon={<Dismiss24Regular />}
                onClick={() => dialog("")}
              />
            </div>
            {modal === "Start a Mineute" ? (
              <>
                <TabList
                  className="tabs"
                  selectedValue={tab}
                  onTabSelect={(_, d) => change(d.value as number)}
                >
                  <Tab value={0}>Session</Tab>
                  <Tab value={1}>Touch & controller</Tab>
                </TabList>
                {tab === 0 ? (
                  <>
                    <label>
                      Game
                      <select
                        value={path}
                        onChange={(e) => choose(e.target.value)}
                      >
                        {games.map((p) => (
                          <option value={p} key={p}>
                            {name(p)}
                          </option>
                        ))}
                      </select>
                    </label>
                    <Button onClick={add}>Browse…</Button>
                    <label>
                      Playtime per IP
                      <select
                        value={playtime}
                        onChange={(e) => setPlaytime(+e.target.value)}
                      >
                        {[1, 5, 10, 15, 30, 60, 90, 120, 360, 0].map((n) => (
                          <option key={n} value={n}>
                            {n ? n + "m" : "Unlimited"}
                          </option>
                        ))}
                      </select>
                    </label>
                    <p>
                      Reconnecting keeps the remaining time until you stop this
                      Mineute. Devices sharing an IP share the allowance.
                    </p>
                    <label>
                      Access
                      <select
                        value={+global}
                        onChange={(e) => remote(!!+e.target.value)}
                      >
                        <option value={0}>Local network</option>
                        <option value={1}>Global · Password protected</option>
                      </select>
                    </label>
                    {global ? (
                      <>
                        <label>
                          TLS hostname
                          <input
                            value={domain}
                            onChange={(e) => host(e.target.value)}
                          />
                        </label>
                        <label>
                          Password
                          <input
                            type="password"
                            placeholder="12+ characters"
                            value={pw}
                            onChange={(e) => password(e.target.value)}
                          />
                        </label>
                        <p>
                          Requires MINEUTE_CERT and MINEUTE_KEY and a reachable
                          host.
                        </p>
                      </>
                    ) : (
                      <p>
                        Anyone on the same subnet can play. Use a trusted
                        router.
                      </p>
                    )}
                  </>
                ) : (
                  <>
                    <label>
                      Virtual gamepad{" "}
                      <Switch
                        checked={gamepad}
                        onChange={() => setGamepad(!gamepad)}
                      />
                    </label>
                    <p>
                      {gamepad
                        ? "Send controller buttons, both sticks and triggers directly. Touch uses D-pad and A/B/X/Y. Requires " +
                          (s.Platform === "windows"
                            ? "ViGEmBus on the host."
                            : "host access to /dev/uinput.") +
                          " Other apps can see the virtual controller."
                        : "Map controller and touch buttons to keyboard keys."}
                    </p>
                    <p>
                      These keys apply when virtual gamepad is off. PlayStation
                      face buttons follow the same physical positions.
                    </p>
                    <div className="maps">
                      {labels.map((l, i) => (
                        <label key={l}>
                          {l}
                          <select
                            disabled={gamepad}
                            value={keys[i]}
                            onChange={(e) =>
                              map(
                                keys.map((k, j) =>
                                  i === j ? e.target.value : k,
                                ),
                              )
                            }
                          >
                            {[
                              ..."ABCDEFGHIJKLMNOPQRSTUVWXYZ",
                              "Space",
                              "Left",
                              "Up",
                              "Down",
                              "Right",
                            ].map((k) => (
                              <option key={k}>{k}</option>
                            ))}
                          </select>
                        </label>
                      ))}
                    </div>
                  </>
                )}
                <hr />
                <Button
                  appearance="primary"
                  disabled={
                    !path ||
                    (global && (!domain.trim() || pw.length < 12)) ||
                    new Set(keys).size !== 8
                  }
                  onClick={() => (tab ? open("Before you host") : change(1))}
                >
                  {tab ? "Review and start" : "Set controls"}
                </Button>
                {new Set(keys).size !== 8 && " Choose unique keys."}
              </>
            ) : modal === "Before you host" ? (
              <>
                <Shield24Regular />
                <p>
                  Players can send game keys
                  {nativeKeys ? " through foreground keyboard input" : ""}
                  {gamepad ? ", system-wide controller input" : ""}
                  {mouse ? ", clicks and scrolling" : ""}
                  {manage && s.Platform === "windows"
                    ? " and change the game window state"
                    : ""}
                  {mouse && syncCursor
                    ? " and move your host cursor inside the foreground game"
                    : ""}
                  . Mineute restricts input and the game process, but remote
                  code execution is still possible. Only run trusted games. You
                  accept this risk and agree Mineute is not liable for resulting
                  harm.
                </p>
                <p>
                  {global
                    ? "Global is for your own devices on other networks. Sharing with friends is unsupported. Never share access with strangers."
                    : "Local access is open to devices on your subnet. Never host on shared or public Wi-Fi."}
                </p>
                <div className="actions">
                  <Button appearance="primary" onClick={start}>
                    Yeah sure I agree
                  </Button>
                  {global && (
                    <Button
                      onClick={() => {
                        remote(false);
                        open("Start a Mineute");
                        change(0);
                      }}
                    >
                      Go Local (much safer)?
                    </Button>
                  )}
                </div>
              </>
            ) : (
              <>
                {modal === "Trust host" ? (
                  <>
                    <p>
                      The host can see and log your IP address for monitoring.
                      Only continue if you trust <strong>{address}</strong>.
                    </p>
                    <div className="actions">
                      <Button
                        autoFocus
                        onClick={() => dialog("Connect to a Mineute")}
                      >
                        Back
                      </Button>
                      <Button appearance="primary" onClick={join}>
                        I trust this host
                      </Button>
                    </div>
                  </>
                ) : (
                  <>
                    <p id="host-help">
                      Enter the address and port shown on your host PC.{" "}
                      {!supported && external
                        ? "The player opens in your browser."
                        : "Play directly in Mineute."}
                    </p>
                    {presets.length > 0 && (
                      <div
                        className="presets"
                        role="group"
                        aria-label="Saved hosts"
                      >
                        <strong>Saved hosts</strong>
                        {presets.map((p) => (
                          <div className="preset" key={p.origin}>
                            <Button
                              aria-pressed={selectedHost === p}
                              appearance="subtle"
                              onClick={() => {
                                connect(p.origin);
                                setPresetName(undefined);
                                fail("");
                              }}
                            >
                              <span>
                                {p.name}
                                {p.name !== p.origin && (
                                  <small>{p.origin}</small>
                                )}
                              </span>
                              <small className="hostScope">
                                {p.origin.startsWith("https:")
                                  ? "Global"
                                  : "Local"}
                              </small>
                            </Button>
                            <Button
                              aria-label={"Remove " + p.name}
                              title="Remove preset"
                              appearance="subtle"
                              icon={<Dismiss24Regular />}
                              onClick={() => {
                                savePresets(
                                  presets.filter((q) => q.origin !== p.origin),
                                );
                                if (selectedHost === p) {
                                  connect("");
                                  setPresetName(undefined);
                                }
                                addressField.current?.focus();
                              }}
                            />
                          </div>
                        ))}
                      </div>
                    )}
                    <label htmlFor="host-address">Host address</label>
                    <input
                      id="host-address"
                      ref={addressField}
                      autoFocus
                      autoComplete="off"
                      spellCheck={false}
                      aria-describedby={error ? "host-error" : "host-help"}
                      aria-invalid={!!error}
                      placeholder="192.168.1.20:9019"
                      value={address}
                      onKeyDown={(e) => {
                        if (
                          e.key === "Enter" &&
                          !e.nativeEvent.isComposing &&
                          address.trim()
                        ) {
                          e.preventDefault();
                          join();
                        }
                      }}
                      onChange={(e) => {
                        const nextHost = savedHost(endpoint(e.target.value));
                        if (nextHost !== selectedHost) setPresetName(undefined);
                        connect(e.target.value);
                        fail("");
                      }}
                    />
                    {error && (
                      <p id="host-error" role="alert">
                        {error}
                      </p>
                    )}
                    <label htmlFor="preset-name">Preset name (optional)</label>
                    <div className="saveHost">
                      <input
                        id="preset-name"
                        maxLength={48}
                        placeholder="Gaming PC"
                        value={presetName ?? selectedHost?.name ?? ""}
                        onKeyDown={(e) => {
                          if (
                            e.key === "Enter" &&
                            !e.nativeEvent.isComposing &&
                            address.trim()
                          )
                            savePreset();
                        }}
                        onChange={(e) => setPresetName(e.target.value)}
                      />
                      <Button disabled={!address.trim()} onClick={savePreset}>
                        {selectedHost ? "Update preset" : "Save preset"}
                      </Button>
                    </div>
                    <div className="actions">
                      <Button
                        appearance="primary"
                        disabled={!address.trim()}
                        onClick={join}
                      >
                        Connect
                      </Button>
                    </div>
                  </>
                )}
              </>
            )}
            {error && !connecting && <p role="alert">{error}</p>}
          </section>
        </div>
      )}
    </div>
  );
}
