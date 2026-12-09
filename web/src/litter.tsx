import { useRef, useState } from "react";
import { Check, ChevronRight } from "lucide-react";
import { Button } from "./components/ui/button";

export function LitterEditor({
  value,
  busy,
  load,
  submit,
}: {
  value: string;
  busy: boolean;
  load: () => Promise<{ Names: string[]; Other: string }>;
  submit: (
    name: string,
    previous: string,
    save: boolean,
    custom: boolean,
  ) => Promise<void>;
}) {
  const dialog = useRef<HTMLDialogElement>(null),
    generation = useRef(0);
  const [base, setBase] = useState(value),
    [names, setNames] = useState<string[]>([]),
    [choice, choose] = useState(""),
    [other, setOther] = useState(""),
    [draft, setDraft] = useState(""),
    [review, setReview] = useState(false),
    [error, setError] = useState(""),
    [saved, setSaved] = useState("");
  const stale = base !== value;
  const custom = !!other && choice === other;
  const name = custom ? draft.trim() : choice;
  const valid = custom
    ? !!name && name !== other && !names.includes(name) && name.length <= 20
    : names.includes(name);
  const fail = (e: unknown) =>
    setError(e instanceof Error ? e.message : "请刷新后核对当前猫砂");
  async function open() {
    const id = ++generation.current;
    setBase(value);
    choose(value);
    setOther("");
    setDraft("");
    setNames([]);
    setError("");
    setReview(false);
    setSaved("");
    dialog.current?.showModal();
    try {
      const options = await load();
      if (!Array.isArray(options.Names))
        throw new Error("请刷新页面后重新读取猫砂列表");
      if (id === generation.current) {
        setNames(options.Names);
        setOther(options.Other);
        if (options.Other && !options.Names.includes(value)) {
          choose(options.Other);
          setDraft(value);
        }
      }
    } catch (e) {
      if (id === generation.current) fail(e);
    }
  }
  async function next() {
    if (busy || stale || error || !valid || name === base) return;
    try {
      await submit(name, base, review, custom);
      if (review) {
        setSaved(name);
        dialog.current?.close();
      } else setReview(true);
    } catch (e) {
      fail(e);
    }
  }
  return (
    <>
      <button
        className="sensorLine litterLink"
        disabled={busy}
        onClick={() => void open()}
      >
        猫砂种类<span>{value}</span>
        <ChevronRight aria-hidden />
      </button>
      {saved === value && <small role="status">已回读确认 · {saved}</small>}
      <dialog
        ref={dialog}
        className="nightEditor careEditor sensorEditor litterEditor"
        aria-label="猫砂种类"
        onCancel={(e) => {
          if (busy) e.preventDefault();
        }}
      >
        <div className="dialogHead">
          <span className="artwork mascot" />
          <div>
            <small>当前使用 · {base}</small>
            <h3>{review ? "核对猫砂种类" : "选择正在使用的猫砂"}</h3>
          </div>
        </div>
        {review ? (
          <div className="nightReview">
            <strong>
              {base} → {name}
            </strong>
            <p>
              保存后会同步到霍曼
              App。请确认盆内实际使用的猫砂，不会启动补砂或清理。
            </p>
          </div>
        ) : names.length ? (
          <>
            <div className="litterChoices" role="group" aria-label="可选猫砂">
              {[...names, ...(other ? [other] : [])].map((n) => (
                <button
                  key={n}
                  aria-pressed={n === choice}
                  disabled={busy || stale || !!error}
                  onClick={() => choose(n)}
                >
                  {n}
                  {n === base && <small>当前</small>}
                  {n === choice && <Check aria-hidden size={19} />}
                </button>
              ))}
            </div>
            {custom && (
              <>
                <label className="customLitter">
                  猫砂名称 <small>{draft.length} / 20</small>
                  <input
                    maxLength={20}
                    value={draft}
                    disabled={busy || stale || !!error}
                    onChange={(e) => setDraft(e.target.value)}
                    placeholder="填写实际使用的猫砂名称"
                  />
                </label>
                {names.includes(name) && (
                  <p>列表中已有这种猫砂，请直接选择。</p>
                )}
              </>
            )}
          </>
        ) : (
          !error && <p role="status">正在读取这台设备可选的猫砂…</p>
        )}
        {(error || stale) && (
          <p role="alert">{error || "当前猫砂已经变化，请关闭后重新选择。"}</p>
        )}
        <div className="filters">
          <Button
            variant="outline"
            disabled={busy}
            onClick={() =>
              review && !error && !stale
                ? setReview(false)
                : dialog.current?.close()
            }
          >
            {review && !error && !stale ? "返回" : "取消"}
          </Button>
          <Button
            disabled={busy || stale || !!error || !valid || name === base}
            onClick={() => void next()}
          >
            {busy ? "正在核对…" : review ? "确认保存" : "核对选择"}
          </Button>
        </div>
      </dialog>
    </>
  );
}
