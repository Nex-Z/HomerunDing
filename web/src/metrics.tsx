export type Settings = {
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
  return (
    <>
      {rows.map(([k, v]) => (
        <div className="row" key={k}>
          {k}
          <b>{v}</b>
        </div>
      ))}
    </>
  );
}
