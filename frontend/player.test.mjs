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
  await page.mouse.click(400, 100); // letterbox
  await page.mouse.click(400, 400);
  await page.keyboard.press("Escape");
  await page.keyboard.press("w");
  await until(() => input.includes("1") && input.includes("0"));
  await page.getByRole("button", { name: "Window", exact: true }).click();
  await page.getByRole("button", { name: "Maximize" }).click();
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
  // Test H.264 playback with software-generated fragments on GPU-less CI.
  const mp4 = execFileSync("ffmpeg", [
    ...fixture,
    "-frames:v",
    "30",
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
  let start = 0,
    frames = 0;
  socket.send(JSON.stringify({ encoder: "h264_nvenc" }));
  for (let i = 0; i < mp4.length;) {
    const kind = mp4.toString("ascii", i + 4, i + 8);
    i += mp4.readUInt32BE(i);
    if (kind === "moov" || kind === "mdat") {
      socket.send(
        Buffer.concat([
          Buffer.from([kind === "moov" ? 1 : 2]),
          mp4.subarray(start, i),
        ]),
      );
      start = i;
      if (kind === "mdat") {
        frames++;
        await until(
          () => input.filter((m) => m === "ack").length >= frames + 1,
        );
      }
    }
  }
  await page.waitForFunction(
    () => document.querySelector("video").videoWidth === 320,
    null,
    { timeout: 5000 },
  );
  assert.ok(!input.includes("cpu"));
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
  server.httpServer.close();
}
