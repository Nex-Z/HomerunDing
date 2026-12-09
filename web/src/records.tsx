import { useEffect, useRef, useState } from "react";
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
  ChevronDown,
} from "lucide-react";
import { request } from "./details";
type Row = {
  Serial?: string;
  Changes?: Reading[];
  Readings?: Reading[];
  Time: string;
  Title: string;
  Pets?: string[];
  Label: string;
  Value: number | null;
  Seconds?: number | null;
};
type Reading = { Name: string; Value: string };

function Readings({ items }: { items: Reading[] }) {
  return (
    <dl className="observedValues">
      {items.map((r) => (
        <div
          key={r.Name}
          className={
            ["设备提醒", "读取提示"].includes(r.Name)
              ? "readingNote"
              : undefined
          }
        >
          <dt>{r.Name}</dt>
          <dd>{r.Value}</dd>
        </div>
      ))}
    </dl>
  );
}
type Report = {
  At: string;
  Rows: Row[];
  Warning: string;
  RecordedDays?: string[];
};
type Target = { family: string; subject: string };
const localDay = (at: Date) =>
  new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Shanghai" }).format(at);
const today = () => localDay(new Date());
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
function Calendar({
  date,
  set,
  recorded = [],
}: {
  date: string;
  set: (s: string) => void;
  recorded?: string[];
}) {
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
            aria-description={recorded.includes(d) ? "本地已有记录" : undefined}
            className={recorded.includes(d) ? "recordedDay" : undefined}
            aria-pressed={d === date}
            onClick={() => set(d)}
          >
            <span>{"日一二三四五六"[new Date(d).getUTCDay()]}</span>
            <b>{Number(d.slice(-2))}</b>
          </button>
        ))}
      </div>
      {recorded.some((d) => d <= end && d >= shift(end, -6)) && (
        <small className="dayKey">圆点表示本地已有记录。</small>
      )}
    </>
  );
}
const feedLabels = ["出粮成功", "部分出粮", "出粮失败", "待核对"];
// Older saved reports contain the normalized title only. Never group messages
// into meals by timestamp: different results can share even the same second.
function feedGroup(row: Row) {
  if (row.Title.startsWith("计划出粮成功 · ")) return 0;
  if (row.Title.startsWith("部分出粮 · ")) return 1;
  if (row.Title.startsWith("计划出粮失败 · ")) return 2;
  return row.Title === "计划出粮 · 结果待核对" ? 3 : -1;
}
function visitGroup(row: Row) {
  if (!row.Title.startsWith("如厕")) return -1;
  const n = row.Pets?.length ?? 0;
  return n === 0 ? 2 : n === 1 ? 0 : 1;
}
function DeviceActivity({ rows }: { rows: Row[] }) {
  const [filter, setFilter] = useState<number | null>(null);
  const feeding = rows.some((r) => feedGroup(r) >= 0);
  const group = feeding ? feedGroup : visitGroup;
  const labels = feeding ? feedLabels : ["单只关联", "多只关联", "未识别"];
  const counts = labels.map(() => 0);
  let total = 0;
  for (const row of rows) {
    const k = group(row);
    if (k >= 0) {
      counts[k]++;
      total++;
    }
  }
  if (!total) return <Timeline rows={rows} pet={false} />;
  const shown =
    filter === null ? rows : rows.filter((r) => group(r) === filter);
  const groups = labels
    .map((_, i) => i)
    .filter((i) => i < 3 || counts[i] || filter === i);
  return (
    <>
      <section
        className="visitSummary"
        aria-label={feeding ? "计划出粮记录" : "如厕归属"}
      >
        <div className="visitHeading">
          <strong>
            {feeding
              ? total + " 条计划出粮记录"
              : "记录中有 " + total + " 次如厕"}
          </strong>
          <button
            type="button"
            aria-pressed={filter === null}
            onClick={() => setFilter(null)}
          >
            全部动态
          </button>
        </div>
        <div
          className={
            groups.length === 4 ? "visitGroups fourGroups" : "visitGroups"
          }
        >
          {groups.map((k) => (
            <button
              key={k}
              type="button"
              disabled={!counts[k] && filter !== k}
              aria-pressed={filter === k}
              onClick={() => setFilter(filter === k ? null : k)}
            >
              <span>{labels[k]}</span>
              <strong>
                {counts[k]} {feeding ? "条" : "次"}
              </strong>
            </button>
          ))}
        </div>
        <small>
          {feeding
            ? "同一餐可能多次上报。这里按记录条数筛选，不能直接相加计算餐数或出粮份数。"
            : counts[1]
              ? "多只关联表示无法确定是哪一只。同一条设备记录只计一次。"
              : "按设备记录统计，点选分类可筛选如厕明细。"}
        </small>
      </section>
      {shown.length ? (
        <Timeline rows={shown} pet={false} />
      ) : (
        <Empty>这类记录已更新，可返回全部动态。</Empty>
      )}
    </>
  );
}

function Timeline({ rows, pet }: { rows: Row[]; pet: boolean }) {
  return (
    <ol className="timeline">
      {rows.map((x, i) => {
        if (x.Readings)
          return (
            <li key={x.Time + i}>
              <time className="observedAt" title={x.Time}>
                {x.Time.slice(11, 19)}
              </time>
              <span className="eventIcon">
                <History />
              </span>
              <div className="observation">
                <b>{x.Title}</b>
                {!!x.Changes?.length && <Readings items={x.Changes} />}
                <details>
                  <summary>
                    当时的读数
                    <ChevronDown size={16} />
                  </summary>
                  <Readings items={x.Readings} />
                </details>
              </div>
            </li>
          );
        const shared = (x.Pets?.length ?? 0) > 1,
          toilet = x.Title.startsWith("如厕"),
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
            <time className={feed ? "observedAt" : undefined} title={x.Time}>
              {x.Time.slice(11, feed ? 19 : 16) || x.Time}
            </time>
            <span className="eventIcon">
              <Icon />
            </span>
            <div>
              <b>
                {toilet
                  ? shared
                    ? "如厕 · 多只关联"
                    : pet
                      ? "如厕"
                      : (x.Pets?.join("、") || "未识别宠物") + " · 如厕"
                  : feed
                    ? x.Title.split(" · ")[0]
                    : x.Title || "设备动态"}
              </b>
              {toilet && shared && (
                <small className="sharedVisit">
                  关联档案 · {x.Pets?.join("、")}
                </small>
              )}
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
  rows: input,
  weight,
  period,
  at,
  openDay,
}: {
  rows: Row[];
  weight: boolean;
  period: string;
  at: string;
  openDay: (date: string) => void;
}) {
  const [selected, select] = useState("");
  const source = weight
    ? input.map((r) => (r.Value === 0 ? { ...r, Value: null } : r))
    : input;
  const day = period === "day";
  const end = localDay(new Date(at));
  // Keep gaps visible and anchor cached reports to the day they were fetched.
  const calendar = Array.from({ length: 7 }, (_, i) => shift(end, -i));
  const rows: Pick<Row, "Label" | "Value" | "Seconds">[] =
    day && source.every((r) => calendar.includes(r.Label))
      ? calendar.map(
          (Label) =>
            source.find((r) => r.Label === Label) ?? { Label, Value: null },
        )
      : source;
  const ordered = [...rows].reverse(),
    pick =
      rows.find((r) => r.Label === selected) ??
      rows.find((r) => r.Value != null) ??
      rows[0];
  const unit = weight ? " kg" : " 次",
    peak = Math.max(0.001, ...rows.map((r) => r.Value ?? 0));
  const label = (r: Pick<Row, "Label">) =>
    period === "week" ? "第" + r.Label + "周" : r.Label;
  const previous = rows
    .slice(rows.indexOf(pick) + 1)
    .find((r) => r.Value != null);
  const delta =
    weight && pick.Value != null && previous?.Value != null
      ? Math.round(pick.Value * 1000) - Math.round(previous.Value * 1000)
      : null;
  const total = rows.reduce((n, r) => n + (r.Value || 0), 0);
  return (
    <div className="chart">
      <div className="chartRead" aria-live="polite" aria-atomic="true">
        <span>{label(pick)}</span>
        <b>{pick.Value == null ? "暂无数据" : pick.Value + unit}</b>
        {delta != null && previous && (
          <span className="weightDelta">
            较 {label(previous)}{" "}
            {delta === 0
              ? "持平"
              : (delta > 0 ? "增加 " : "减少 ") + Math.abs(delta) + " 克"}
          </span>
        )}
        {!weight && pick.Seconds != null && !!pick.Value && (
          <span>平均 {Math.round(pick.Seconds)} 秒</span>
        )}
      </div>
      <div className="columns trend">
        {ordered.map((r) => {
          const h = (100 * (r.Value || 0)) / peak;
          return (
            <button
              key={r.Label}
              aria-label={
                label(r) + " " + (r.Value == null ? "暂无数据" : r.Value + unit)
              }
              aria-pressed={r === pick}
              onClick={() => select(r.Label)}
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
        {weight
          ? "平均体重 · 与上一次有记录的时段比较"
          : "合计 " + total + " 次"}
        {rows.some((r) => r.Value == null) && " · 横线表示暂无数据"}
      </p>
      {day && /^\d{4}-\d{2}-\d{2}$/.test(pick.Label) && (
        <button className="trendDay" onClick={() => openDay(pick.Label)}>
          <CalendarDays size={18} aria-hidden />
          查看 {pick.Label.slice(5).replace("-", "/")} 明细
          <ChevronRight size={17} aria-hidden />
        </button>
      )}
    </div>
  );
}
function useReport(
  target: Target,
  metric: string,
  period: string,
  rev: number,
  linked = 0,
) {
  const key = JSON.stringify([target.family, target.subject, metric, period]);
  type State = {
    key?: string;
    data?: Report;
    error?: string;
    pending?: boolean;
  };
  const [state, S] = useState<State>({});
  useEffect(() => {
    if (!metric) return;
    const controller = new AbortController(),
      signal = controller.signal;
    const query = {
      family: target.family,
      subject: target.subject,
      metric,
      period,
    };
    let fresh = false;
    S((old) => ({
      key,
      data: old.key === key ? old.data : undefined,
      pending: true,
    }));
    if (metric !== "history") {
      request<Report | null>("report-cache", query, signal)
        .then((data) => {
          if (signal.aborted || fresh || !data) return;
          S((old) => (old.key !== key || old.data ? old : { ...old, data }));
        })
        .catch(() => {}); // Optional preview. The main request reports failures.
    }
    request<Report>("report", query, signal)
      .then((data) => {
        if (signal.aborted) return;
        fresh = true;
        S({ key, data });
      })
      .catch((e) => {
        if (!signal.aborted)
          S((old) => ({
            key,
            data: old.key === key ? old.data : undefined,
            error: e.message,
          }));
      });
    return () => controller.abort();
  }, [target.family, target.subject, metric, period, rev]);
  // Device detail may add associations. Re-read only the matching saved pet report.
  const at = state.key === key && !state.pending ? state.data?.At : undefined;
  useEffect(() => {
    if (metric !== "petEvents" || !linked || !at) return;
    const controller = new AbortController();
    request<Report | null>(
      "report-cache",
      { ...target, metric, period },
      controller.signal,
    )
      .then((copy) => {
        if (
          controller.signal.aborted ||
          !copy ||
          Date.parse(copy.At) !== Date.parse(at)
        )
          return;
        S((old) =>
          old.key === key && old.data?.At === at
            ? { ...old, data: { ...old.data, Rows: copy.Rows } }
            : old,
        );
      })
      .catch(() => {});
    return () => controller.abort();
  }, [key, at, linked]);
  return state.key === key ? state : ({} as typeof state);
}
type SourceDevice = { Serial: string; Name: string; Room?: string };
function SameDayDevice({
  family,
  device,
  date,
  rev,
  onSaved,
}: {
  family: string;
  device: SourceDevice;
  date: string;
  rev: number;
  onSaved: React.Dispatch<React.SetStateAction<number>>;
}) {
  const [open, setOpen] = useState(false);
  const { data, error, pending } = useReport(
    { family, subject: device.Serial },
    open ? "events" : "",
    date,
    rev,
  );
  const saved =
    data && !pending && !error && !data.Warning ? data.At : undefined;
  useEffect(() => {
    if (saved) onSaved((n) => n + 1);
  }, [saved, onSaved]);
  return (
    <div className="sameDay">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <History size={19} />
        <span>
          <strong>{device.Name || "关联设备"}</strong>
          <small>
            {device.Room ? device.Room + " · " : ""}查看同日设备动态
          </small>
        </span>
        <ChevronDown size={18} />
      </button>
      {open && (
        <div className="sameDayBody">
          <p
            className={error || data?.Warning ? "warn" : "caption"}
            role="status"
          >
            {error ||
              data?.Warning ||
              (pending || !data
                ? "正在读取设备记录…"
                : "以下是这台设备当天的全部动态，包含其他宠物。")}
            {data &&
              " · " +
                new Date(data.At).toLocaleString("zh-CN", {
                  month: "numeric",
                  day: "numeric",
                  hour: "2-digit",
                  minute: "2-digit",
                  timeZone: "Asia/Shanghai",
                })}
          </p>
          {data &&
            (data.Rows?.length ? (
              <DeviceActivity rows={data.Rows} />
            ) : (
              <Empty>这台设备当天暂无记录</Empty>
            ))}
        </div>
      )}
    </div>
  );
}
export function Reports({
  family,
  subject,
  pet = false,
  box = false,
  devices = [],
  initial: _initial,
}: {
  devices?: SourceDevice[];
  pet?: boolean;
  box?: boolean;
  initial?: boolean;
} & Target) {
  const [metric, M] = useState(pet ? "weight" : "events"),
    [selectedDay, selectDay] = useState<string | null>(null),
    [period, P] = useState("day"),
    [rev, R] = useState(0),
    [linked, L] = useState(0);
  const date = selectedDay ?? today();
  const chooseDay = (day: string) => selectDay(day === today() ? null : day);
  const timeline = ["events", "history", "petEvents"].includes(metric),
    target = { family, subject };
  const panel = useRef<HTMLElement>(null),
    fromChart = useRef(false);
  useEffect(() => {
    if (!timeline || !fromChart.current) return;
    fromChart.current = false;
    const day = panel.current?.querySelector<HTMLButtonElement>(
      '.dayStrip button[aria-pressed="true"]',
    );
    day?.focus({ preventScroll: true });
    day?.scrollIntoView({ block: "center" });
  }, [timeline]);
  const wt = useReport(target, pet ? "weight" : "", "day", rev),
    wc = useReport(target, pet ? "toilet" : "", "day", rev);
  const reuse = pet && !timeline && period === "day";
  const other = useReport(
    target,
    reuse ? "" : metric,
    timeline ? date : period,
    rev,
    linked,
  );
  const { data, error, pending } = reuse
    ? metric === "weight"
      ? wt
      : wc
    : other;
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
    let day = today(),
      due = Date.now() + 180000;
    let timer: number;
    function schedule() {
      window.clearTimeout(timer);
      if (document.hidden) return;
      const now = today();
      if (now !== day || Date.now() >= due) {
        day = now;
        due = Date.now() + 180000;
        R((v) => v + 1);
      }
      const midnight = Date.parse(shift(now, 1) + "T00:00:00+08:00");
      timer = window.setTimeout(
        schedule,
        Math.max(100, Math.min(due, midnight + 50) - Date.now()),
      );
    }
    schedule();
    document.addEventListener("visibilitychange", schedule);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", schedule);
    };
  }, []);
  return (
    <section ref={panel} className="reports recordPanel">
      {pet && (
        <>
          <h3>
            <PawPrint />
            今日数据
          </h3>
          <div className="dailyPair">
            <div>
              <Scale />
              平均体重
              <b>
                {weight?.Value
                  ? weight.Value + " kg"
                  : !wt.data
                    ? wt.error
                      ? "读取失败"
                      : "读取中…"
                    : "暂无称重"}
              </b>
            </div>
            <div>
              <Clock3 />
              如厕
              <b>
                {visits?.Value == null
                  ? !wc.data
                    ? wc.error
                      ? "读取失败"
                      : "读取中…"
                    : "暂无记录"
                  : visits.Value + " 次"}
                {!!visits?.Value && visits.Seconds != null
                  ? " · 平均 " + Math.round(visits.Seconds) + " 秒"
                  : ""}
              </b>
            </div>
          </div>
          {(wt.pending || wc.pending) && (
            <p className="caption" role="status">
              正在更新今日数据
            </p>
          )}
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
        <Calendar date={date} set={chooseDay} recorded={data?.RecordedDays} />
      ) : (
        <Choice
          label="统计周期"
          items={{ day: "近 7 天", week: "近 8 周", month: "近 6 个月" }}
          value={period}
          set={P}
        />
      )}
      {error && !data ? (
        <p role="alert" className="warn">
          {error}
        </p>
      ) : !data ? (
        <p role="status" className="caption">
          正在读取记录…
        </p>
      ) : (
        <>
          {(pending || error || data.Warning) && (
            <p role="status" className={pending ? "caption" : "warn"}>
              {pending
                ? metric === "history"
                  ? "正在更新本地记录"
                  : "正在同步，先显示已保存的记录"
                : error
                  ? "刷新失败，保留上次记录"
                  : data.Warning}{" "}
              ·{" "}
              {new Date(data.At).toLocaleString("zh-CN", {
                month: "numeric",
                day: "numeric",
                hour: "2-digit",
                minute: "2-digit",
                timeZone: "Asia/Shanghai",
              })}
            </p>
          )}
          {!data.Rows?.length ? (
            <Empty>{timeline ? "这一天还没有记录" : "这段时间暂无数据"}</Empty>
          ) : metric === "events" ? (
            <DeviceActivity
              key={family + ":" + subject + ":" + date}
              rows={data.Rows}
            />
          ) : timeline ? (
            <Timeline rows={data.Rows} pet={pet} />
          ) : (
            <Chart
              key={metric + period}
              rows={data.Rows}
              at={data.At}
              openDay={(day) => {
                fromChart.current = true;
                chooseDay(day);
                M(pet ? "petEvents" : "events");
              }}
              weight={metric === "weight"}
              period={period}
            />
          )}
          {metric === "petEvents" &&
            devices
              .filter(
                (d) =>
                  d.Serial && data.Rows?.some((row) => row.Serial === d.Serial),
              )
              .map((d) => (
                <SameDayDevice
                  key={date + d.Serial}
                  family={family}
                  device={d}
                  date={date}
                  rev={rev}
                  onSaved={L}
                />
              ))}
          <small className="sourceNote">
            {metric === "history"
              ? "按面板观测时间展示。未记录表示该次没有读数。查询时间"
              : timeline
                ? pet && data.Rows?.some((row) => (row.Pets?.length ?? 0) > 1)
                  ? "多只关联的记录无法确定是哪一只宠物。"
                  : "合并霍曼云端和本地记录，早期历史可能不完整"
                : pet
                  ? "霍曼按宠物统计。同一次如厕可能关联多只宠物，请勿相加作为全家总数。"
                  : "霍曼云端统计"}{" "}
            ·{" "}
            {new Date(data.At).toLocaleString("zh-CN", {
              month: "numeric",
              day: "numeric",
              timeZone: "Asia/Shanghai",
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
