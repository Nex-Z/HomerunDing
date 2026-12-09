import { createContext, useContext, useRef, useState } from "react";
import { ChevronRight, Droplets, CalendarDays, Check } from "lucide-react";
import { Button } from "./components/ui/button";

export type Care = {
  Key: string;
  Name: string;
  Last: string;
  Days: string;
  Interval: string;
  Recommended: string;
  MaxDays: number;
};
type Edit = Pick<Care, "Key" | "Last" | "Interval"> & {
  Days: number;
  Date: string;
};
export const CareContext = createContext<{
  busy: boolean;
  save: (action: string, care: Edit) => Promise<void>;
} | null>(null);
function today() {
  return new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10);
}
export function CareRow({ item, device }: { item: Care; device: string }) {
  const ctx = useContext(CareContext);
  const ref = useRef<HTMLDialogElement>(null);
  const [base, setBase] = useState(item),
    [days, setDays] = useState(item.Interval),
    [date, setDate] = useState(today),
    [step, setStep] = useState<"menu" | "edit" | "done" | "review">("menu"),
    [note, setNote] = useState(""),
    [error, setError] = useState("");
  const remaining = Number(item.Interval) - Number(item.Days);
  const status =
    !item.Days || !(Number(item.Interval) > 0) || !Number.isFinite(remaining)
      ? "暂无期限"
      : remaining < 0
        ? "已超 " + -remaining + " 天"
        : remaining === 0
          ? "今天到期"
          : "还剩 " + remaining + " 天";
  const stale =
    base.Last !== item.Last ||
    base.Interval !== item.Interval ||
    base.Key !== item.Key ||
    date !== today();
  const valid =
    /^[1-9]\d*$/.test(days) &&
    Number(days) <= base.MaxDays &&
    days !== base.Interval;
  const done = step === "done";
  const busy = !!ctx?.busy;
  async function submit() {
    if (!ctx || busy || stale || (!done && !valid)) return;
    try {
      await ctx.save(done ? "careDone" : "careDays", {
        Key: base.Key,
        Last: base.Last,
        Interval: base.Interval,
        Days: done ? 0 : Number(days),
        Date: done ? date : "",
      });
      setNote(
        done
          ? "云端已确认维护日期 " + date
          : "云端已确认每 " + days + " 天提醒，维护日期未变",
      );
      ref.current?.close();
    } catch (e) {
      setError(e instanceof Error ? e.message : "未确认结果，请先刷新核对");
    }
  }
  return (
    <>
      <button
        className="careLine"
        disabled={busy || !ctx || !item.MaxDays}
        onClick={() => {
          setBase(item);
          setDate(today());
          setDays(item.Interval);
          setStep("menu");
          setError("");
          setNote("");
          ref.current?.showModal();
        }}
      >
        <Droplets aria-hidden />
        <div>
          <b>{item.Name}</b>
          <small>
            <span>上次 {item.Last || "未知"}</span>
            <span>每 {item.Interval || "—"} 天</span>
          </small>
        </div>
        <span className={remaining <= 0 && item.Days ? "due" : ""}>
          {status}
        </span>
        {!!item.MaxDays && <ChevronRight aria-hidden />}
      </button>
      {note && <small role="status">{note}</small>}
      <dialog
        className="nightEditor careEditor"
        ref={ref}
        aria-label={base.Name}
        onCancel={(e) => {
          if (busy) e.preventDefault();
        }}
      >
        <div className="dialogHead">
          <span className="artwork mascot" />
          <div>
            <small>{device}</small>
            <h3>{base.Name}</h3>
          </div>
        </div>
        {step === "menu" ? (
          <>
            <div className="nightReview">
              <small>上次维护 · {base.Last}</small>
              <strong>已使用 {base.Days || "—"} 天</strong>
              <p>
                每 {base.Interval} 天提醒
                {Number(base.Recommended) > 0
                  ? " · 系统建议 " + base.Recommended + " 天"
                  : ""}
              </p>
            </div>
            <button className="careChoice" onClick={() => setStep("edit")}>
              <CalendarDays />
              调整提醒周期
              <ChevronRight />
            </button>
            <button
              className="careChoice"
              disabled={base.Last >= date}
              onClick={() => setStep("done")}
            >
              <Check />
              {base.Last >= date ? "今天已登记" : "登记今天已完成"}
              <ChevronRight />
            </button>
          </>
        ) : step === "edit" ? (
          <>
            <label className="careField">
              每隔多少天提醒
              <input
                type="number"
                inputMode="numeric"
                min={1}
                max={base.MaxDays}
                value={days}
                onChange={(e) => setDays(e.target.value)}
              />
            </label>
            <p>
              可选 1 至 {base.MaxDays} 天，当前为 {base.Interval} 天。
            </p>
            {Number(base.Recommended) > 0 && (
              <button
                className="carePreset"
                onClick={() => setDays(base.Recommended)}
              >
                使用建议周期 · {base.Recommended} 天
              </button>
            )}
          </>
        ) : (
          <div className="nightReview">
            <small>
              {done
                ? "上次维护 · " + base.Last
                : "当前每 " + base.Interval + " 天提醒"}
            </small>
            <strong>
              {done ? "登记为 " + date : "改为每 " + days + " 天提醒"}
            </strong>
            <p>
              {done
                ? "请在实际完成后登记。上次日期将被覆盖，无法在面板撤销。提醒周期保持 " +
                  base.Interval +
                  " 天。此操作不会启动设备。"
                : "只修改提醒周期，保留上次维护日期 " + base.Last + "。"}
            </p>
          </div>
        )}
        {(error || stale) && (
          <p role="alert">{error || "记录或日期已变化，请关闭后重新核对。"}</p>
        )}
        <div className="filters">
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => {
              if (step === "menu" || error || stale) ref.current?.close();
              else setStep(step === "review" ? "edit" : "menu");
            }}
          >
            {step === "menu" || error || stale ? "关闭" : "返回"}
          </Button>
          {step !== "menu" && (
            <Button
              disabled={busy || !!error || stale || (!done && !valid)}
              onClick={() =>
                step === "edit" ? setStep("review") : void submit()
              }
            >
              {busy
                ? "正在核对…"
                : done
                  ? "确认已完成"
                  : step === "edit"
                    ? "核对周期"
                    : "确认保存"}
            </Button>
          )}
        </div>
      </dialog>
    </>
  );
}
