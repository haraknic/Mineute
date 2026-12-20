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
  const trigger = launcher
    .getByRole("button", { name: /Connect to a Mineute/ })
    .first();
  const openHosts = () => trigger.click();
  const hosts = launcher.getByRole("dialog", { name: "Connect to a Mineute" });
  const address = launcher.getByLabel("Host address");
  const save = launcher.getByRole("button", { name: "Save preset" });
  await openHosts();
  await hosts.waitFor();
  if (!(await address.evaluate((input) => input === document.activeElement)))
    throw Error("Host address did not receive focus");
  await launcher.keyboard.press("Escape");
  await hosts.waitFor({ state: "hidden" });
  if (!(await trigger.evaluate((button) => button === document.activeElement)))
    throw Error("Closing the dialog lost keyboard focus");
  await trigger.press("Enter");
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
  const pc = launcher.getByRole("button", { name: /^My PC/ });
  await pc.click();
  if ((await pc.getAttribute("aria-pressed")) !== "true")
    throw Error("Missing selected host");
  if ((await address.inputValue()) !== "http://192.168.1.17:9019")
    throw Error("Preset lost on reload");
  const nameField = launcher.getByLabel("Preset name");
  await address.clear();
  await address.fill("192.168.1.17:9019");
  if (
    (await pc.getAttribute("aria-pressed")) !== "true" ||
    (await nameField.inputValue()) !== "My PC"
  )
    throw Error("Bare LAN address did not recall the saved host");
  await nameField.fill("   ");
  await launcher.getByRole("button", { name: "Update preset" }).click();
  const saved = await launcher.evaluate(() =>
    JSON.parse(localStorage.getItem("connectionPresets")),
  );
  if (saved.length !== 1 || saved[0].name !== "My PC")
    throw Error("Saving an alias lost or duplicated the named preset");
  await nameField.fill("Unsaved rename");
  await address.fill("192.168.1.18:9019");
  if (await nameField.inputValue())
    throw Error("Leaving a saved host retained its pending rename");
  await nameField.fill("Other PC");
  await address.fill("192.168.1.19:9019");
  if ((await nameField.inputValue()) !== "Other PC")
    throw Error("Editing an unsaved address cleared its draft name");
  await address.fill("192.168.1.17:9019");
  if ((await nameField.inputValue()) !== "My PC")
    throw Error("Typing a saved host inherited an unrelated draft name");
  await nameField.fill("Bedroom");
  await address.fill("http://192.168.1.17:9019");
  if ((await nameField.inputValue()) !== "Bedroom")
    throw Error("An equivalent spelling cleared an intentional rename");
  await nameField.press("Enter");
  await address.fill("192.168.1.17:9019/");
  await launcher.getByLabel("Remove Bedroom").click();
  if (await address.inputValue()) throw Error("Removed host remained selected");
  if (
    (await launcher.evaluate(() =>
      localStorage.getItem("connectionPresets"),
    )) !== "[]"
  )
    throw Error("Preset not removed");
  await launcher.setViewportSize({ width: 320, height: 568 });
  const globalHost = "https://" + "h".repeat(60) + ".example.org:9019";
  await address.fill(globalHost);
  await nameField.fill("W".repeat(48));
  await save.click();
  await hosts.getByText("Global", { exact: true }).waitFor();
  if (
    await hosts.evaluate((dialog) =>
      [dialog, dialog.querySelector(".presets")].some(
        (el) => el.scrollWidth > el.clientWidth,
      ),
    )
  )
    throw Error("Saved host overflows the narrow dialog");
  await address.press("Enter");
  await launcher.getByText("I trust this host", { exact: true }).waitFor();
  await launcher.getByRole("button", { name: "Back", exact: true }).click();
  await hosts.waitFor();
  if ((await address.inputValue()) !== globalHost)
    throw Error("Trust step lost host");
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
      // The overlay fades after 3 s without pointer activity; move the mouse
      // like a player would before reaching for Leave.
      await page.mouse.move(160, 90);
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
