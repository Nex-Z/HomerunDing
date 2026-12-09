import { useEffect, useState } from "react";
import {
  PawPrint,
  Utensils,
  Brush,
  Clock3,
  TriangleAlert,
  RefreshCw,
  ChevronLeft,
  ChevronRight,
  CalendarDays,
  ChartNoAxesColumn,
  Scale,
  History,
} from "lucide-react";
import { request } from "./details";
type Row = {
  Time: string;
  Title: string;
  Pets?: string[];
  Label: string;
  Value: number | null;
  Seconds?: number | null;
};
type Report = { At: string; Rows: Row[]; Warning: string };
type Target = { family: string; subject: string };
const today = () =>
  new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Shanghai" }).format(
    new Date(),
  );
function shift(date: string, n: number) {
  const d = new Date(date + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}
export function Choice({
  items,
  value,
  set,
  label,
}: {
  items: Record<string, string>;
  value: string;
  set: (x: string) => void;
  label: string;
}) {
  return (
    <div className="choices" role="group" aria-label={label}>
      {Object.entries(items).map(([k, v]) => (
        <button key={k} aria-pressed={k === value} onClick={() => set(k)}>
          {v}
        </button>
      ))}
    </div>
  );
}
export function Empty({ children }: { children: React.ReactNode }) {
  return (
    <div className="quiet">
      <span className="artwork mascot" aria-hidden />
      {children}
    </div>
  );
}
function Calendar({ date, set }: { date: string; set: (s: string) => void }) {
  const end = date > shift(today(), -3) ? today() : shift(date, 3);
  return (
    <>
      <div className="calendarTools">
        <button aria-label="前一周" onClick={() => set(shift(date, -7))}>
          <ChevronLeft />
        </button>
        <label>
          <CalendarDays />
          {date.replaceAll("-", " / ")}
          <input
            type="date"
            aria-label="记录日期"
            max={today()}
            value={date}
            onChange={(e) => {
              if (e.target.value && e.target.value <= today())
                set(e.target.value);
            }}
          />
        </label>
        <button onClick={() => set(today())}>今天</button>
        <button
          aria-label="后一周"
          disabled={date === today()}
          onClick={() =>
            set(shift(date, 7) > today() ? today() : shift(date, 7))
          }
        >
          <ChevronRight />
        </button>
      </div>
      <div className="dayStrip">
        {Array.from({ length: 7 }, (_, i) => shift(end, i - 6)).map((d) => (
          <button
            key={d}
            aria-label={d}
            aria-pressed={d === date}
            onClick={() => set(d)}
          >
            <span>{"日一二三四五六"[new Date(d).getUTCDay()]}</span>
            <b>{Number(d.slice(-2))}</b>
          </button>
        ))}
      </div>
    </>
  );
}
function Timeline({ rows, pet }: { rows: Row[]; pet: boolean }) {
  return (
    <ol className="timeline">
      {rows.map((x, i) => {
        const toilet = x.Title.startsWith("如厕"),
          feed = /^(计划出粮|部分出粮).* · /.test(x.Title),
          warning = /失败|未出|已终止|待核对/.test(x.Title),
          Icon = warning
            ? TriangleAlert
            : toilet
              ? PawPrint
              : x.Title.includes("粮")
                ? Utensils
                : x.Title.includes("清理")
                  ? Brush
                  : Clock3;
        return (
          <li key={i} className={warning ? "eventWarning" : undefined}>
            <time title={x.Time}>{x.Time.slice(11, 16) || x.Time}</time>
            <span className="eventIcon">
              <Icon />
            </span>
            <div>
              <b>
                {toilet
                  ? pet
                    ? "如厕"
                    : (x.Pets?.join("、") || "未识别宠物") + " · 如厕"
                  : feed
                    ? x.Title.split(" · ")[0]
                    : x.Title || "设备动态"}
              </b>
              {toilet || feed ? (
                <small>{x.Title.split(" · ").slice(1).join(" · ")}</small>
              ) : (
                <small>{x.Pets?.join("、")}</small>
              )}
            </div>
          </li>
        );
      })}
    </ol>
  );
}
function Chart({
  rows,
  weight,
  period,
}: {
  rows: Row[];
  weight: boolean;
  period: string;
}) {
  const [index, I] = useState(0),
    ordered = [...rows].reverse(),
    pick = rows[index] || rows[0];
  const unit = weight ? " kg" : " 次",
    peak = Math.max(0.001, ...rows.map((r) => r.Value ?? 0));
  const label = (r: Row) =>
    period === "week" ? "第" + r.Label + "周" : r.Label;
  const total = rows.reduce((n, r) => n + (r.Value || 0), 0);
  return (
    <div className="chart">
      <div className="chartRead">
        <span>{label(pick)}</span>
        <b>{pick.Value == null ? "暂无数据" : pick.Value + unit}</b>
        {!weight && pick.Seconds != null && !!pick.Value && (
          <span>平均 {Math.round(pick.Seconds)} 秒</span>
        )}
      </div>
      <div className="columns trend">
        {ordered.map((r, i) => {
          const h = (100 * (r.Value || 0)) / peak;
          return (
            <button
              key={i}
              aria-label={label(r) + " " + (r.Value ?? "未知") + unit}
              aria-pressed={r === pick}
              onClick={() => I(rows.length - 1 - i)}
            >
              <b>{r.Value ?? "—"}</b>
              <svg viewBox="0 0 24 110" preserveAspectRatio="none" aria-hidden>
                <rect
                  x="2"
                  width="20"
                  y={105 - h}
                  height={h}
                  rx="4"
                  fill="currentColor"
                />
              </svg>
              <span>
                {period === "day"
                  ? r.Label.slice(5).replace("-", "/")
                  : period === "month"
                    ? r.Label.slice(-2) + "月"
                    : label(r)}
              </span>
            </button>
          );
        })}
      </div>
      <p className="caption">
        {weight ? "仅展示有记录的日期" : "已返回记录合计 " + total + " 次"} ·
        点选柱形查看详情
      </p>
    </div>
  );
}
function useReport(
  target: Target,
  metric: string,
  period: string,
  rev: number,
) {
  const key = JSON.stringify([
    target.family,
    target.subject,
    metric,
    period,
    rev,
  ]);
  const [state, S] = useState<{ key?: string; data?: Report; error?: string }>(
    {},
  );
  useEffect(() => {
    if (!metric) return;
    let active = true;
    S({});
    request<Report>("report", { ...target, metric, period })
      .then((data) => {
        if (active) S({ key, data });
      })
      .catch((e) => {
        if (active) S({ key, error: e.message });
      });
    return () => {
      active = false;
    };
  }, [target.family, target.subject, metric, period, rev]);
  return state.key === key ? state : ({} as typeof state);
}
export function Reports({
  family,
  subject,
  pet = false,
  box = false,
  initial: _initial,
}: { pet?: boolean; box?: boolean; initial?: boolean } & Target) {
  const [metric, M] = useState(pet ? "weight" : "events"),
    [date, D] = useState(today),
    [period, P] = useState("day"),
    [rev, R] = useState(0);
  const timeline = ["events", "history", "petEvents"].includes(metric),
    target = { family, subject };
  const wt = useReport(target, pet ? "weight" : "", "day", rev),
    wc = useReport(target, pet ? "toilet" : "", "day", rev);
  const reuse = pet && !timeline && period === "day";
  const other = useReport(
    target,
    reuse ? "" : metric,
    timeline ? date : period,
    rev,
  );
  const { data, error } = reuse ? (metric === "weight" ? wt : wc) : other;
  const weight = wt.data?.Rows?.find((r) => r.Label === today()),
    visits = wc.data?.Rows?.find((r) => r.Label === today());
  const items: Record<string, string> = pet
    ? { weight: "体重", toilet: "如厕", petEvents: "活动明细" }
    : {
        events: "设备动态",
        ...(box ? { device: "如厕趋势" } : ({} as Record<string, string>)),
        history: "状态变化",
      };
  useEffect(() => {
    const id = setInterval(() => {
      if (!document.hidden) R((v) => v + 1);
    }, 180000);
    return () => clearInterval(id);
  }, []);
  return (
    <section className="reports recordPanel">
      {pet && (
        <>
          <h3>
            <PawPrint />
            今日数据
          </h3>
          <div className="dailyPair">
            <div>
              <Scale />
              平均体重<b>{weight?.Value ? weight.Value + " kg" : "暂无称重"}</b>
            </div>
            <div>
              <Clock3 />
              如厕
              <b>
                {visits?.Value == null ? "暂无记录" : visits.Value + " 次"}
                {!!visits?.Value && visits.Seconds != null
                  ? " · 平均 " + Math.round(visits.Seconds) + " 秒"
                  : ""}
              </b>
            </div>
          </div>
          {(wt.error || wc.error || wt.data?.Warning || wc.data?.Warning) && (
            <p className="warn">部分今日数据未更新，请刷新后查看。</p>
          )}
        </>
      )}
      <div className="recordTitle">
        <h3>
          {timeline ? <History /> : <ChartNoAxesColumn />}
          {pet ? "成长记录" : "活动记录"}
        </h3>
        <button aria-label="刷新记录" onClick={() => R(rev + 1)}>
          <RefreshCw />
        </button>
      </div>
      <Choice items={items} value={metric} set={M} label="统计指标" />
      {timeline ? (
        <Calendar date={date} set={D} />
      ) : (
        <Choice
          label="统计周期"
          items={{ day: "近 7 天", week: "近 8 周", month: "近 6 个月" }}
          value={period}
          set={P}
        />
      )}
      {error ? (
        <p role="alert" className="warn">
          {error}
        </p>
      ) : !data ? (
        <p role="status" className="caption">
          正在读取记录…
        </p>
      ) : (
        <>
          {data.Warning && <p className="warn">{data.Warning}</p>}
          {!data.Rows?.length ? (
            <Empty>{timeline ? "这一天还没有记录" : "这段时间暂无数据"}</Empty>
          ) : timeline ? (
            <Timeline rows={data.Rows} pet={pet} />
          ) : (
            <Chart
              key={metric + period}
              rows={data.Rows}
              weight={metric === "weight"}
              period={period}
            />
          )}
          <small className="sourceNote">
            {metric === "history"
              ? "本地采集，仅列出状态变化"
              : timeline
                ? "合并霍曼云端和本地记录，早期历史可能不完整"
                : "霍曼云端统计"}{" "}
            ·{" "}
            {new Date(data.At).toLocaleTimeString("zh-CN", {
              hour: "2-digit",
              minute: "2-digit",
            })}{" "}
            更新
          </small>
        </>
      )}
    </section>
  );
}
