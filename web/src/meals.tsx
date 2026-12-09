import { useRef, useState } from "react";
import { Button } from "./components/ui/button";
import type { Device } from "./main";
import { request } from "./details";
type Meal = Device["Plan"][number];
const days = Array.from("一二三四五六日");
const repeat = (mask: number) =>
  !mask
    ? "请选择日期"
    : mask === 127
      ? "每天"
      : "周" + days.filter((_, i) => mask & (1 << i)).join("、");
const describe = (m: Meal) =>
  m.Time +
  " · " +
  (m.Portions ? m.Portions + " 份 · " : "") +
  repeat(m.Mask) +
  (m.Enabled ? "" : " · 已关闭");
function totals(rows: Meal[], clean: boolean) {
  const n = days.map((_, i) =>
    rows.reduce(
      (sum, m) =>
        sum + (m.Enabled && m.Mask & (1 << i) ? (clean ? 1 : m.Portions) : 0),
      0,
    ),
  );
  return n.every((x) => x === n[0]) ? (
    "每天 " + n[0] + (clean ? " 次" : " 份")
  ) : (
    <span className="weekTotals">
      {n.map((x, i) => (
        <span key={i}>
          周{days[i]}
          <strong>{x}</strong>
        </span>
      ))}
    </span>
  );
}
export function Schedule({
  d,
  family,
  clean,
}: {
  d: Device;
  family: string;
  clean: boolean;
}) {
  const [draft, set] = useState<Meal[]>(),
    [base, start] = useState<Meal[]>([]),
    [busy, B] = useState(false),
    [note, N] = useState("");
  const [expanded, X] = useState(0);
  const dialog = useRef<HTMLDialogElement>(null);
  const stale =
    JSON.stringify(base) !== JSON.stringify(d.Plan) || !d.PlanEditable;
  const invalid = draft?.some(
    (m, i) =>
      !m.Time ||
      !m.Mask ||
      draft.some(
        (other, j) =>
          i !== j && m.Time === other.Time && (m.Mask & other.Mask) !== 0,
      ),
  );
  function update(i: number, patch: Partial<Meal>) {
    set(draft?.map((m, j) => (i === j ? { ...m, ...patch } : m)));
  }
  async function save() {
    if (!draft || busy || invalid || stale) return;
    B(true);
    N("");
    dialog.current?.close();
    try {
      await request("action", {
        family,
        subject: d.Serial,
        action: clean ? "cleanPlan" : "plan",
        clear: clean && draft.length === 0,
        base,
        meals: draft,
        confirm: true,
        requestID: crypto.randomUUID(),
      });
      set(undefined);
      N("已保存，设备回读的周期计划与提交内容一致。");
    } catch (e) {
      N(e instanceof Error ? e.message : "结果未知，请核对设备后再操作。");
    } finally {
      B(false);
    }
  }
  return (
    <details className="meals" open>
      <summary>
        {clean ? "定时清理计划" : "周期喂食计划"} · {d.Plan.length} 条
      </summary>
      {!draft ? (
        <>
          {clean && !d.Plan.length && (
            <div className="cleanIntro">
              <span className="artwork boxArt" aria-hidden />
              <div>
                <strong>按固定时间清理</strong>
                <p>
                  可以按星期安排，最多设置 8
                  条。这里的计划独立于猫咪离开后的自动清理。
                </p>
              </div>
            </div>
          )}
          <div className="planTools">
            <b>
              {clean && !d.Plan.length
                ? "尚未设置定时清理"
                : totals(d.Plan, clean)}
            </b>{" "}
            {d.PlanEditable && (
              <Button
                variant="outline"
                onClick={() => {
                  X(0);
                  start(d.Plan);
                  set(
                    clean && !d.Plan.length
                      ? [{ Time: "", Portions: 0, Mask: 127, Enabled: false }]
                      : d.Plan,
                  );
                  N("");
                }}
              >
                {clean && !d.Plan.length ? "创建计划" : "编辑计划"}
              </Button>
            )}
          </div>{" "}
          {d.Plan.map((m, i) => (
            <div className="detailLine" key={i}>
              <b>{m.Time}</b>
              {!clean && <span>{m.Portions} 份</span>}
              <small>
                {repeat(m.Mask)}{" "}
                <em className={m.Enabled ? "on" : ""}>
                  {m.Enabled ? "开启" : "关闭"}
                </em>
              </small>
            </div>
          ))}
        </>
      ) : (
        <>
          <p>
            按设备当地时间重复执行。
            {clean && "新增时默认关闭，开启后才会执行。"}单次
            {clean ? "清理" : "喂食"}计划请在霍曼 App 管理。
          </p>
          <fieldset disabled={busy}>
            {draft.map((m, i) => (
              <div key={i} className="mealRow">
                <button
                  className="slotTitle"
                  aria-expanded={expanded === i}
                  onClick={() => X(expanded === i ? -1 : i)}
                >
                  <b>
                    {m.Time || "选择时间"}
                    {!clean && " · " + m.Portions + " 份"}
                  </b>
                  <span>
                    {repeat(m.Mask)} · {m.Enabled ? "开启" : "关闭"}
                  </span>
                </button>
                <div hidden={expanded !== i}>
                  <div
                    className={clean ? "mealInputs cleanInputs" : "mealInputs"}
                  >
                    <input
                      aria-label={
                        "第" + (i + 1) + (clean ? "条清理时间" : "餐时间")
                      }
                      type="time"
                      value={m.Time}
                      onChange={(e) => update(i, { Time: e.target.value })}
                    />
                    {!clean && (
                      <select
                        aria-label={"第" + (i + 1) + "餐份数"}
                        value={m.Portions}
                        onChange={(e) =>
                          update(i, { Portions: +e.target.value })
                        }
                      >
                        {Array.from({ length: 8 }, (_, j) => (
                          <option value={j + 1} key={j}>
                            {j + 1} 份
                          </option>
                        ))}
                      </select>
                    )}
                    <button
                      aria-pressed={m.Enabled}
                      onClick={() => update(i, { Enabled: !m.Enabled })}
                    >
                      {m.Enabled ? "开启" : "关闭"}
                    </button>
                    <button
                      disabled={!clean && draft.length === 1}
                      onClick={() => set(draft.filter((_, j) => j !== i))}
                    >
                      移除
                    </button>
                  </div>
                  <div
                    className="weekDays"
                    role="group"
                    aria-label={
                      "第" + (i + 1) + (clean ? "条清理重复日期" : "餐重复日期")
                    }
                  >
                    {days.map((day, j) => (
                      <button
                        key={day}
                        aria-label={"周" + day}
                        aria-pressed={!!(m.Mask & (1 << j))}
                        onClick={() => update(i, { Mask: m.Mask ^ (1 << j) })}
                      >
                        {day}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            ))}
            <div className="filters">
              <Button
                variant="outline"
                disabled={draft.length >= (clean ? 8 : 16)}
                onClick={() => {
                  X(draft.length);
                  set([
                    ...draft,
                    {
                      Time: "",
                      Portions: clean ? 0 : 1,
                      Mask: 127,
                      Enabled: !clean,
                    },
                  ]);
                }}
              >
                {clean ? "添加清理时间" : "添加餐次"}
              </Button>
              <Button
                variant="ghost"
                disabled={!draft.length}
                onClick={() =>
                  set(
                    draft.map((m) => ({
                      ...m,
                      Enabled: !draft.every((x) => x.Enabled),
                    })),
                  )
                }
              >
                {draft.length > 0 && draft.every((m) => m.Enabled)
                  ? "全部关闭"
                  : "全部开启"}
              </Button>
            </div>
            <p>{totals(draft, clean)}</p>
            {invalid && (
              <p className="warn">
                请填写时间，至少选择一天，避免同一天重复时间。
              </p>
            )}
            {stale && (
              <p className="warn">设备计划已变化，请取消并重新编辑。</p>
            )}
            <div className="filters">
              <Button
                disabled={
                  invalid ||
                  stale ||
                  JSON.stringify(base) === JSON.stringify(draft)
                }
                onClick={() => dialog.current?.showModal()}
              >
                核对修改
              </Button>
              <Button
                variant="ghost"
                onClick={() => {
                  set(undefined);
                  N("");
                }}
              >
                取消编辑
              </Button>
            </div>
          </fieldset>
          <dialog ref={dialog} aria-label="核对周期计划">
            <div className="dialogHead">
              <span className={clean ? "artwork boxArt" : "artwork feedArt"} />
              <div>
                <small>{d.Name}</small>
                <h3>核对周期计划</h3>
              </div>
            </div>
            {base
              .filter((m) => !draft.some((x) => describe(x) === describe(m)))
              .map((m, i) => (
                <p key={"old" + i} className="removed">
                  移除 · {describe(m)}
                </p>
              ))}
            {draft
              .filter((m) => !base.some((x) => describe(x) === describe(m)))
              .map((m, i) => (
                <p key={"new" + i} className="added">
                  写入 · {describe(m)}
                </p>
              ))}
            <div className="planTotal">
              调整后每天的{clean ? "次数" : "份数"} {totals(draft, clean)}
            </div>
            {!draft.some((m) => m.Enabled) && (
              <p className="warn">
                {clean
                  ? draft.length
                    ? "全部定时清理将暂停，自动清理设置不变。"
                    : "将删除全部周期清理计划，自动清理设置不变。"
                  : "所有周期喂食都将停止。"}
              </p>
            )}
            <p>
              保存会直接修改设备。
              {clean
                ? "请核对时间和重复日期，并确认猫咪已离开。"
                : "请核对时间、份数和重复日期。"}
            </p>
            <div className="filters">
              <Button variant="outline" onClick={() => dialog.current?.close()}>
                返回修改
              </Button>
              <Button disabled={busy || stale || invalid} onClick={save}>
                {clean && !draft.length
                  ? "确认删除全部周期计划"
                  : "确认保存到设备"}
              </Button>
            </div>
          </dialog>
        </>
      )}
      {note && <p role="status">{note}</p>}
    </details>
  );
}
export function OneTimePlans({
  value,
  clean,
}: {
  value: Device["Settings"]["OneTime"];
  clean: boolean;
}) {
  const count = value ? value.Rows.length + value.Unrecognized : 0;
  return (
    <details className="meals singlePlans" open={!value || count > 0}>
      <summary>
        单次{clean ? "清理" : "喂食"}计划 ·{" "}
        {!value ? "未同步" : count ? count + " 条" : "暂无"}
      </summary>
      {!value ? (
        <p role="status">未能读取单次计划，请刷新或在霍曼 App 核对。</p>
      ) : (
        <>
          {value.Rows.map((job, i) => (
            <div className="detailLine" key={i}>
              <b>{job.Time}</b>
              <span>{job.Date || "日期待核对"}</span>
              {!clean && <span>{job.Portions} 份</span>}
              <small>
                <em className={job.Enabled ? "on" : ""}>
                  {job.Enabled ? "开启" : "关闭"}
                </em>
              </small>
            </div>
          ))}
          {value.Unrecognized > 0 && (
            <p className="warn">
              另有 {value.Unrecognized} 条无法完整解析，请在霍曼 App 核对。
            </p>
          )}
          <p>
            {!count ? "当前没有单次安排。" : ""}单次计划由霍曼 App
            管理，修改周期计划会保留这些安排。
          </p>
        </>
      )}
    </details>
  );
}
