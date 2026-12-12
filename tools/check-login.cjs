// Isolated browser checks. Intercept all requests, including the captcha SDK.
const { chromium } = require(
  require.resolve("playwright", { paths: [__dirname + "/../web"] }),
);
const assert = require("node:assert/strict"),
  path = require("node:path");
const root = path.resolve(__dirname, "../web/dist");
async function main() {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    for (const width of [320, 390, 1366]) {
      const page = await browser.newPage({
        viewport: { width, height: 800 },
        serviceWorkers: "block",
      });
      page.setDefaultTimeout(5000);
      const sms = [],
        login = [],
        errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      if (width === 390) {
        await page.addInitScript(() => {
          for (const key of ["localStorage", "sessionStorage"])
            Object.defineProperty(window, key, {
              get() {
                throw new DOMException("Storage blocked", "SecurityError");
              },
            });
        });
      }
      await page.addInitScript(() => {
        window.EventSource = class {
          constructor() {
            queueMicrotask(() =>
              this.onmessage?.({ data: JSON.stringify({ connected: false }) }),
            );
          }
          close() {}
        };
      });
      await page.route("**/*", (route) => {
        const r = route.request(),
          u = new URL(r.url());
        if (u.hostname === "o.alicdn.com")
          return route.fulfill({
            contentType: "application/javascript",
            body: `window.initAliyunCaptcha=cfg=>{
 const b=document.createElement('button');b.textContent='模拟完成';
 b.onclick=()=>{cfg.captchaVerifyCallback('fixture');cfg.captchaVerifyCallback('fixture')};document.body.append(b)
 }`,
          });
        if (u.origin !== "https://panel.invalid") return route.abort();
        if (u.pathname === "/api/sms") {
          const body = r.postDataJSON();
          sms.push(body);
          return route.fulfill({
            json: body.value
              ? {
                  connected: false,
                  nextSMS: new Date(Date.now() + 60000).toISOString(),
                }
              : {
                  challenge: { sceneId: "test", prefix: "test", region: "cn" },
                },
          });
        }
        if (u.pathname === "/api/login") {
          login.push(r.postDataJSON());
          return route.fulfill({
            status: 400,
            json: { error: "请核对登录信息" },
          });
        }
        const file = path.resolve(
          root,
          "." + (u.pathname === "/" ? "/index.html" : u.pathname),
        );
        if (!file.startsWith(root + path.sep)) return route.abort();
        return route.fulfill({ path: file });
      });
      await page.goto("https://panel.invalid/");
      const hint = page.locator(".accountHint");
      await hint.getByText("如何给面板单独登录？").click();
      assert.match(await hint.innerText(), /家庭共享/);
      assert.ok(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
      await hint.locator("summary").click();
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      const phone = page.locator("#phone"),
        secret = page.locator("#secret");
      await phone.fill("＋８６ (138) 0000-0000");
      assert.equal(await phone.inputValue(), "13800000000");
      await click("获取验证码");
      const frame = page.frameLocator("#challenge");
      await frame.getByText("模拟完成").waitFor();
      const oldFrame = await page.locator("#challenge").elementHandle();
      await click("重新加载图形验证");
      await page.waitForFunction((el) => !el.isConnected, oldFrame);
      const complete = frame.getByText("模拟完成");
      await complete.waitFor();
      if (width === 320) await complete.press("Enter");
      else await complete.click();
      await page.getByText(/秒后重发/).waitFor();
      assert.deepEqual(sms, [
        { phone: "13800000000", value: "" },
        { phone: "13800000000", value: "fixture" },
      ]);
      await secret.fill("０１２ 345");
      await click("登录并同步");
      await page.getByRole("alert").waitFor();
      assert.equal(login[0].value, "012345");
      await click("手机密码");
      assert.equal(await secret.inputValue(), "");
      await secret.fill(" fixture pass ");
      await click("显示密码");
      assert.equal(await secret.getAttribute("type"), "text");
      await click("隐藏密码");
      assert.equal(await secret.getAttribute("type"), "password");
      await click("登录并同步");
      await page.getByRole("alert").waitFor();
      assert.equal(login[1].value, " fixture pass ");
      await click("邮箱密码");
      await page.locator("#email").fill("demo+cat@example.org");
      assert.equal(await secret.inputValue(), "");
      await secret.fill("fixture pass");
      await click("登录并同步");
      await page.getByRole("alert").waitFor();
      assert.deepEqual(login[2], {
        email: "demo+cat@example.org",
        mode: "email",
        value: "fixture pass",
      });
      assert.equal(login.length, 3);
      assert.equal(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
        true,
      );
      if (process.env.PANEL_SHOTS)
        await page.screenshot({
          path: path.join(
            process.env.PANEL_SHOTS,
            "loginCheck" + width + ".png",
          ),
          fullPage: true,
        });
      assert.deepEqual(errors, []);
      await page.close();
      console.log(width, "isolated login passed");
    }
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
