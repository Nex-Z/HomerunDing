import { useRef, useState } from "react";
import { Check, ChevronRight } from "lucide-react";
import { Button } from "./components/ui/button";
export type Sensor = {
  Key: string;
  Name: string;
  Hint: string;
  Current: string;
  Options: { Value: string; Label: string }[];
};
export function SensorRow({
  item,
  busy,
  save,
}: {
  item: Sensor;
  busy: boolean;
  save: (edit: {
    Key: string;
    Previous: string;
    Value: string;
  }) => Promise<void>;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const [base, setBase] = useState(item.Current),
    [choice, setChoice] = useState(base),
    [review, setReview] = useState(false),
    [message, setMessage] = useState(""),
    [error, setError] = useState("");
  const label = (v: string) => item.Options.find((o) => o.Value === v)?.Label;
  const stale = base !== item.Current;
  async function submit() {
    if (stale || busy || choice === base || error) return;
    if (!review) {
      setReview(true);
      return;
    }
    try {
      await save({ Key: item.Key, Previous: base, Value: choice });
      setMessage("已回读确认 · " + label(choice));
      ref.current?.close();
    } catch (e) {
      setError(e instanceof Error ? e.message : "未确认结果，请刷新后核对");
    }
  }
  return (
    <>
      <button
        className="sensorLine"
        disabled={busy}
        onClick={() => {
          setBase(item.Current);
          setChoice(item.Current);
          setReview(false);
          setMessage("");
          setError("");
          ref.current?.showModal();
        }}
      >
        {item.Name}
        <span>{label(item.Current)}</span>
        <ChevronRight aria-hidden />
      </button>
      {message && choice === item.Current && (
        <small role="status">{message}</small>
      )}
      <dialog
        ref={ref}
        className="nightEditor careEditor sensorEditor"
        aria-label={item.Name}
        onCancel={(e) => {
          if (busy) e.preventDefault();
        }}
      >
        <div className="dialogHead">
          <span className="artwork boxArt" />
          <div>
            <small>{review ? "核对感应设置" : "当前 · " + label(base)}</small>
            <h3>{item.Name}</h3>
          </div>
        </div>
        {review ? (
          <div className="nightReview">
            <small>当前 · {label(base)}</small>
            <strong>改为{label(choice)}</strong>
          </div>
        ) : (
          <div className="sensorOptions" role="group" aria-label="选择档位">
            {item.Options.map((o) => (
              <Button
                variant="outline"
                key={o.Value}
                disabled={item.Key === "DeviceMode" && o.Value === "0"}
                aria-pressed={choice === o.Value}
                onClick={() => setChoice(o.Value)}
              >
                {choice === o.Value && <Check aria-hidden />}
                {o.Label}
              </Button>
            ))}
          </div>
        )}
        <p className="mt-4 leading-relaxed">{item.Hint}</p>
        {(error || stale) && (
          <p role="alert">{error || "档位已更新，请关闭后重新核对。"}</p>
        )}
        <div className="filters">
          <Button
            variant="outline"
            disabled={busy}
            onClick={() =>
              review && !stale && !error
                ? setReview(false)
                : ref.current?.close()
            }
          >
            {review && !stale && !error ? "返回" : "取消"}
          </Button>
          <Button
            disabled={busy || stale || !!error || base === choice}
            onClick={() => void submit()}
          >
            {busy ? "正在核对…" : review ? "确认保存" : "核对档位"}
          </Button>
        </div>
      </dialog>
    </>
  );
}
