// Exercise nonempty plans against the compiled UI. All network requests are intercepted.
const { chromium } = require(
    require.resolve("playwright", { paths: [__dirname + "/../web"] }),
  ),
  assert = require("node:assert/strict"),
  path = require("node:path");
const root = path.resolve(__dirname, "../web/dist");
async function main() {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    for (const width of [320, 1366]) {
      const page = await browser.newPage({
        viewport: { width, height: 760 },
        serviceWorkers: "block",
      });
      page.setDefaultTimeout(6000);
      const id = "9223372036854775806",
        job = {
          ID: id,
          Date: "2030-02-03",
          Time: "10:00",
          Enabled: true,
          Portions: 2,
        };
      const device = {
        Serial: "demo",
        Name: "喂食器",
        Available: ["feed"],
        Product: "8",
        ModelID: "3",
        Status: "1",
        Settings: {
          OutPutSensorStatus: "Block",
          OneTime: { Rows: [job], Unrecognized: 0 },
        },
        PlanEditable: true,
        Plan: [{ Time: "08:00", Enabled: true, Mask: 127, Portions: 1 }],
        Alerts: [],
        Warnings: [],
      };
      const state = {
        connected: true,
        problem: "",
        snapshot: {
          At: new Date().toISOString(),
          Families: [
            {
              ID: "demo",
              Name: "家庭",
              Devices: [device],
              Pets: [],
              PetIDs: [],
              Warnings: [],
            },
          ],
        },
      };
      await page.addInitScript((s) => {
        window.EventSource = class {
          constructor() {
            window.updatePanel = (next) =>
              this.onmessage({ data: JSON.stringify(next) });
            setTimeout(() => this.onmessage?.({ data: JSON.stringify(s) }), 0);
          }
          close() {}
        };
      }, state);
      const writes = [],
        errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", (route) => {
        const r = route.request(),
          u = new URL(r.url());
        if (u.origin !== "https://panel.invalid") return route.abort();
        if (u.pathname === "/api/action") {
          writes.push(r.postDataJSON());
          return route.fulfill({ status: 409, json: { error: "结果未知" } });
        }
        if (u.pathname.startsWith("/api/"))
          return route.fulfill({
            json: { ready: true, At: state.snapshot.At, Rows: [] },
          });
        const file = path.resolve(
          root,
          "." + (u.pathname === "/" ? "/index.html" : u.pathname),
        );
        if (!file.startsWith(root + path.sep)) return route.abort();
        return route.fulfill({ path: file });
      });
      await page.goto("https://panel.invalid/#device/demo");
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      await click("出粮口遮挡");
      await page.getByText(/出粮口传感器检测到遮挡/).waitFor();
      await click("喂食计划");
      const row = page.locator(".onceRow");
      await row.click();
      await page.getByLabel("启用这次安排").uncheck();
      await click("核对安排");
      await click("确认保存");
      const dialog = page.locator(".onceEditor[open]");
      await dialog.getByRole("alert").waitFor();
      assert(await dialog.getByText("确认保存").isDisabled());
      await click("取消");
      await row.click();
      await click("删除这条安排");
      await click("返回");
      assert.equal(writes.length, 1);
      await click("删除这条安排");
      await click("确认删除");
      await dialog.getByRole("alert").waitFor();
      assert.equal(writes.length, 2);
      for (const w of writes) {
        assert.equal(w.once.Before.ID, id);
        assert(w.confirm && w.requestID);
      }
      assert.equal(writes[0].once.Next.Enabled, false);
      assert.equal(writes[1].once.Delete, true);
      assert.equal(writes[1].once.Next, null);
      await click("取消");
      await row.click();
      await click("删除这条安排");
      await dialog.getByText("确认删除").waitFor();
      job.Time = "11:30";
      device.Settings.OutPutSensorStatus = "Normal";
      await page.evaluate((next) => window.updatePanel(next), state);
      await dialog.getByText(/安排已变化/).waitFor();
      assert(await dialog.getByText("确认删除").isDisabled());
      await click("取消");
      assert.equal(await page.getByText("出粮口遮挡").count(), 0);
      assert.equal(writes.length, 2);
      assert.deepEqual(errors, []);
      await page.close();
      console.log(width, "isolated plan checks passed");
    }
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
