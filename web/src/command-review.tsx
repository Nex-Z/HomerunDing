import { useState } from "react";
import { ChevronDown, Clock3, RefreshCw, ClipboardCheck } from "lucide-react";
import { Button } from "./components/ui/button";

const results = { done: "已完成", failed: "未完成", unclear: "无法确认" };
type Result = keyof typeof results;
export type Review = { Result: Result | ""; Version: number; At: string };
type Evidence = {
  Events: { Time: string; Title: string }[];
  Incomplete: boolean;
  Pending: boolean;
};
export function localTime(at: string) {
  return new Date(at).toLocaleString("zh-CN", {
    timeZone: "Asia/Shanghai",
    hour12: false,
  });
}
export function CommandReview({
  review,
  load,
  save,
}: {
  review: Review;
  load?: () => Promise<Evidence>;
  save: (value: Result) => Promise<void>;
}) {
  const [open, O] = useState(false),
    [data, D] = useState<Evidence>(),
    [loading, L] = useState(false),
    [saving, S] = useState(false),
    [choice, C] = useState<Result | "">(""),
    [error, E] = useState("");
  async function refresh() {
    if (!load) return;
    L(true);
    E("");
    try {
      D(await load());
    } catch (e) {
      D(undefined);
      E(e instanceof Error ? e.message : "暂时无法读取动态");
    } finally {
      L(false);
    }
  }
  async function record() {
    if (!choice || saving) return;
    S(true);
    E("");
    try {
      await save(choice);
      C("");
    } catch (e) {
      E(e instanceof Error ? e.message : "保存失败，请重新打开日志核对");
    } finally {
      S(false);
    }
  }
  return (
    <div className="commandReview">
      <button
        className="reviewToggle"
        aria-expanded={open}
        disabled={saving}
        onClick={() => {
          if (!open && !loading) void refresh();
          O(!open);
        }}
      >
        <ClipboardCheck aria-hidden />
        {review.Result
          ? "现场记录 · " + results[review.Result]
          : load
            ? "查看设备动态并核对"
            : "核对设置结果"}
        <ChevronDown aria-hidden />
      </button>
      {open && (
        <div className="reviewBody">
          {load ? (
            <div className="reviewHeading">
              <strong>操作后 15 分钟内的动态</strong>
              <Button
                variant="ghost"
                disabled={loading || saving}
                onClick={() => void refresh()}
                aria-label="刷新本次设备动态"
              >
                <RefreshCw aria-hidden />
              </Button>
            </div>
          ) : (
            <p>
              请在设备设置或霍曼 App
              中核对保存值。后续修改可能影响判断，无法确定时可记录为「无法确认」。
            </p>
          )}
          {load && <p>这里也会列出定时任务和其他人的操作，请结合现场判断。</p>}
          {loading && <p role="status">正在读取设备动态…</p>}
          {!loading && data && (
            <>
              {data.Incomplete && (
                <p role="alert">部分动态暂时无法更新，以下可能只有本地记录。</p>
              )}
              {data.Events.length ? (
                <ol>
                  {data.Events.map((e, i) => (
                    <li key={i}>
                      <Clock3 aria-hidden />
                      <time>{e.Time.slice(5)}</time>
                      <span>{e.Title}</span>
                    </li>
                  ))}
                </ol>
              ) : (
                <p>这段时间暂未查到动态，执行结果仍需核对。</p>
              )}
              {data.Pending && <p>记录时段尚未结束，可以稍后刷新。</p>}
            </>
          )}
          <fieldset disabled={saving}>
            <legend>现场核对</legend>
            <div className="reviewChoices">
              {(Object.keys(results) as Result[]).map((k) => (
                <button
                  key={k}
                  aria-pressed={(choice || review.Result) === k}
                  onClick={() => C(k)}
                >
                  {results[k]}
                </button>
              ))}
            </div>
          </fieldset>
          <p role="status">
            {review.Result
              ? "上次记录于 " + localTime(review.At)
              : "仅保存到家庭操作日志，不会再次控制设备。"}
          </p>
          {error && <p role="alert">{error}</p>}
          <Button
            disabled={!choice || choice === review.Result || saving}
            onClick={() => void record()}
          >
            {saving ? "正在保存…" : "保存核对结果"}
          </Button>
        </div>
      )}
    </div>
  );
}
