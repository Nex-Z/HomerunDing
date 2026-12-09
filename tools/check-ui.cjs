// Run against a paired two-device panel with Playwright and Chrome installed.
const { chromium } = require(
  require.resolve("playwright", { paths: [__dirname + "/../web"] }),
);
const assert = require("node:assert/strict");
const base = process.env.PANEL_URL || "http://127.0.0.1:8787/";
async function main() {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    for (const width of [390, 1366, 320, 768]) {
      const p = await browser.newPage({
        viewport: { width, height: 844 },
        ignoreHTTPSErrors: process.env.PANEL_SELF_SIGNED === "1",
      });
      p.setDefaultTimeout(8000);
      const errors = [];
      p.on("pageerror", (e) => errors.push(e.message));
      await p.route("**/api/**", (route) => {
        const r = route.request(),
          path = new URL(r.url()).pathname;
        if (
          r.method() === "GET" ||
          path === "/api/commands" ||
          path === "/api/command-evidence" ||
          path === "/api/check-action" ||
          path === "/api/litter-options" ||
          path === "/api/report" ||
          path === "/api/report-cache" ||
          (path === "/api/bark" && r.postDataJSON()?.action === "read")
        )
          return route.continue();
        errors.push("Unexpected write " + path);
        return route.abort();
      });
      async function check(name) {
        if (
          name &&
          process.env.PANEL_SHOTS &&
          (width === 390 || width === 1366)
        )
          await p.screenshot({
            path: process.env.PANEL_SHOTS + "/" + name + width + ".png",
            fullPage: !name.includes("dialog"),
          });

        assert(
          await p.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
          "overflow at " + width,
        );
        const contrast = await p.evaluate(() => {
          const canvas = document.createElement("canvas");
          canvas.width = canvas.height = 1;
          const ctx = canvas.getContext("2d");
          function rgb(c) {
            ctx.clearRect(0, 0, 1, 1);
            ctx.fillStyle = c;
            ctx.fillRect(0, 0, 1, 1);
            return Array.from(ctx.getImageData(0, 0, 1, 1).data);
          }
          function lum(rgba) {
            const [r, g, b] = rgba
              .map((v) => v / 255)
              .map((v) =>
                v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4,
              );
            return 0.2126 * r + 0.7152 * g + 0.0722 * b;
          }
          const bad = [];
          for (const el of document.querySelectorAll(
            "button:enabled,button:enabled *",
          )) {
            if (
              !el.getClientRects().length ||
              !Array.from(el.childNodes).some(
                (n) => n.nodeType === 3 && n.textContent.trim(),
              )
            )
              continue;
            let bg = [255, 255, 255, 255];
            for (let a = el; a; a = a.parentElement) {
              const c = rgb(getComputedStyle(a).backgroundColor);
              if (c[3] === 255) {
                bg = c;
                break;
              }
            }
            const fg = lum(rgb(getComputedStyle(el).color)),
              back = lum(bg);
            const ratio =
              (Math.max(fg, back) + 0.05) / (Math.min(fg, back) + 0.05);
            if (ratio < 4.5) bad.push([el.textContent.slice(0, 18), ratio]);
          }
          return bad;
        });
        assert.deepEqual(
          contrast,
          [],
          "button contrast " + name + " " + JSON.stringify(contrast),
        );
        assert.deepEqual(errors, []);
      }
      await p.goto(base);
      await p.waitForSelector(".machine");
      await check();
      for (const btn of await p.locator(".machineBody>.filters button").all()) {
        await btn.click();
        const status = p.locator("dialog[open] .deviceCheck:not(.pending)");
        await status.waitFor({ timeout: 35000 });
        const blocked = await status.evaluate((el) =>
          el.classList.contains("blocked"),
        );
        assert.equal(
          await p
            .locator("dialog[open]")
            .getByRole("button", { name: /^确认/ })
            .isDisabled(),
          blocked,
        );
        await check("dialog" + (await btn.innerText()));
        await p.locator("dialog[open]").getByText("取消").click();
      }
      for (const [link, ready] of [
        [".litter .more", ".levels"],
        [".feeder .more", ".dailyPair"],
        [".petGrid a", ".trend"],
        ['nav a[href="#activity"]', ".sourceNote"],
        ['nav a[href="#settings"]', "#bark"],
        [".tools a", ".narrow h1"],
      ]) {
        await p.locator("nav a").first().click();
        await p.locator(link).first().click();
        await p.waitForSelector(ready);
        async function checkOnce(clean) {
          const list = p.locator(".singlePlans");
          if (!(await list.evaluate((el) => el.open)))
            await list.locator("summary").click();
          await list.locator(".addOnce").click();
          const editor = p.locator(".onceEditor[open]");
          assert(await editor.getByText("核对安排").isDisabled());
          await editor.locator("input[type=time]").fill("14:17");
          if (!clean) await editor.getByLabel("增加一份").click();
          const name = clean ? "onceClean" : "onceFeed";
          await check(name);
          await editor.getByText("核对安排").click();
          await editor
            .locator("[role=alert]")
            .or(editor.getByText("确认保存"))
            .waitFor();
          await check(name + "Review");
          if (await editor.getByText("返回").count())
            await editor.getByText("返回").click();
          await editor.getByText("取消").click();
        }
        const click = (label) =>
          p.getByRole("button", { name: label, exact: true }).click();
        if (link.includes(".more")) {
          const kind = link.includes("litter") ? "box" : "feed";
          await p.waitForSelector(".sourceNote");
          await check(kind);
          if (kind === "feed" && process.env.PANEL_FEED_DAY) {
            await p.getByLabel("记录日期").fill(process.env.PANEL_FEED_DAY);
            const group = p.getByRole("region", { name: "计划出粮记录" });
            const partial = group.getByRole("button", { name: /部分出粮/ });
            await partial.click();
            const count = Number((await partial.innerText()).match(/\d+/)[0]);
            assert.equal(await p.locator(".timeline li").count(), count);
            assert.match(
              await p.locator(".timeline time").first().innerText(),
              /^\d\d:\d\d:\d\d$/,
            );
            await group.scrollIntoViewIfNeeded();
            await check("feedReports");
            await click("全部动态");
          }

          if (kind === "box") {
            await click("如厕趋势");
            await p.waitForSelector(".columns");
            await check("boxchart");
            await click("近 8 周");
            await p.waitForSelector(".columns");
            await check("weeks");
            await click("近 6 个月");
            await p.waitForSelector(".columns");
            await p.locator(".columns button").first().click();
            await check("months");
            await click("状态变化");
            await p.locator(".calendarTools").getByText("今天").click();
            await p.waitForSelector(".sourceNote");
            const observation = p.locator(".observation details").last();
            await observation.waitFor();
            assert(await p.locator(".dayStrip .recordedDay").count());
            await check("historyClosed");
            await observation.locator("summary").click();
            await observation.locator("dl").waitFor();
            await observation.scrollIntoViewIfNeeded();
            await check("history");
            await click("设备动态");
            await p.locator(".dayStrip button").nth(5).click();
            await p.waitForSelector(".sourceNote");
            await check("events");
            if (process.env.PANEL_SHARED_DAY) {
              await p.getByLabel("记录日期").fill(process.env.PANEL_SHARED_DAY);
              const shared = p
                .locator(".visitGroups button")
                .filter({ hasText: "多只关联" });
              await shared.click();
              assert.equal(await shared.getAttribute("aria-pressed"), "true");
              await p.locator(".sharedVisit").first().waitFor();
              assert.equal(
                await p.locator(".timeline li").count(),
                await p.locator(".sharedVisit").count(),
              );
              await check("sharedVisits");
              await click("全部动态");
              assert.equal(await shared.getAttribute("aria-pressed"), "false");
            }
            await click("清理计划");
            const single = p.locator(".singlePlans");
            await single.locator("summary").waitFor();
            assert(!(await single.innerText()).includes("未同步"));
            if (!(await single.evaluate((el) => el.open)))
              await single.locator("summary").click();
            await check("cleanPlan");
            await checkOnce(true);
            const create = p.getByRole("button", { name: "创建计划" });
            if (await create.count()) {
              await create.click();

              const row = p.locator(".cleanInputs").first();
              await row.locator("input").fill("09:12");
              assert.equal(
                await row
                  .locator("button[aria-pressed]")
                  .getAttribute("aria-pressed"),
                "false",
              );
              await row.locator("button[aria-pressed]").click();
              await p.locator(".weekDays button").last().click();
              await check("cleanEdit");
              await click("核对修改");
              await check("dialogCleanPlan");
              await click("返回修改");
              await row.getByText("移除").click();
              assert(
                await p.getByText("核对修改", { exact: true }).isDisabled(),
              );
              await click("取消编辑");
            }
          }
          await click("操作日志");
          await p.waitForSelector(".logList");
          await check("logs");
          await click("收起日志");
          await click("维护");
          await p.waitForSelector(".careLine");
          await check(kind + "care");
          await p.locator(".careLine:enabled").first().click();
          const care = p.locator(".careEditor[open]");
          await check("dialogCare" + kind);
          await care.getByText("调整提醒周期").click();
          const interval = care.getByRole("spinbutton");
          const previous = await interval.inputValue();
          await interval.fill("0");
          assert(await care.getByText("核对周期").isDisabled());
          await interval.fill(previous === "2" ? "3" : "2");
          await care.getByText("核对周期").click();
          await care.getByText("确认保存").waitFor();
          await check("dialogCycle" + kind);
          await care.getByText("返回").click();
          await care.getByText("返回").click();
          if (await care.getByText("登记今天已完成").count()) {
            await care.getByText("登记今天已完成").click();
            await care.getByText("确认已完成").waitFor();
            await check("dialogDone" + kind);
          }
          await p.keyboard.press("Escape");
          await p.locator(".devicePanel>.choices").getByText("设置").click();
          await check(kind + "settings");
          if (kind === "box") {
            await p.locator(".weightLink").click();
            const weights = p.getByRole("dialog", { name: "体重识别误差" });
            assert(await weights.getByText("核对范围").isDisabled());
            const slider = weights.getByRole("slider");
            const oldWeight = Number(await slider.inputValue());
            await slider.fill(oldWeight === 500 ? "495" : "500");
            await check("dialogWeight");
            await weights.getByText("核对范围").click();
            await weights.getByText("确认保存").waitFor();
            await check("dialogWeightReview");
            await weights.getByText("返回").click();
            await weights.getByText("取消").click();
            await p.locator(".litterLink").click();
            const litter = p.getByRole("dialog", { name: "猫砂种类" });
            const options = litter.locator(".litterChoices button");
            await options.first().waitFor();
            assert((await options.count()) >= 2);
            await check("dialogLitter");
            await litter.getByRole("button", { name: /其他猫砂/ }).click();
            const custom = litter.getByPlaceholder("填写实际使用的猫砂名称");
            await custom.fill("");
            assert(await litter.getByText("核对选择").isDisabled());
            await custom.fill("自定义混合砂");
            await check("dialogLitterCustom");
            await litter.getByText("核对选择").click();
            await litter.getByText("确认保存").waitFor();
            await litter.getByText("返回").click();
            await litter.locator('[aria-pressed="false"]').first().click();
            await litter.getByText("核对选择").click();
            await litter.getByText("确认保存").waitFor();
            await check("dialogLitterReview");
            await litter.getByText("返回").click();
            await litter.getByText("取消").click();
            const sensors = p.locator(
              ".sensorLine:not(.weightLink):not(.litterLink)",
            );
            assert.equal(await sensors.count(), 3);
            for (const [i, row] of (await sensors.all()).entries()) {
              await row.click();
              const modal = p.locator(".sensorEditor[open]");
              assert(await modal.getByText("核对档位").isDisabled());
              if (i === 0)
                assert(
                  await modal.getByText("关闭", { exact: true }).isDisabled(),
                );
              await modal
                .locator("button[aria-pressed=false]:enabled")
                .first()
                .click();
              await check("dialogSensor" + i);
              await modal.getByText("核对档位").click();
              await modal.getByText("确认保存").waitFor();
              await check("dialogSensorReview" + i);
              await modal.getByText("返回").click();
              await modal.getByText("取消").click();
            }
            await p.locator(".intervalLink").click();
            const editor = p.getByRole("dialog", { name: "调整清理间隔" });
            const input = editor.getByRole("spinbutton");
            const old = await input.inputValue();
            await input.fill("61");
            assert(await editor.getByText("核对间隔").isDisabled());
            await editor
              .getByText(old === "60" ? "默认 · 30" : "软便 · 60")
              .click();
            assert.equal(
              await editor.locator("[aria-pressed=true]").count(),
              1,
            );
            assert(await editor.getByText("核对间隔").isEnabled());
            await check("dialogInterval");
            await editor.getByText("核对间隔").click();
            await editor.getByText("确认保存").waitFor();
            await check("dialogIntervalReview");
            await editor.getByText("返回").click();
            await editor.getByText("取消").click();
          }
          await p.locator(".nightLink:not(.intervalLink)").click();
          const night = p.getByRole("dialog", { name: "编辑夜间时段" });
          const start = night.getByLabel("夜间开始时间");
          const end = night.getByLabel("夜间结束时间");
          await start.fill("21:17");
          await end.fill("21:17");
          assert(await night.getByText("核对时段").isDisabled());
          await end.fill("06:13");
          await check("dialogNight" + kind);
          await night.getByText("核对时段").click();
          await night.getByText("21:17 至 次日 06:13").waitFor();
          await check("dialogNightReview" + kind);
          await night.getByText("返回修改").click();
          await night.getByText("取消").click();
          for (const sw of await p.getByRole("switch").all()) {
            await sw.click();
            await p.locator("dialog[open]").getByText("取消").click();
          }
        }
        if (link === ".feeder .more") {
          await click("喂食计划");
          await check("meals");
          await checkOnce(false);
          await p.locator(".meals:not(.singlePlans) summary").click();
          await check("collapsed");
          await p.locator(".meals:not(.singlePlans) summary").click();

          await p.getByText("编辑计划", { exact: true }).click();
          await check("editor");
          await p.locator(".weekDays button").first().click();
          await p.getByText("核对修改", { exact: true }).click();
          await check("dialogPlan");
          await p.locator("dialog[open]").getByText("返回修改").click();
          await p.getByText("取消编辑", { exact: true }).click();
        }
        if (link === ".petGrid a") {
          await check("pet");
          const bars = p.locator(".trend button");
          assert.equal(await bars.count(), 7);
          const known = await bars.evaluateAll((nodes) =>
            nodes
              .map((n) => n.getAttribute("aria-label"))
              .filter((v) => v.includes(" kg")),
          );
          if (known.length >= 2) {
            const [previous, last] = known.slice(-2);
            const grams = Math.round(
              (parseFloat(last.split(" ")[1]) -
                parseFloat(previous.split(" ")[1])) *
                1000,
            );
            const delta = await p.locator(".weightDelta").innerText();
            assert(
              delta.includes(previous.slice(0, 10)) &&
                delta.includes(grams === 0 ? "持平" : Math.abs(grams) + " 克"),
            );
          }
          await bars.first().click();
          const selected = (
            await bars.first().getAttribute("aria-label")
          ).slice(0, 10);
          await p.locator(".trendDay").click();
          assert.equal(await p.getByLabel("记录日期").inputValue(), selected);
          await p.waitForSelector(".sourceNote");
          await click("今天");
          await click("如厕");
          await p.waitForSelector(".columns");
          await check("petVisits");
          await click("活动明细");
          await p.locator(".dayStrip button").nth(5).click();
          await p.waitForSelector(".sourceNote");
          await check("petEvents");
          if (process.env.PANEL_SHARED_DAY) {
            const day = p.getByLabel("记录日期");
            const previous = await day.inputValue();
            await day.fill(process.env.PANEL_SHARED_DAY);
            const toggle = p.locator(".sameDay > button").first();
            await toggle.click();
            await p.locator(".sameDay .visitGroups").first().waitFor();
            await check("linkedDevice");
            await toggle.click();
            assert.equal(await p.locator(".sameDayBody").count(), 0);
            await day.fill(previous);
          }
          assert.match(await p.locator(".petFacts").innerText(), /生日/);
          assert.match(
            await p.locator(".petFacts").innerText(),
            /[0-9]{4}-[0-9]{2}-[0-9]{2}/,
          );
        }
        if (link.includes("settings")) {
          const issue = p.getByLabel("部分出粮或出粮失败");
          const initial = await issue.isChecked();
          await issue.click();
          await p.getByRole("button", { name: "刷新记录" }).click();
          await p.getByText("已刷新推送记录，保留当前编辑。").waitFor();
          assert.equal(await issue.isChecked(), !initial);
          await issue.click();
          for (const title of ["退出霍曼账号", "清除配置"]) {
            const btn = p.getByRole("button", { name: title, exact: true });
            if (await btn.isEnabled()) {
              await btn.click();
              await check("dialog" + title);
              await p.locator("dialog[open]").getByText("取消").click();
            }
          }
          const syncRule = p.getByLabel("霍曼同步中断");
          await syncRule.click();
          await check("syncRule");
          await syncRule.click();
          const expiry = p.getByLabel("霍曼登录失效");
          const outlet = p.getByLabel("出粮口持续遮挡");
          await outlet.click();
          await outlet.click();
          await expiry.click();
          await expiry.click();
          const careRule = p.getByLabel("清洗与擦拭提醒");
          const wasOn = await careRule.isChecked();
          if (!wasOn) await careRule.click();
          await p.getByLabel("提前天数").selectOption("3");
          await p.getByLabel("提醒时间（北京）").selectOption("10");
          await check("barkCare");
          if (!wasOn) await careRule.click();
          await p.getByLabel("每日家庭摘要").click();
          await check("summary");
          await p.getByLabel("每日家庭摘要").click();
        }
        await check(
          link.includes("settings")
            ? "bark"
            : link.includes("activity")
              ? "activity"
              : link.includes("tools")
                ? "alerts"
                : undefined,
        );
      }
      // Exercise multi-room filtering locally even in a single-room home.
      const response = await p.request.get(new URL("/api/state", base).href, {
        headers: { "X-HomerunDing": "1" },
      });
      const snapshot = await response.json();
      const devices = snapshot.snapshot.Families[0].Devices;
      devices.forEach((d, i) => (d.Room = i === 0 ? "书房" : ""));
      await p.route("**/api/stream", (route) =>
        route.fulfill({
          contentType: "text/event-stream",
          body: "data: " + JSON.stringify(snapshot) + "\n\n",
        }),
      );
      await p.goto(new URL("/?rooms-test", base).href);
      await p.locator(".roomFilter").getByText(/书房/).click();
      assert.equal(await p.locator(".machineGrid .machine").count(), 1);
      await p
        .locator(".roomFilter")
        .getByText(/未分配房间/)
        .click();
      assert.equal(
        await p.locator(".machineGrid .machine").count(),
        devices.length - 1,
      );
      await p
        .locator(".roomFilter")
        .getByText(/全部房间/)
        .click();
      assert.equal(
        await p.locator(".machineGrid .machine").count(),
        devices.length,
      );
      await check("rooms");
      await p.close();
      console.log(width, "passed");
    }
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
