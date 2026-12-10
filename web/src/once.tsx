import { requestID } from "./utils";
import { useState, useRef } from "react";
import { ChevronRight, Plus, Minus, Clock3, Trash2 } from "lucide-react";
import { Button } from "./components/ui/button";
import { request } from "./details";
import type { Device } from "./main";
type Jobs = NonNullable<Device["Settings"]["OneTime"]>;
type Job = Jobs["Rows"][number];
type Slot = Pick<Job, "Time" | "Enabled" | "Portions">;
const describe = (j: Slot) =>
  j.Time +
  (j.Portions ? " · " + j.Portions + " 份" : "") +
  " · " +
  (j.Enabled ? "开启" : "关闭");

export function OneTimePlans({
  value,
  clean,
  family,
  subject,
  editable,
}: {
  value?: Jobs;
  clean: boolean;
  family: string;
  subject: string;
  editable: boolean;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [before, setBefore] = useState<Job>(),
    [time, setTime] = useState(""),
    [portions, setPortions] = useState(1),
    [enabled, setEnabled] = useState(true),
    [review, setReview] = useState<"save" | "delete">(),
    [busy, B] = useState(false),
    [error, E] = useState(""),
    [notice, N] = useState(""),
    [uncertain, U] = useState(false);
  const rows = value?.Rows ?? [],
    count = rows.length + (value?.Unrecognized ?? 0),
    title = clean ? "单次清理" : "单次喂食";
  const known =
    !!value &&
    !value.Unrecognized &&
    rows.every((j) => !!j.ID) &&
    new Set(rows.map((j) => j.ID)).size === rows.length;
  const next = { Time: time, Portions: clean ? 0 : portions, Enabled: enabled };
  const stale =
    !known ||
    (!!before &&
      !rows.some(
        (j) =>
          j.ID === before.ID &&
          j.Date === before.Date &&
          describe(j) === describe(before),
      ));
  const invalid =
    !time ||
    (!clean && (portions < 1 || portions > 8)) ||
    (!!before && describe(next) === describe(before));
  function open(j?: Job) {
    setBefore(j);
    setTime(j?.Time ?? "");
    setPortions(j?.Portions ?? 1);
    setEnabled(j?.Enabled ?? true);
    setReview(undefined);
    E("");
    N("");
    U(false);
    dialog.current?.showModal();
  }
  async function run(kind: "save" | "delete") {
    if (busy || stale || uncertain || (kind === "save" && invalid)) return;
    const confirm = review === kind;
    B(true);
    E("");
    try {
      await request(confirm ? "action" : "check-action", {
        family,
        subject,
        action: "once",
        once: {
          Before: before,
          Next: kind === "delete" ? null : next,
          Delete: kind === "delete",
        },
        confirm,
        requestID: requestID(),
      });
      if (!confirm) {
        setReview(kind);
        return;
      }
      N(
        kind === "delete"
          ? "已核对，单次计划已删除"
          : "已回读单次安排 · " + describe(next),
      );
      dialog.current?.close();
    } catch (e) {
      E(e instanceof Error ? e.message : "无法核对计划");
      U(confirm);
    } finally {
      B(false);
    }
  }
  return (
    <>
      <details
        className="meals singlePlans"
        open={!value || count > 0 || !!notice}
      >
        <summary>
          {title}计划 · {!value ? "未同步" : count ? count + " 条" : "暂无"}
        </summary>
        {!value ? (
          <p role="status">未能读取单次计划，请刷新或在霍曼 App 核对。</p>
        ) : (
          <>
            {rows.map((job, i) => (
              <button
                className="onceRow"
                key={job.ID || i}
                disabled={!known || busy}
                onClick={() => open(job)}
              >
                <Clock3 aria-hidden />
                <span>
                  <b>
                    {job.Time}
                    {!clean && " · " + job.Portions + " 份"}
                  </b>
                  <small>{job.Date || "云端未提供执行日期"}</small>
                </span>
                <strong>{job.Enabled ? "开启" : "关闭"}</strong>
                {known && <ChevronRight aria-hidden />}
              </button>
            ))}
            {!known && (
              <p className="warn">有计划无法完整识别，请在霍曼 App 管理。</p>
            )}
            <p>
              {!count ? "当前没有单次安排。" : ""}
              单次计划按设备时间交给霍曼云执行，和周期计划分开保存。
            </p>
            {known && editable && (
              <Button
                variant="outline"
                className="addOnce"
                onClick={() => open()}
              >
                <Plus aria-hidden />
                新增{title}
              </Button>
            )}
            {notice && <p role="status">{notice}</p>}
          </>
        )}
      </details>
      <dialog
        ref={dialog}
        className="nightEditor careEditor onceEditor"
        aria-label={title}
        onCancel={(e) => {
          if (busy) e.preventDefault();
        }}
      >
        <div className="dialogHead">
          <span className={clean ? "artwork boxArt" : "artwork feedArt"} />
          <div>
            <small>
              {before ? "原安排 · " + describe(before) : "新建后即开启"}
            </small>
            <h3>
              {review === "delete"
                ? "删除"
                : review
                  ? "核对"
                  : before
                    ? "编辑"
                    : "新增"}
              {title}
            </h3>
          </div>
        </div>
        {review ? (
          <div className="nightReview">
            <strong>
              {review === "delete"
                ? "删除 " + describe(before!)
                : describe(next)}
            </strong>
            <p>
              {review === "delete"
                ? "删除后无法撤销。已经开始的任务可能继续执行。"
                : !enabled
                  ? "保存后关闭这一条单次安排。"
                  : "霍曼按设备时钟安排执行日期。提交后请核对云端日期和状态，日期不明时请查看官方 App。"}
            </p>
          </div>
        ) : (
          <>
            <div className="onceFields">
              <label>
                设备时间
                <input
                  type="time"
                  value={time}
                  disabled={busy}
                  onChange={(e) => {
                    setTime(e.target.value);
                    E("");
                  }}
                />
              </label>
              {!clean && (
                <div className="stepper">
                  <button
                    aria-label="减少一份"
                    disabled={busy || portions <= 1}
                    onClick={() => setPortions(portions - 1)}
                  >
                    <Minus />
                  </button>
                  <strong>{portions} 份</strong>
                  <button
                    aria-label="增加一份"
                    disabled={busy || portions >= 8}
                    onClick={() => setPortions(portions + 1)}
                  >
                    <Plus />
                  </button>
                </div>
              )}
              {before && (
                <label>
                  启用这次安排
                  <input
                    type="checkbox"
                    checked={enabled}
                    disabled={busy}
                    onChange={(e) => setEnabled(e.target.checked)}
                  />
                </label>
              )}
            </div>
            <p>
              只能指定时分，执行日期由霍曼安排。
              {clean
                ? "开启前请确认设备和宠物状态。"
                : "请留意同一天的其他餐次，避免重复投喂。"}
            </p>
            {before && (
              <Button
                variant="outline"
                className="deleteOnce"
                disabled={busy || stale}
                onClick={() => void run("delete")}
              >
                <Trash2 />
                删除这条安排
              </Button>
            )}
          </>
        )}
        {(error || stale) && (
          <p role="alert">
            {error || "安排已变化，请关闭后重新核对。"}
            {uncertain && " 请刷新并核对结果，避免重复提交。"}
          </p>
        )}
        <div className="filters">
          <Button
            variant="outline"
            disabled={busy}
            onClick={() =>
              review && !uncertain && !stale
                ? (setReview(undefined), E(""))
                : dialog.current?.close()
            }
          >
            {review && !uncertain && !stale ? "返回" : "取消"}
          </Button>
          <Button
            disabled={
              busy || stale || uncertain || (review !== "delete" && invalid)
            }
            onClick={() => void run(review ?? "save")}
          >
            {busy
              ? "正在核对…"
              : review === "delete"
                ? "确认删除"
                : review
                  ? "确认保存"
                  : "核对安排"}
          </Button>
        </div>
      </dialog>
    </>
  );
}
