import { useRef, useState } from "react";
import { ChevronRight, Moon, Sunrise } from "lucide-react";
import { Button } from "./components/ui/button";

export type NightWindow = {
  Start: string;
  End: string;
  Enabled: boolean;
  Zone: string;
};
export type NightEdit = { Base: NightWindow; Start: string; End: string };
function range(a: string, b: string) {
  return a + " 至 " + (b < a ? "次日 " : "") + b;
}
export function NightEditor({
  value,
  busy,
  save,
}: {
  value: NightWindow;
  busy: boolean;
  save: (edit: NightEdit) => Promise<void>;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const [draft, D] = useState<NightEdit>({
    Base: value,
    Start: value.Start,
    End: value.End,
  });
  const [review, R] = useState(false);
  const { Base, Start, End } = draft;
  const stale =
    Base.Start !== value.Start ||
    Base.End !== value.End ||
    Base.Zone !== value.Zone ||
    Base.Enabled !== value.Enabled;
  const error = stale
    ? "设备设置已更新，请取消后重新打开。"
    : !Start || !End
      ? "请选择开始和结束时间。"
      : Start === End
        ? "开始和结束时间不能相同。"
        : "";
  const changed = Start !== Base.Start || End !== Base.End;
  const duration =
    (Number(End.slice(0, 2)) * 60 +
      Number(End.slice(3)) -
      Number(Start.slice(0, 2)) * 60 -
      Number(Start.slice(3)) +
      1440) %
    1440;
  return (
    <>
      <button
        type="button"
        className="nightLink"
        disabled={busy}
        onClick={() => {
          D({ Base: value, Start: value.Start, End: value.End });
          R(false);
          ref.current?.showModal();
        }}
      >
        <span>
          夜间时段
          <small>
            {range(value.Start, value.End)} ·{" "}
            {value.Enabled ? "已开启" : "未开启"}
          </small>
        </span>
        <ChevronRight aria-hidden="true" />
      </button>
      <dialog ref={ref} className="nightEditor" aria-label="编辑夜间时段">
        <div className="dialogHead">
          <span className="artwork mascot" />
          <div>
            <small>设备时间 · {Base.Zone}</small>
            <h3>{review ? "核对夜间时段" : "编辑夜间时段"}</h3>
          </div>
        </div>
        {review ? (
          <div className="nightReview">
            <small>当前时段</small>
            <p>{range(Base.Start, Base.End)}</p>
            <small>调整为</small>
            <strong>{range(Start, End)}</strong>
            <p>
              首次修改前，请对照霍曼 App
              核对当前时段。若时间不一致，请取消保存。
            </p>
          </div>
        ) : (
          <div className="nightTimes">
            <label>
              <span>
                <Moon />
                开始
              </span>
              <input
                type="time"
                aria-label="夜间开始时间"
                value={Start}
                onChange={(e) => D({ ...draft, Start: e.target.value })}
              />
            </label>
            <label>
              <span>
                <Sunrise />
                {End && End < Start ? "次日结束" : "结束"}
              </span>
              <input
                type="time"
                aria-label="夜间结束时间"
                value={End}
                onChange={(e) => D({ ...draft, End: e.target.value })}
              />
            </label>
          </div>
        )}
        <p role="status">
          {error ||
            "每天 " +
              (Math.floor(duration / 60)
                ? Math.floor(duration / 60) + " 小时 "
                : "") +
              (duration % 60 ? (duration % 60) + " 分钟" : "") +
              "。" +
              (Base.Enabled
                ? "保存后按新时段运行。"
                : "仅保存时段，夜间模式保持关闭。")}
        </p>
        <div className="filters">
          <Button
            variant="outline"
            onClick={() => (review ? R(false) : ref.current?.close())}
          >
            {review ? "返回修改" : "取消"}
          </Button>
          <Button
            disabled={busy || !!error || !changed}
            onClick={() => {
              if (!review) {
                R(true);
                return;
              }
              ref.current?.close();
              void save(draft);
            }}
          >
            {review ? "确认保存" : "核对时段"}
          </Button>
        </div>
      </dialog>
    </>
  );
}
