import { readFileSync } from "node:fs";
import { chromium } from "playwright-core";
import { preview } from "vite";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { setTimeout as wait } from "node:timers/promises";

const policy = readFileSync("../app.go", "utf8").match(
  /"Content-Security-Policy", "([^"]+)"/,
)[1];
const server = await preview({
  preview: {
    host: "127.0.0.1",
    port: 4173,
    strictPort: true,
    headers: { "Content-Security-Policy": policy },
  },
});
const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 800, height: 800 } });
  await page.addInitScript(() => {
    window.audioStarts = [];
    const start = AudioBufferSourceNode.prototype.start;
    AudioBufferSourceNode.prototype.start = function (when, ...rest) {
      window.audioStarts.push({
        when,
        now: this.context.currentTime,
        rate: this.playbackRate.value,
      });
      return start.call(this, when, ...rest);
    };
  });
  const input = [],
    errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  let socket;
  await page.routeWebSocket("**/play", (ws) => {
    socket = ws;
    ws.onMessage((m) => input.push(m));
  });
  await page.goto("http://127.0.0.1:4173");
  await page.getByRole("button", { name: "Connect", exact: true }).click();
  async function until(check) {
    for (let i = 0; i < 100; i++) {
      if (check()) return;
      await wait(50);
    }
    throw Error(JSON.stringify({ input, errors }));
  }
  await until(() => input.includes("gpu"));
  socket.send(
    JSON.stringify({
      position: 0,
      audioBuffer: 100,
      keys: ["W", "A", "S", "D", "Space", "Q", "E", "R"],
      windows: true,
      mouse: true,
    }),
  );
  socket.send(JSON.stringify({ encoder: "mjpeg" }));
  const fixture = [
    "-v",
    "error",
    "-f",
    "lavfi",
    "-i",
    "color=blue:s=320x180:r=30",
  ];
  socket.send(
    execFileSync("ffmpeg", [
      ...fixture,
      "-frames:v",
      "1",
      "-f",
      "image2pipe",
      "-vcodec",
      "mjpeg",
      "pipe:1",
    ]),
  );
  await until(() => input.includes("ack"));
  for (let n = 0; n < 8; n++) socket.send(Buffer.alloc(3841));
  await page.waitForFunction(() => window.audioStarts.length === 8, null, {
    timeout: 5000,
  });
  const scheduled = await page.evaluate(() => window.audioStarts);
  assert.ok(scheduled[0].when - scheduled[0].now > 0.08);
  for (let i = 1; i < scheduled.length; i++)
    assert.ok(
      Math.abs(
        scheduled[i].when -
          scheduled[i - 1].when -
          0.02 / scheduled[i - 1].rate,
      ) < 0.0001,
    );
  await page.locator("canvas").evaluate((el) => {
    for (let x = 220; x <= 600; x += 10)
      el.dispatchEvent(
        new PointerEvent("pointermove", {
          bubbles: true,
          clientX: x,
          clientY: 400,
          buttons: 0,
        }),
      );
  });
  await until(() =>
    input.some((m) => m.startsWith("{") && JSON.parse(m).Mouse?.X === 0.75),
  );
  await page.mouse.click(400, 100); // letterbox
  await page.mouse.click(400, 400);
  await page.keyboard.press("Escape");
  await page.keyboard.press("w");
  await until(() => input.includes("1") && input.includes("0"));
  await page.getByRole("button", { name: "Window", exact: true }).click();
  await page.getByRole("menuitem", { name: "Maximize" }).click();
  await until(() => input.includes('{"Window":"maximize"}'));
  const events = input
    .filter((m) => m.startsWith("{"))
    .map((m) => JSON.parse(m));
  const clicks = events.filter((e) => e.Mouse?.Buttons === 1);
  assert.equal(clicks.length, 1);
  assert.equal(clicks[0].Mouse.X, 0.5);
  assert.equal(clicks[0].Mouse.Y, 0.5);
  assert.ok(events.some((e) => e.Mouse?.Buttons === 0));
  assert.ok(events.some((e) => e.Key === "Escape" && e.Down));
  // Pointer actions return control to the game. Entering the toolbar releases
  // direct and mapped keys, then handles navigation locally.
  const start = input.length;
  await page.keyboard.down("w");
  await page.keyboard.down("x");
  await page.keyboard.press("F6");
  await page.keyboard.up("w");
  await page.keyboard.up("x");
  await until(() => input.slice(start).includes('{"Key":"X","Down":false}'));
  assert.ok(input.slice(start).includes("1"));
  await until(() => input.slice(start).includes("0"));
  const menuStart = input.length;
  const firstItem = page.getByRole("menuitem", { name: "Focus" });
  await page.keyboard.press("Space");
  await firstItem.waitFor({ timeout: 5000 });
  await page.keyboard.press("Escape");
  await firstItem.waitFor({ state: "hidden", timeout: 5000 });
  await page.keyboard.press("Enter");
  await firstItem.waitFor({ timeout: 5000 });
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await until(() => input.slice(menuStart).includes('{"Window":"minimize"}'));
  await page.keyboard.press("F6");
  await page.keyboard.press("z");
  await until(() => input.slice(menuStart).includes('{"Key":"Z","Down":false}'));
  assert.deepEqual(
    input.slice(menuStart).filter((m) =>
      m.startsWith('{"Key":') || (/^\d+$/.test(m) && Number(m) < 256),
    ),
    ['{"Key":"Z","Down":true}', '{"Key":"Z","Down":false}'],
  );
  // Test H.264 playback with software-generated fragments on GPU-less CI.
  const mp4 = execFileSync("ffmpeg", [
    ...fixture,
    "-frames:v",
    "30",
    "-vf",
    "scale=640:360",
    "-c:v",
    "libx264",
    "-g",
    "1",
    "-bf",
    "0",
    "-movflags",
    "+frag_every_frame+empty_moov+default_base_moof",
    "-f",
    "mp4",
    "pipe:1",
  ]);
  const index = mp4.indexOf("avcC");
  const config = mp4.subarray(
    index + 4,
    index - 4 + mp4.readUInt32BE(index - 4),
  );
  const prefix = Buffer.alloc(3);
  prefix[0] = 2;
  prefix.writeUInt16BE(config.length, 1);
  let frames = 0;
  socket.send(JSON.stringify({ encoder: "h264_nvenc" }));
  for (let i = 0; i < mp4.length; ) {
    const size = mp4.readUInt32BE(i);
    if (mp4.toString("ascii", i + 4, i + 8) === "mdat") {
      socket.send(
        Buffer.concat([prefix, config, mp4.subarray(i + 8, i + size)]),
      );
      frames++;
      await until(() => input.filter((m) => m === "ack").length >= frames + 1);
    }
    i += size;
  }
  assert.equal(frames, 30);
  assert.equal(await page.locator("canvas").evaluate((el) => el.width), 640);
  assert.ok(!input.includes("cpu"));
  assert.ok(input.includes("rtc"));
  assert.deepEqual(errors, []);
  const desktop = await browser.newPage();
  await desktop.addInitScript(() => {
    window.calls = [];
    window.go = {
      main: {
        App: {
          Status: async () => ({
            Platform: "windows",
            Version: "v0.3.0-alpha.1",
            Address: "",
          }),
          CheckUpdates: async (channel) => {
            window.calls.push(channel);
            return channel === "alpha" ? "v0.3.0-alpha.2" : "";
          },
          ApplyUpdate: async (version) => {
            window.calls.push(version);
          },
        },
      },
    };
  });
  await desktop.goto("http://127.0.0.1:4173");
  await desktop
    .getByText("Restart to install v0.3.0-alpha.2?")
    .waitFor({ timeout: 5000 });
  await desktop.getByRole("button", { name: "Later" }).click();
  await desktop.getByRole("button", { name: "Settings" }).click();
  await desktop.getByLabel("Release stream").selectOption("stable");
  await desktop
    .getByText("Up to date on this stream.")
    .waitFor({ timeout: 5000 });
  assert.deepEqual(await desktop.evaluate(() => window.calls), [
    "alpha",
    "stable",
  ]);
  await desktop.getByLabel("Release stream").selectOption("alpha");
  await desktop.getByText("Restart now").click();
  assert.equal(
    await desktop.evaluate(() => window.calls.at(-1)),
    "v0.3.0-alpha.2",
  );
} finally {
  await browser.close();
  server.httpServer.close();
}
