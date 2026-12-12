// Exercise nonempty plans against the compiled UI. All network requests are intercepted.
const { chromium } = require(
    require.resolve("playwright", { paths: [__dirname + "/../web"] }),
  ),
  assert = require("node:assert/strict"),
  path = require("node:path");
const root = path.resolve(__dirname, "../web/dist");
async function switchFamily(page, id) {
  await page.locator(".familyTrigger").click();
  const dialog = page.getByRole("dialog", { name: "切换家庭" });
  await dialog.locator(`button[data-family="${id}"]`).click();
  await dialog.waitFor({ state: "hidden" });
}

async function checkFamilyList(page, state) {
  const trigger = page.locator(".familyTrigger");
  await page.evaluate((next) => {
    const families = next.snapshot.Families;
    families[1].Name = "小满和月饼的家".repeat(6);
    families.unshift(
      ...Array.from({ length: 18 }, (_, index) => ({
        ...families[0],
        ID: "other-" + index,
        Name: "家庭 " + index,
      })),
    );
    window.updatePanel(next);
  }, state);
  await trigger.filter({ hasText: "小满" }).click();
  const list = page.locator(".familyList");
  await list.locator('[aria-pressed="true"]:focus').waitFor();
  assert(
    await list.evaluate((el) => {
      const current = el
        .querySelector('[aria-pressed="true"]')
        .getBoundingClientRect();
      const bounds = el.getBoundingClientRect();
      return (
        el.scrollTop > 0 &&
        el.scrollWidth <= el.clientWidth &&
        current.top >= bounds.top - 1 &&
        current.bottom <= bounds.bottom + 1 &&
        document.documentElement.scrollWidth <= innerWidth
      );
    }),
  );
  await page.getByRole("button", { name: "关闭家庭选择" }).click();
  await list.waitFor({ state: "hidden" });
  await page.evaluate((next) => window.updatePanel(next), state);
}

async function checkRestrictedStorage(page, origin, state) {
  await page.route("**/api/bark", (route) =>
    route.fulfill({
      json: { Configured: false, Server: "", History: [], Rules: {} },
    }),
  );
  await page.addInitScript(() => {
    for (const key of ["localStorage", "sessionStorage"])
      Object.defineProperty(window, key, {
        get() {
          throw new DOMException("Storage blocked", "SecurityError");
        },
      });
    window.deliveries = [];
    window.Notification = class {
      static permission = "granted";
      static async requestPermission() {
        return "granted";
      }
      constructor(_, options) {
        window.deliveries.push(options.body);
      }
    };
  });
  await page.goto(origin + "/");
  await page.reload();
  const family = page.locator(".familyTrigger");
  await family.waitFor();
  await page.evaluate((next) => {
    next.snapshot.At = new Date(Date.now() - 5 * 60000).toISOString();
    window.updatePanel(next);
  }, state);
  await page
    .locator(".staleSync")
    .filter({ hasText: "5 分钟前同步" })
    .waitFor();
  await switchFamily(page, "empty");
  assert.equal(await family.getAttribute("data-family"), "empty");
  await switchFamily(page, "demo");
  await page.goto(origin + "/#settings");
  await page.getByRole("button", { name: "开启页面通知" }).click();
  await page.getByRole("button", { name: "关闭页面通知" }).waitFor();
  const messages = await page.evaluate((next) => {
    const device = next.snapshot.Families[1].Devices[0];
    for (const alerts of [["A"], ["B", "A"], ["A", "B"], ["B"], [], ["B"]]) {
      device.Alerts = alerts;
      window.updatePanel(next);
    }
    device.Serial = "another";
    window.updatePanel(next);
    return window.deliveries;
  }, state);
  assert.deepEqual(messages, [
    "喂食器 · A",
    "喂食器 · B",
    "喂食器 · B",
    "喂食器 · B",
  ]);
}

async function main() {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    for (const width of [320, 1366]) {
      const origin =
        width === 320 ? "http://panel.invalid" : "https://panel.invalid";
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
              ID: "empty",
              Name: "家庭",
              Devices: [],
              Pets: [],
              PetIDs: [],
              Warnings: [],
            },
            {
              ID: "demo",
              Name: "家庭",
              Devices: [device],
              Pets: ["小橘", "小白"],
              PetIDs: ["1", "2"],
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
      const log = {
        ID: "demo-command",
        At: "2030-02-03T15:58:00Z",
        Action: "feed",
        Portions: 2,
        Outcome: "accepted",
        Review: { Result: "", Version: 0 },
      };
      const setting = {
        ...log,
        ID: "older",
        Intent: ["08:00 · 每天 · 4 份", "21:00 · 周一、三、五 · 2 份 · 关闭"],
        Action: "plan",
        Portions: 0,
        Outcome: "unknown",
        Review: { Result: "", Version: 0 },
      };
      page.on("pageerror", (e) => errors.push(e.message));
      let release;
      const slow = new Promise((resolve) => {
        release = resolve;
      });
      let offline = true;
      await page.route("**/*", async (route) => {
        const r = route.request(),
          u = new URL(r.url());
        if (u.origin !== origin) return route.abort();
        if (
          u.pathname === "/api/report-cache" ||
          u.pathname === "/api/report"
        ) {
          const local = u.pathname.endsWith("-cache");
          if (!local && offline) {
            await slow;
            return route.abort("connectionreset");
          }
          return route.fulfill({
            json: {
              At: state.snapshot.At,
              Rows: [
                {
                  Time: "2030-02-03 08:00:00",
                  Title: local ? "已存活动" : "最新活动",
                },
                ...[
                  "计划出粮成功 · 2 份",
                  "部分出粮 · 已出 1 份，剩余 1 份未出",
                  "计划出粮失败 · 2 份未出",
                  "计划出粮 · 结果待核对",
                ].map((Title) => ({ Time: "2030-02-03 08:00:07", Title })),
              ],
            },
          });
        }
        if (u.pathname === "/api/commands")
          return route.fulfill({
            json:
              r.postDataJSON().beforeID === log.ID
                ? [setting]
                : [{ ...log, HasMore: true }],
          });
        if (u.pathname === "/api/command-evidence")
          return route.fulfill({
            json: {
              Incomplete: true,
              Pending: false,
              Events: [
                { Time: "2030-02-04 00:01:02", Title: "计划出粮成功 · 1 份" },
              ],
            },
          });
        if (u.pathname === "/api/command-review") {
          const data = r.postDataJSON();
          const entry = data.requestID === setting.ID ? setting : log;
          if (
            !data.confirm ||
            data.requestID !== entry.ID ||
            data.version !== entry.Review.Version
          )
            return route.fulfill({ status: 409, json: { error: "stale" } });
          entry.Review = {
            Result: data.value,
            Version: data.version + 1,
            At: "2030-02-03T16:03:00Z",
          };
          return route.fulfill({ json: entry.Review });
        }
        if (u.pathname === "/api/action") {
          writes.push(r.postDataJSON());
          if (writes.length === 1)
            return width === 320
              ? route.abort("connectionreset")
              : route.fulfill({ json: {} });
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
      await page.goto(origin + "/#device/demo");
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      await page.getByText("已存活动").waitFor();
      await page.getByText(/正在同步，先显示/).waitFor();
      release();
      await page.getByText(/刷新失败，保留/).waitFor();
      assert(await page.getByText("已存活动").isVisible());
      offline = false;
      await click("刷新记录");
      await page.getByText("最新活动").waitFor();
      assert.equal(await page.getByText("已存活动").count(), 0);
      await page.getByText("4 条计划出粮记录").waitFor();
      for (const label of ["出粮成功", "部分出粮", "出粮失败", "待核对"]) {
        await page
          .locator(".visitGroups button")
          .filter({ hasText: label })
          .click();
        assert.equal(await page.locator(".timeline li").count(), 1);
        assert.equal(
          await page.locator(".timeline time").innerText(),
          "08:00:07",
        );
      }
      await click("全部动态");
      assert.equal(await page.locator(".timeline li").count(), 5);
      assert.equal(
        await page.evaluate(() => window.isSecureContext),
        width !== 320,
      );
      await click("出粮口遮挡");
      await click("操作日志");
      await click("查看设备动态并核对");
      await page.getByText("计划出粮成功 · 1 份").waitFor();
      assert(await page.getByText("保存核对结果").isDisabled());
      await click("无法确认");
      await click("保存核对结果");
      await page.getByText("现场记录 · 无法确认").waitFor();
      await click("现场记录 · 无法确认");
      await click("查看更早的操作");
      await page.getByText("本次请求的设置").click();
      await page.getByText("08:00 · 每天 · 4 份").waitFor();
      await click("核对设置结果");
      assert.equal(await page.getByText("操作后 15 分钟内的动态").count(), 0);
      await click("已完成");
      await click("保存核对结果");
      await page.getByText("现场记录 · 已完成").waitFor();
      assert.equal(setting.Review.Result, "done");
      await page.getByText("下发结果未知").waitFor();
      if (process.env.PANEL_SHOTS)
        await page.locator(".logList").screenshot({
          path: path.join(
            process.env.PANEL_SHOTS,
            "settingReview" + width + ".png",
          ),
        });
      await click("刷新最新日志");
      await page.getByText("查看更早的操作").waitFor();
      assert.equal(await page.getByText("现场记录 · 已完成").count(), 0);
      await click("现场记录 · 无法确认");
      assert.equal(log.Review.Result, "unclear");
      assert.equal(writes.length, 0);
      assert(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
      if (process.env.PANEL_SHOTS)
        await page.locator(".logList").screenshot({
          path: path.join(process.env.PANEL_SHOTS, "review" + width + ".png"),
        });
      await click("收起日志");
      await click("操作日志");
      await page.getByText("现场记录 · 无法确认").waitFor();
      await page.getByText("云端已受理").waitFor();
      await click("收起日志");
      await page.getByText(/出粮口传感器检测到遮挡/).waitFor();
      await click("喂食计划");
      const row = page.locator(".onceRow");
      await row.click();
      await page.getByLabel("启用这次安排").uncheck();
      await click("核对安排");
      await click("确认保存");
      const dialog = page.locator(".onceEditor[open]");
      await dialog.getByRole("alert").waitFor();
      assert.match(
        await dialog.getByRole("alert").innerText(),
        /操作结果未知.*勿重复提交/,
      );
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
        assert.match(
          w.requestID,
          /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/,
        );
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
      await page.clock.setFixedTime(new Date("2030-01-31T15:59:59Z"));
      await page.reload();
      const calendar = page.getByLabel("记录日期");
      assert.equal(await calendar.inputValue(), "2030-01-31");
      const wake = async (time) => {
        await page.clock.setFixedTime(new Date(time));
        await page.evaluate(() =>
          document.dispatchEvent(new Event("visibilitychange")),
        );
      };
      await wake("2030-01-31T16:00:01Z");
      await page.waitForFunction(
        () =>
          document.querySelector('[aria-label="记录日期"]')?.value ===
          "2030-02-01",
      );
      await calendar.fill("2030-01-29");
      await wake("2030-02-01T16:00:01Z");
      assert.equal(await calendar.inputValue(), "2030-01-29");
      await click("今天");
      assert.equal(await calendar.inputValue(), "2030-02-02");
      // A day without a saved device report gains its shared association
      // only after opening the source. A late preview must never undo it.
      let saved = false,
        deviceReads = 0,
        petReads = 0,
        unblock;
      const delayed = new Promise((resolve) => (unblock = resolve));
      await page.route("**/api/report*", async (route) => {
        const local = route.request().url().endsWith("-cache");
        const { metric } = route.request().postDataJSON();
        if (!["events", "petEvents"].includes(metric))
          return route.fulfill({ json: { At: state.snapshot.At, Rows: [] } });
        const deviceReport = metric === "events";
        if (!local && deviceReport) {
          deviceReads++;
          saved = true;
        }
        if (!local && !deviceReport) petReads++;
        const shared = saved;
        if (local && !deviceReport && !saved) await delayed;
        return route.fulfill({
          json: {
            At: state.snapshot.At,
            Rows: [
              {
                Serial: "box",
                Time: "2030-02-02 08:00:00",
                Title: "如厕 · 20 秒",
                Pets: shared ? ["小橘", "小白"] : [],
              },
            ],
          },
        });
      });
      await page.goto(origin + "/#pet/1");
      state.snapshot.Families[1].Devices.push({
        Serial: "box",
        Name: "猫砂盆",
        Available: ["clean"],
        Settings: {},
        Alerts: [],
        Warnings: [],
      });
      await page.evaluate((next) => window.updatePanel(next), state);
      await click("活动明细");
      const source = page.locator(".sameDay > button");
      await source.waitFor();
      assert.equal(deviceReads, 0);
      assert.equal(await page.locator(".sharedVisit").count(), 0);
      await source.click();
      await page.locator(".sameDay .sharedVisit").waitFor();
      await page.locator(".recordPanel > .timeline .sharedVisit").waitFor();
      const late = page.waitForResponse(
        (r) =>
          r.url().endsWith("/report-cache") &&
          r.request().postDataJSON().metric === "petEvents",
      );
      unblock();
      await (await late).finished();
      await source.click();
      assert.equal(await page.locator(".sharedVisit").count(), 1);
      assert.equal(deviceReads, 1);
      assert.equal(petReads, 1);
      assert.deepEqual(errors, []);
      const family = page.locator(".familyTrigger");
      assert.equal(await family.getAttribute("data-family"), "demo");
      await family.press("Enter");
      const picker = page.getByRole("dialog", { name: "切换家庭" });
      await picker.waitFor();
      await picker.locator('[aria-pressed="true"]:focus').waitFor();
      await page.keyboard.press("Escape");
      await picker.waitFor({ state: "hidden" });
      assert(await family.evaluate((el) => el === document.activeElement));
      await switchFamily(page, "empty");
      await page.waitForURL("**/#home");
      await page.goBack();
      await page.locator(".profile").waitFor();
      assert.equal(await family.getAttribute("data-family"), "demo");
      await page.goForward();
      await page.waitForURL("**/#home");
      await page.reload();
      assert.equal(await family.getAttribute("data-family"), "empty");
      await switchFamily(page, "demo");
      await page.reload();
      assert.equal(await family.getAttribute("data-family"), "demo");
      await page.evaluate(() =>
        localStorage.setItem("homerunding.family", "gone"),
      );
      await page.reload();
      assert.equal(await family.getAttribute("data-family"), "demo");
      assert.deepEqual(errors, []);
      await checkFamilyList(page, state);
      await page.getByRole("link", { name: "查看喂食器" }).click();
      await page.waitForURL("**/#device/demo?family=demo");
      await switchFamily(page, "empty");
      await page.waitForURL("**/#home");
      await page.goBack();
      await page
        .getByRole("button", { name: "立即喂食", exact: true })
        .first()
        .waitFor();
      assert.equal(await family.getAttribute("data-family"), "demo");
      await page.goto(origin + "/#device/demo?family=missing");
      await page.getByText(/找不到对应的家庭/).waitFor();
      assert.equal(await family.getAttribute("data-family"), "");
      assert.deepEqual(errors, []);
      await checkRestrictedStorage(page, origin, state);
      assert.deepEqual(errors, []);
      await page.close();
      console.log(width, "isolated plan and history checks passed");
    }
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
