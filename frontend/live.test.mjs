import { chromium } from "playwright-core";
const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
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
