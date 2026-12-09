// Run from the repository root after building web. All data is fictional and network access is intercepted.
const { chromium } = require(
    require.resolve("playwright", { paths: [__dirname + "/../web"] }),
  ),
  path = require("path"),
  fs = require("fs");
fs.mkdirSync("docs/preview", { recursive: true });
const At = "2030-05-18T16:35:00+08:00",
  dates = Array.from({ length: 7 }, (_, i) => "2030-05-" + (18 - i));
const common = {
  Room: "客厅",
  Status: "1",
  Warnings: [],
  Alerts: [],
  PlanEditable: true,
  Plan: [],
  Feed: {},
};
const once = { OneTime: { Rows: [], Unrecognized: 0 } };
const devices = [
  {
    ...common,
    Name: "智能猫砂盆",
    Serial: "box",
    Model: "CS106",
    Product: "10",
    ModelID: "18",
    Available: ["clean", "fill"],
    Margin: { Drum: true, SandBucket: true, Dustbin: true },
    Settings: {
      ...once,
      Today: {
        num: 7,
        avgDuration: 38,
        avgDuration2: 41,
        dateTime: "2030-05-18 15:46:00",
      },
      AutoShovel: { Switch: true, time: 20 },
      LitterType: "豆腐混合砂",
      WeightTolerance: 150,
    },
  },
  {
    ...common,
    Name: "Real 智能喂食器",
    Serial: "feed",
    Product: "8",
    ModelID: "3",
    Available: ["feed"],
    Feed: { timer: "9", total: "14", manual: "0" },
    Settings: {
      ...once,
      NextMealInfo: { Enable: true, FeedTime: "18:30", FeedSize: 3 },
      Desiccant: { RemainingDays: 19 },
      LackFood: false,
      BlockSensorSwitch: true,
      OutputSensorSwitch: true,
    },
    Plan: ["07:30", "11:30", "15:30", "18:30", "22:30"].map((Time, i) => ({
      Time,
      Mask: 127,
      Enabled: true,
      Portions: i === 4 ? 2 : 3,
    })),
  },
];
const family = {
  ID: "demo",
  Name: "小满的家",
  Devices: devices,
  Pets: ["小满", "月饼", "栗子"],
  PetIDs: ["1", "2", "3"],
  Profiles: [
    {
      Age: "2 岁 2 个月",
      Birthdate: "2028-03-18",
      Breed: "橘猫",
      Sex: "公",
      Neuter: "已绝育",
      WeightGrams: "4200",
    },
    { Age: "4 岁", Sex: "母", WeightGrams: "3600" },
    { Age: "1 岁", Sex: "公", WeightGrams: "3900" },
  ],
  Warnings: [],
};
const state = {
  connected: true,
  problem: "",
  snapshot: { At, Families: [family] },
};
(async () => {
  const browser = await chromium.launch({ channel: "chrome" });
  try {
    for (const [name, route, tab] of [
      ["home", "home"],
      ["box", "device/box"],
      ["feed", "device/feed", "喂食计划"],
      ["pet", "pet/1"],
    ]) {
      const desktop = name === "home",
        p = await browser.newPage({
          locale: "zh-CN",
          timezoneId: "Asia/Shanghai",
          viewport: desktop
            ? { width: 1280, height: 840 }
            : { width: 390, height: 1290 },
          deviceScaleFactor: desktop ? 1 : 2,
          serviceWorkers: "block",
        });
      await p.clock.setFixedTime(new Date(At));
      await p.addInitScript(
        (s) =>
          (window.EventSource = class {
            constructor() {
              setTimeout(() => this.onmessage({ data: JSON.stringify(s) }), 1);
            }
            close() {}
          }),
        state,
      );
      await p.route("**/*", (r) => {
        let req = r.request(),
          u = new URL(req.url());
        if (u.origin !== "https://example.invalid") return r.abort();
        if (u.pathname === "/api/report-cache")
          return r.fulfill({ body: "null", contentType: "application/json" });
        if (u.pathname === "/api/report") {
          let { metric } = req.postDataJSON();
          return r.fulfill({
            json: {
              At,
              RecordedDays: dates,
              Rows:
                metric === "events"
                  ? [
                      {
                        Time: "2030-05-18 15:46:00",
                        Title: "如厕 · 36 秒 · 4.213 kg",
                        Pets: ["小满"],
                      },
                      { Time: "2030-05-18 14:12:00", Title: "自动清理成功" },
                    ]
                  : dates.map((Label, i) => ({
                      Label,
                      Value:
                        metric === "weight"
                          ? [4.213, 4.205, 4.209, 4.187, 4.19, 4.18, 4.192][i]
                          : [3, 4, 3, 4, 5, 3, 4][i],
                      Seconds: 36,
                    })),
            },
          });
        }
        const root = path.resolve("web/dist"),
          f = path.resolve(
            root,
            "." + (u.pathname === "/" ? "/index.html" : u.pathname),
          );
        return f.startsWith(root + path.sep) && fs.existsSync(f)
          ? r.fulfill({ path: f })
          : r.abort();
      });
      await p.goto("https://example.invalid/#" + route);
      await p.locator(".shell").waitFor();
      if (tab) await p.getByRole("button", { name: tab, exact: true }).click();
      if (name === "pet") await p.locator(".trend").waitFor();
      if (name === "box") await p.locator(".timeline").waitFor();
      await p.waitForLoadState("networkidle");
      if (desktop)
        await p.setViewportSize({
          width: 1280,
          height: await p.evaluate(() => document.documentElement.scrollHeight),
        });
      await p.screenshot({ path: "docs/preview/" + name + ".png" });
      await p.close();
    }
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
