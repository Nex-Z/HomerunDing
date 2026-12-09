// Run against a paired two-device panel with Playwright and Chrome installed.
const { chromium } = require("playwright");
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
          path === "/api/check-action" ||
          path === "/api/report" ||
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
        const click = (label) =>
          p.getByRole("button", { name: label, exact: true }).click();
        if (link.includes(".more")) {
          const kind = link.includes("litter") ? "box" : "feed";
          await p.waitForSelector(".sourceNote");
          await check(kind);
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
            await p.waitForSelector(".sourceNote");
            await check("history");
            await click("设备动态");
            await p.locator(".dayStrip button").nth(5).click();
            await p.waitForSelector(".sourceNote");
            await check("events");
          }
          await click("操作日志");
          await p.waitForSelector(".logList");
          await check("logs");
          await click("收起日志");
          await click("维护");
          await p.waitForSelector(".careLine");
          await check(kind + "care");
          await p.locator(".devicePanel>.choices").getByText("设置").click();
          await check(kind + "settings");
          await p.locator(".nightLink").click();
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
          await p.locator(".meals summary").click();
          await check("collapsed");
          await p.locator(".meals summary").click();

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
          await click("如厕");
          await p.waitForSelector(".columns");
          await check("petVisits");
          await click("活动明细");
          await p.locator(".dayStrip button").nth(5).click();
          await p.waitForSelector(".sourceNote");
          await check("petEvents");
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
