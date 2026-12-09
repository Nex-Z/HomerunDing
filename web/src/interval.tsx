import { useRef, useState } from "react";
import { Check, ChevronRight } from "lucide-react";
import { Button } from "./components/ui/button";
type Setting = { Switch: boolean; time: number };
function describe(n: number) {
  return (
    n + " 分钟" + (n === 30 ? " · 默认模式" : n === 60 ? " · 软便模式" : "")
  );
}
export function IntervalEditor({
  value,
  busy,
  save,
}: {
  value: Setting;
  busy: boolean;
  save: (edit: {
    Previous: number;
    Minutes: number;
    Enabled: boolean;
  }) => Promise<void>;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const [base, setBase] = useState(value),
    [minutes, setMinutes] = useState(""),
    [review, setReview] = useState(false);
  const n = Number(minutes),
    stale = base.Switch !== value.Switch || base.time !== value.time;
  const valid = /^[1-9]\d?$/.test(minutes) && n <= 60;
  if (
    typeof value.Switch !== "boolean" ||
    !Number.isInteger(value.time) ||
    value.time < 1 ||
    value.time > 60
  )
    return null;
  return (
    <>
      <button
        className="nightLink intervalLink"
        disabled={busy}
        onClick={() => {
          setBase(value);
          setMinutes(String(value.time));
          setReview(false);
          ref.current?.showModal();
        }}
      >
        <span>
          清理间隔<small>{describe(value.time)}</small>
        </span>
        <ChevronRight aria-hidden />
      </button>
      <dialog
        className="nightEditor careEditor"
        aria-label="调整清理间隔"
        ref={ref}
      >
        <div className="dialogHead">
          <span className="artwork boxArt" />
          <div>
            <small>猫砂盆 · 自动清理</small>
            <h3>{review ? "核对清理间隔" : "调整清理间隔"}</h3>
          </div>
        </div>
        {review ? (
          <div className="nightReview">
            <small>当前 {describe(base.time)}</small>
            <strong>改为 {describe(n)}</strong>
          </div>
        ) : (
          <>
            <label className="careField">
              清理间隔（分钟）
              <input
                type="number"
                min={1}
                max={60}
                inputMode="numeric"
                value={minutes}
                onChange={(e) => setMinutes(e.target.value)}
              />
            </label>
            <div className="filters">
              {[30, 60].map((v) => (
                <Button
                  key={v}
                  variant="outline"
                  aria-pressed={v === n}
                  onClick={() => setMinutes(String(v))}
                >
                  {v === n && <Check aria-hidden />}
                  {v === 30 ? "默认 · 30" : "软便 · 60"}
                </Button>
              ))}
            </div>
          </>
        )}
        <p className="mt-4 leading-relaxed" role="status">
          {stale
            ? "设备设置已变化，请关闭后重新核对。"
            : !valid
              ? "请输入 1 至 60 的整数。"
              : "自动清理保持" +
                (base.Switch ? "开启" : "关闭") +
                "。" +
                (base.Switch
                  ? "调整间隔会影响后续自动清理，请确认猫咪已离开。"
                  : "重新开启后将使用这个间隔。")}
        </p>
        <div className="filters">
          <Button
            variant="outline"
            onClick={() =>
              review && !stale ? setReview(false) : ref.current?.close()
            }
          >
            {review && !stale ? "返回" : "取消"}
          </Button>
          <Button
            disabled={!valid || stale || n === base.time || busy}
            onClick={() => {
              if (!review) {
                setReview(true);
                return;
              }
              ref.current?.close();
              void save({
                Previous: base.time,
                Minutes: n,
                Enabled: base.Switch,
              });
            }}
          >
            {review ? "确认保存" : "核对间隔"}
          </Button>
        </div>
      </dialog>
    </>
  );
}
