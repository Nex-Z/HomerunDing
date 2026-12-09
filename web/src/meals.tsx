import { useRef, useState } from "react";
import { Button } from "./components/ui/button";
import type { Device } from "./main";
import { request } from "./details";
type Meal = Device["Plan"][number];
const days = Array.from("一二三四五六日");
const repeat = (mask: number) =>
  mask === 127
    ? "每天"
    : "周" + days.filter((_, i) => mask & (1 << i)).join("、");
const describe = (m: Meal) =>
  m.Time +
  " · " +
  m.Portions +
  " 份 · " +
  repeat(m.Mask) +
  (m.Enabled ? "" : " · 已关闭");
function totals(rows: Meal[]) {
  const n = days.map((_, i) =>
    rows.reduce(
      (sum, m) => sum + (m.Enabled && m.Mask & (1 << i) ? m.Portions : 0),
      0,
    ),
  );
  return n.every((x) => x === n[0]) ? (
    "每天 " + n[0] + " 份"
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
export function Meals({ d, family }: { d: Device; family: string }) {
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
        action: "plan",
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
      <summary>周期喂食计划 · {d.Plan.length} 条</summary>
      {!draft ? (
        <>
          <div className="planTools">
            <b>{totals(d.Plan)}</b>{" "}
            {d.PlanEditable && (
              <Button
                variant="outline"
                onClick={() => {
                  X(0);
                  start(d.Plan);
                  set(d.Plan);
                  N("");
                }}
              >
                编辑计划
              </Button>
            )}
          </div>{" "}
          {d.Plan.map((m, i) => (
            <div className="detailLine" key={i}>
              <b>{m.Time}</b>
              <span>{m.Portions} 份</span>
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
          <p>按设备当地时间重复执行。单次喂食计划请在霍曼 App 管理。</p>
          <fieldset disabled={busy}>
            {draft.map((m, i) => (
              <div key={i} className="mealRow">
                <button
                  className="slotTitle"
                  aria-expanded={expanded === i}
                  onClick={() => X(expanded === i ? -1 : i)}
                >
                  <b>
                    {m.Time || "选择时间"} · {m.Portions} 份
                  </b>
                  <span>
                    {repeat(m.Mask)} · {m.Enabled ? "开启" : "关闭"}
                  </span>
                </button>
                <div hidden={expanded !== i}>
                  <div className="mealInputs">
                    <input
                      aria-label={"第" + (i + 1) + "餐时间"}
                      type="time"
                      value={m.Time}
                      onChange={(e) => update(i, { Time: e.target.value })}
                    />
                    <select
                      aria-label={"第" + (i + 1) + "餐份数"}
                      value={m.Portions}
                      onChange={(e) => update(i, { Portions: +e.target.value })}
                    >
                      {Array.from({ length: 8 }, (_, j) => (
                        <option value={j + 1} key={j}>
                          {j + 1} 份
                        </option>
                      ))}
                    </select>
                    <button
                      aria-pressed={m.Enabled}
                      onClick={() => update(i, { Enabled: !m.Enabled })}
                    >
                      {m.Enabled ? "开启" : "关闭"}
                    </button>
                    <button
                      disabled={draft.length === 1}
                      onClick={() => set(draft.filter((_, j) => j !== i))}
                    >
                      移除
                    </button>
                  </div>
                  <div
                    className="weekDays"
                    role="group"
                    aria-label={"第" + (i + 1) + "餐重复日期"}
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
                disabled={draft.length >= 16}
                onClick={() => {
                  X(draft.length);
                  set([
                    ...draft,
                    { Time: "", Portions: 1, Mask: 127, Enabled: true },
                  ]);
                }}
              >
                添加餐次
              </Button>
              <Button
                variant="ghost"
                onClick={() =>
                  set(
                    draft.map((m) => ({
                      ...m,
                      Enabled: !draft.every((x) => x.Enabled),
                    })),
                  )
                }
              >
                {draft.every((m) => m.Enabled) ? "全部关闭" : "全部开启"}
              </Button>
            </div>
            <p>{totals(draft)}</p>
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
              <span className="artwork feedArt" />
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
            <div className="planTotal">调整后每天的份数 {totals(draft)}</div>
            {!draft.some((m) => m.Enabled) && (
              <p className="warn">所有周期喂食都将停止。</p>
            )}
            <p>保存会直接修改设备。请核对时间、份数和重复日期。</p>
            <div className="filters">
              <Button variant="outline" onClick={() => dialog.current?.close()}>
                返回修改
              </Button>
              <Button disabled={busy || stale || invalid} onClick={save}>
                确认保存到设备
              </Button>
            </div>
          </dialog>
        </>
      )}
      {note && <p role="status">{note}</p>}
    </details>
  );
}
