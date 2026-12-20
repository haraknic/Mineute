import { chromium } from "playwright-core";
const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
  const launcher = await browser.newPage();
  launcher.setDefaultTimeout(4000);
  await launcher.addInitScript(() => {
    window.go = {
      main: {
        App: {
          Status: async () => ({
            Version: "v0.5.0-alpha.1",
            Platform: "windows",
            Address: "",
            Blocked: {},
            Uses: {},
            Seconds: {},
            Recent: [],
          }),
          CheckUpdates: async () => "",
        },
      },
    };
  });
  await launcher.goto(process.argv[2]);
  const openHosts = () =>
    launcher
      .getByRole("button", { name: /Connect to a Mineute/ })
      .first()
      .click();
  const address = launcher.getByLabel("Host address");
  const save = launcher.getByRole("button", { name: "Save preset" });
  await openHosts();
  await address.fill("https://user:password@example.org:9019");
  await save.click();
  await launcher.getByRole("alert").waitFor();
  if (await launcher.evaluate(() => localStorage.getItem("connectionPresets")))
    throw Error("Stored credentials");
  await address.fill("192.168.1.17:9019");
  await launcher.getByLabel("Preset name").fill("My PC");
  await save.click();
  await launcher.reload();
  await openHosts();
  await launcher.getByRole("button", { name: /^My PC/ }).click();
  if ((await address.inputValue()) !== "http://192.168.1.17:9019")
    throw Error("Preset lost on reload");
  await launcher.getByLabel("Remove My PC").click();
  if (
    (await launcher.evaluate(() =>
      localStorage.getItem("connectionPresets"),
    )) !== "[]"
  )
    throw Error("Preset not removed");
  await address.fill("https://example.org:9019");
  await save.click();
  await launcher.getByRole("button", { name: "Connect", exact: true }).click();
  await launcher.getByText("I trust this host", { exact: true }).waitFor();
  await launcher.close();
  for (const desktop of [false, true]) {
    const page = await browser.newPage();
    page.on("pageerror", (e) => console.error(e.message));
    if (desktop)
      await page.addInitScript(() => {
        const WS = window.WebSocket;
        window.WebSocket = class extends WS {
          constructor(url) {
            super(url.replace("/play", "/bridge"));
          }
        };
      });
    await page.goto(process.argv[2]);
    await page.getByRole("button", { name: "Connect", exact: true }).click();
    try {
      await page.waitForFunction(
        () =>
          document.querySelector("canvas")?.width === 320 &&
          document.querySelector("small")?.innerText.includes("WebRTC UDP"),
        null,
        { timeout: 15000 },
      );
      await page.waitForTimeout(1100);
      if (!/^[1-9]\d* FPS/.test(await page.locator("small").innerText()))
        throw Error("No displayed UDP frames");
      await page.keyboard.press("w");
      await page.keyboard.press("Escape");
      await page.waitForTimeout(200);
      await page.getByText("Leave", { exact: true }).click();
      await page.close();
    } catch (e) {
      console.error({ desktop, text: await page.locator("body").innerText() });
      throw e;
    }
  }
} finally {
  await browser.close();
}
