import { useRef, useState } from "react";
import { ChevronRight, Minus, Plus } from "lucide-react";
import { Button } from "./components/ui/button";

export type WeightPreview = { name: string; grams: number }[];
export function ToleranceEditor({
  value,
  pets,
  busy,
  save,
}: {
  value: number;
  pets: WeightPreview;
  busy: boolean;
  save: (edit: { Previous: number; Grams: number }) => Promise<void>;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const [base, setBase] = useState(value),
    [grams, setGrams] = useState(value),
    [review, setReview] = useState(false),
    [error, setError] = useState(""),
    [saved, setSaved] = useState<number>();
  if (!Number.isInteger(value) || value < 0 || value > 500 || value % 5)
    return null;
  const stale = base !== value;
  const rows = pets
    .filter((p) => Number.isFinite(p.grams) && p.grams > 0)
    .map((p, _, all) => ({
      ...p,
      overlap: all.some(
        (q) => p !== q && Math.abs(q.grams - p.grams) <= 2 * grams,
      ),
    }));
  async function submit() {
    if (busy || error || stale || base === grams) return;
    if (!review) {
      setReview(true);
      return;
    }
    try {
      await save({ Previous: base, Grams: grams });
      setSaved(grams);
      ref.current?.close();
    } catch (e) {
      setError(e instanceof Error ? e.message : "未确认结果，请先刷新核对");
    }
  }
  return (
    <>
      <button
        className="sensorLine weightLink"
        disabled={busy}
        onClick={() => {
          setBase(value);
          setGrams(value);
          setError("");
          setSaved(undefined);
          setReview(false);
          ref.current?.showModal();
        }}
      >
        体重识别误差<span>±{value} 克</span>
        <ChevronRight aria-hidden />
      </button>
      {saved === value && <small role="status">已回读确认 · ±{saved} 克</small>}
      <dialog
        className="nightEditor careEditor sensorEditor weightEditor"
        aria-label="体重识别误差"
        ref={ref}
        onCancel={(e) => {
          if (busy) e.preventDefault();
        }}
      >
        <div className="dialogHead">
          <span className="artwork mascot" />
          <div>
            <small>当前 ±{base} 克</small>
            <h3>{review ? "核对识别范围" : "体重识别误差"}</h3>
          </div>
        </div>
        {review ? (
          <div className="nightReview">
            <strong>调整为 ±{grams} 克</strong>
            <p>保存会修改这台猫砂盆的识别范围。宠物档案体重保持不变。</p>
          </div>
        ) : (
          <>
            <div className="stepper">
              <button
                aria-label="减少 5 克"
                disabled={grams <= 0}
                onClick={() => setGrams(grams - 5)}
              >
                <Minus />
              </button>
              <strong>±{grams} 克</strong>
              <button
                aria-label="增加 5 克"
                disabled={grams >= 500}
                onClick={() => setGrams(grams + 5)}
              >
                <Plus />
              </button>
            </div>
            <input
              className="weightRange"
              type="range"
              min={0}
              max={500}
              step={5}
              value={grams}
              aria-label="允许误差"
              aria-valuetext={"正负 " + grams + " 克"}
              onChange={(e) => setGrams(+e.target.value)}
            />
            <div className="rangeEnds">
              <span>0 克</span>
              <span>500 克</span>
            </div>
          </>
        )}
        {rows.length > 0 && (
          <section className="weightPreview">
            <b>按档案体重估算</b>
            {rows.map((p, i) => (
              <div key={i}>
                <span>
                  {p.name}
                  {p.overlap && <small>重叠</small>}
                </span>
                <span>
                  {(Math.max(0, p.grams - grams) / 1000).toFixed(3)} –{" "}
                  {((p.grams + grams) / 1000).toFixed(3)} kg
                </span>
              </div>
            ))}
            <p>
              {rows.some((p) => p.overlap)
                ? "部分宠物的参考区间重叠，仅凭体重难以区分。"
                : ""}
              仅展示有档案体重的宠物，实际识别以霍曼记录为准。
            </p>
          </section>
        )}
        {(error || stale) && (
          <p role="alert">{error || "设置已更新，请关闭后重新核对。"}</p>
        )}
        <div className="filters">
          <Button
            variant="outline"
            disabled={busy}
            onClick={() =>
              review && !error && !stale
                ? setReview(false)
                : ref.current?.close()
            }
          >
            {review && !error && !stale ? "返回" : "取消"}
          </Button>
          <Button
            disabled={busy || stale || !!error || base === grams}
            onClick={() => void submit()}
          >
            {busy ? "正在核对…" : review ? "确认保存" : "核对范围"}
          </Button>
        </div>
      </dialog>
    </>
  );
}
