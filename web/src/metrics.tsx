export type Settings = {
  Firmware?: string;
  PowerConnected?: boolean;
  BatteryPresent?: boolean;
  BatteryPercent?: number;
  AutoCover?: boolean;
  NearbySensitivity?: number;
  LitterSensitivity?: number;
  WasteSensitivity?: number;
  LackFood?: boolean;
  LitterType?: string;
  WeightTolerance?: number;
  Today?: {
    num: number;
    avgDuration: number;
    avgDuration2?: number;
    dateTime: string;
  };
  NextMealInfo?: { Enable: boolean; FeedTime: string; FeedSize: number };
  Desiccant?: { RemainingDays: number };
  AutoShovel?: { Switch: boolean; time: number };
  AutomaticSandAddingSwitch?: boolean;
  KittenProtection?: boolean;
  ChildLock?: boolean;
  KeyLockStatus?: boolean;
  NightMode?: { Switch: boolean; StartTimeInt?: number; EndTimeInt?: number };
  TimeZoneCompose?: { timeZone?: string };
  OutputSensorSwitch?: boolean;
  BlockSensorSwitch?: boolean;
  DeviceJamStatus?: boolean;
  ShovelPlan?: unknown[];
  OutPutSensorStatus?: string;
};
export function Metrics({ s }: { s: Settings }) {
  const rows: [string, string][] = [];
  if (typeof s.LackFood === "boolean")
    rows.push(["粮桶余量", s.LackFood ? "不足" : "充足"]);
  if (s.LitterType) rows.push(["猫砂种类", s.LitterType]);
  if (typeof s.WeightTolerance === "number")
    rows.push(["体重识别误差", `±${s.WeightTolerance} g`]);
  if (s.Desiccant)
    rows.push([
      "干燥剂",
      s.Desiccant.RemainingDays > 0
        ? "剩余 " + s.Desiccant.RemainingDays + " 天"
        : "需更换",
    ]);
  if (s.AutoShovel)
    rows.push([
      "自动清理",
      s.AutoShovel.Switch
        ? "开启 · 间隔 " + s.AutoShovel.time + " 分钟"
        : "关闭",
    ]);
  for (const [name, v] of Object.entries({
    幼猫保护: s.KittenProtection,
    自动掩埋: s.AutoCover,
    堵粮感应: s.BlockSensorSwitch,
    出粮检测: s.OutputSensorSwitch,
  })) {
    if (typeof v === "boolean") rows.push([name, v ? "开启" : "关闭"]);
  }
  if (typeof s.DeviceJamStatus === "boolean")
    rows.push(["堵粮状态", s.DeviceJamStatus ? "检测到堵粮" : "未检测到堵粮"]);
  if (Array.isArray(s.ShovelPlan))
    rows.push(["定时清理计划", s.ShovelPlan.length + " 条"]);
  const zone = s.TimeZoneCompose?.timeZone;
  if (zone) rows.push(["设备时区", zone]);
  const z = zone?.match(/^UTC([+-])(\d{2}):(\d{2})$/);
  const { StartTimeInt: a, EndTimeInt: b } = s.NightMode || {};
  if (z && typeof a === "number" && typeof b === "number") {
    const offset = (Number(z[2]) * 60 + Number(z[3])) * (z[1] === "-" ? -1 : 1);
    const mins = (v: number) => (Math.floor(v / 60) + offset + 1440) % 1440;
    const clock = (v: number) =>
      String(Math.floor(mins(v) / 60)).padStart(2, "0") +
      ":" +
      String(mins(v) % 60).padStart(2, "0");
    rows.push([
      "夜间时段",
      clock(a) + " 至 " + (mins(b) < mins(a) ? "次日 " : "") + clock(b),
    ]);
  }
  if (s.OutPutSensorStatus)
    rows.push([
      "出粮口传感器",
      s.OutPutSensorStatus === "Normal"
        ? "正常"
        : s.OutPutSensorStatus === "Block"
          ? "检测到遮挡"
          : "状态待核对",
    ]);
  const detection: [string, string][] = [];
  for (const [name, value] of Object.entries({
    宠物靠近灵敏度: s.NearbySensitivity,
    猫砂检测灵敏度: s.LitterSensitivity,
    集便箱报满灵敏度: s.WasteSensitivity,
  })) {
    if (typeof value === "number") detection.push([name, `档位 ${value}`]);
  }
  const hardware: [string, string][] = [];
  if (typeof s.PowerConnected === "boolean")
    hardware.push(["外接电源", s.PowerConnected ? "已连接" : "未连接"]);
  if (typeof s.BatteryPresent === "boolean")
    hardware.push([
      "备用电池",
      !s.BatteryPresent
        ? "未安装"
        : typeof s.BatteryPercent === "number"
          ? s.BatteryPercent + "%"
          : "已安装",
    ]);
  if (s.Firmware) hardware.push(["主固件版本", s.Firmware]);
  return (
    <>
      {(
        [
          ["运行设置", rows],
          ["感应设置", detection],
          ["硬件信息", hardware],
        ] as const
      ).map(
        ([title, items]) =>
          items.length > 0 && (
            <section className="metricGroup" key={title}>
              <h4>{title}</h4>
              {items.map(([k, v]) => (
                <div className="row" key={k}>
                  {k}
                  <b>{v}</b>
                </div>
              ))}
            </section>
          ),
      )}
    </>
  );
}
