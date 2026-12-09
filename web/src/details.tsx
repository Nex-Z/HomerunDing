import { CommandReview, localTime, type Review } from "./command-review";
import { LitterEditor } from "./litter";
import { ToleranceEditor, type WeightPreview } from "./tolerance";
import { SensorRow, type Sensor } from "./sensors";
import { IntervalEditor } from "./interval";
import { CareContext } from "./care";
import {
  ChevronRight,
  Utensils,
  Brush,
  Plus,
  Minus,
  Settings2,
  History,
  ShieldCheck,
  TriangleAlert,
  RefreshCw,
} from "lucide-react";
import { useState, useRef } from "react";
import { Button } from "./components/ui/button";
import { NightEditor, type NightWindow } from "./night";
export async function request<T>(
  path: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const uncertain =
    "未收到有效回执，操作结果未知。请先查看操作日志并核对设备，勿重复提交";
  let res: Response, data;
  try {
    res = await fetch("/api/" + path, {
      signal,
      method: body ? "POST" : "GET",
      redirect: path === "action" ? "error" : "follow",
      headers: { "X-HomerunDing": "1", "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined,
    });
    data = await res.json();
  } catch {
    throw Error(
      path === "action" ? uncertain : "无法读取面板响应，请检查连接后刷新",
    );
  }
  if (
    path === "action" &&
    (res.ok
      ? typeof data?.connected !== "boolean"
      : typeof data?.error !== "string")
  )
    throw Error(uncertain);
  if (!res.ok) throw Error(data?.error || "请求失败");
  return data;
}
type Target = { family: string; subject: string };
const msg = (e: unknown) => (e instanceof Error ? e.message : "请求失败");
const labels: Record<string, string> = {
  clean: "清理",
  fill: "补砂",
  feed: "立即喂食",
  plan: "修改喂食计划",
  cleanPlan: "修改定时清理计划",
  interval: "调整清理间隔",
  nightWindow: "调整夜间时段",
};
const settings: Record<string, string> = {
  lock: "童锁",
  blockSensor: "堵粮感应",
  outputSensor: "机器出粮检测",
  night: "夜间模式",
  cleaning: "自动清理",
  sand: "自动补砂",
};
for (const [k, v] of Object.entries(settings)) {
  labels[k + "On"] = "开启" + v;
  labels[k + "Off"] = "关闭" + v;
}
type Log = {
  HasMore?: boolean;
  Intent?: string[];
  ID: string;
  Review: Review;
  At: string;
  Action: string;
  Portions: number;
  Outcome: string;
};
export function Actions({
  family,
  subject,
  actions,
  quick = false,
  href,
  info,
  nav,
  children,
  showSettings,
  switches,
  tolerance,
  litter,
  weights,
  sensors,
  interval,
  night,
  name,
}: {
  actions: string[];
  quick?: boolean;
  href?: string;
  info: React.ReactNode;
  nav?: React.ReactNode;
  children?: React.ReactNode;
  showSettings?: boolean;
  switches: Record<string, boolean | undefined>;
  tolerance?: number;
  litter?: string;
  weights: WeightPreview;
  sensors?: Sensor[];
  interval?: { time: number; Switch: boolean };
  night?: NightWindow;
  name: string;
} & Target) {
  const dialog = useRef<HTMLDialogElement>(null);
  const sequence = useRef(0);
  const [check, setCheck] = useState<{ target: string; error: string } | null>(
    null,
  );
  const [action, A] = useState(""),
    [n, N] = useState(1),
    [busy, B] = useState(false),
    [note, S] = useState(""),
    [logs, L] = useState<Log[]>();
  const portions = action === "feed" || action === "fill";
  const setting = /On$|Off$/.test(action);
  const target = (x: string) => JSON.stringify([family, subject, x]);
  const checked = check?.target === target(action);
  async function inspect(x: string) {
    const id = ++sequence.current;
    setCheck(null);
    try {
      const result = await request<{ ready: boolean }>("check-action", {
        family,
        subject,
        action: x,
        portions: x === "clean" ? 0 : 1,
      });
      if (!result.ready) throw Error("暂时无法确认设备状态");
      if (id === sequence.current) setCheck({ target: target(x), error: "" });
    } catch (e) {
      if (id === sequence.current)
        setCheck({ target: target(x), error: msg(e) });
    }
  }
  const logSequence = useRef(0);
  const [reading, setReading] = useState(false),
    [logError, setLogError] = useState("");
  async function history(beforeID?: string) {
    const seq = ++logSequence.current;
    setReading(true);
    setLogError("");
    try {
      const page = await request<Log[]>("commands", {
        family,
        subject,
        beforeID,
      });
      if (seq === logSequence.current)
        L((old) =>
          beforeID && old
            ? [...old.map((x) => ({ ...x, HasMore: false })), ...page]
            : page,
        );
    } catch (e) {
      if (seq === logSequence.current) setLogError(msg(e));
    } finally {
      if (seq === logSequence.current) setReading(false);
    }
  }
  async function send() {
    if (busy || (!setting && (!checked || check?.error))) return;
    B(true);
    S("");
    dialog.current?.close();
    try {
      await request("action", {
        family,
        subject,
        action,
        portions: portions ? n : 0,
        confirm: true,
        requestID: crypto.randomUUID(),
      });
      S(
        setting
          ? "已回读并确认设备设置。"
          : quick
            ? "云端已受理，请进入设备的操作日志核对执行结果。"
            : "云端已受理，请在操作日志核对执行结果。",
      );
    } catch (e) {
      S(msg(e) + "。请核对设备后再操作。");
    } finally {
      B(false);
      if (!quick) void history();
    }
  }
  return (
    <>
      <div className="filters">
        {actions?.map((x) => (
          <Button
            key={x}
            disabled={busy}
            onClick={() => {
              A(x);
              N(1);
              void inspect(x);
              dialog.current?.showModal();
            }}
          >
            {x === "feed" ? <Utensils /> : x === "clean" ? <Brush /> : <Plus />}
            {labels[x]}
          </Button>
        ))}
        {quick ? (
          <a className="more" href={href}>
            设备详情
            <ChevronRight />
          </a>
        ) : (
          <Button
            aria-expanded={!!logs}
            variant="ghost"
            disabled={reading}
            onClick={() => {
              setLogError("");
              logs ? L(undefined) : void history();
            }}
          >
            <History />
            {logs ? "收起日志" : "操作日志"}
          </Button>
        )}
      </div>
      {note && (
        <p role="status" className="feedback">
          {note}
        </p>
      )}
      {!quick && !logs && logError && (
        <p role="alert" className="warn">
          {logError}
        </p>
      )}
      {!quick && logs && (
        <section className="logList">
          <h3>
            <History />
            面板操作{" "}
            <Button
              variant="ghost"
              disabled={reading}
              onClick={() => void history()}
            >
              刷新最新日志
            </Button>
          </h3>
          {!logs.length && (
            <p className="caption">还没有通过面板操作过设备。</p>
          )}
          {logs.map((x) => (
            <div className="commandEntry" key={x.ID}>
              <div className="detailLine">
                <div>
                  {labels[x.Action] ?? x.Action}{" "}
                  {x.Portions ? x.Portions + " 份" : ""}
                  <small>{localTime(x.At)} · 北京时间</small>
                </div>
                <span className={"commandState " + x.Outcome}>
                  {x.Outcome === "verified"
                    ? "回读一致"
                    : x.Outcome === "not_sent"
                      ? "未下发"
                      : x.Outcome === "accepted"
                        ? "云端已受理"
                        : "下发结果未知"}
                </span>
              </div>
              {!!x.Intent?.length && (
                <details className="commandIntent">
                  <summary>
                    本次请求的设置
                    <ChevronRight size={17} />
                  </summary>
                  <ul>
                    {x.Intent.map((line, i) => (
                      <li key={i}>{line}</li>
                    ))}
                  </ul>
                </details>
              )}
              {(x.Outcome === "unknown" ||
                (["feed", "clean", "fill"].includes(x.Action) &&
                  x.Outcome === "accepted")) &&
                x.ID && (
                  <CommandReview
                    review={x.Review}
                    load={
                      ["feed", "clean", "fill"].includes(x.Action)
                        ? () =>
                            request("command-evidence", {
                              family,
                              subject,
                              requestID: x.ID,
                            })
                        : undefined
                    }
                    save={async (value) => {
                      const review = await request<Review>("command-review", {
                        family,
                        subject,
                        requestID: x.ID,
                        version: x.Review.Version,
                        value,
                        confirm: true,
                      });
                      L((current) =>
                        current?.map((row) =>
                          row.ID === x.ID ? { ...row, Review: review } : row,
                        ),
                      );
                    }}
                  />
                )}
            </div>
          ))}
          {logError && (
            <p role="alert" className="warn">
              {logError}
            </p>
          )}
          {reading && (
            <p role="status" className="caption">
              正在读取操作日志…
            </p>
          )}
          {logs[logs.length - 1]?.HasMore && (
            <Button
              variant="ghost"
              disabled={reading}
              onClick={() => void history(logs[logs.length - 1].ID)}
            >
              查看更早的操作
            </Button>
          )}
        </section>
      )}
      {!quick && (
        <div className="devicePanel">
          {nav}
          {!quick && showSettings && (
            <section className="settingPanel">
              <h3>
                <Settings2 />
                设备设置
              </h3>
              {Object.entries(switches).map(
                ([k, v]) =>
                  typeof v === "boolean" && (
                    <button
                      className="switchLine"
                      key={k}
                      role="switch"
                      aria-checked={v}
                      disabled={busy}
                      onClick={() => {
                        A(k + (v ? "Off" : "On"));
                        dialog.current?.showModal();
                      }}
                    >
                      <span>
                        {settings[k]}
                        <small>
                          {
                            {
                              lock: "锁定设备上的实体按键",
                              blockSensor: "食物堆积遮挡出粮口时停止出粮",
                              outputSensor: "检测到出粮后再计算出粮量",
                              night: "沿用设备当前的夜间时段",
                              cleaning: "猫咪离开后按设备间隔清理",
                              sand: "按余量自动补充猫砂",
                            }[k]
                          }
                        </small>
                      </span>
                      <i />
                    </button>
                  ),
              )}
              {interval && (
                <IntervalEditor
                  value={interval}
                  busy={busy}
                  save={async (edit) => {
                    B(true);
                    S("正在核对清理间隔…");
                    try {
                      await request("action", {
                        family,
                        subject,
                        action: "interval",
                        interval: edit,
                        confirm: true,
                        requestID: crypto.randomUUID(),
                      });
                      S(
                        "已回读确认清理间隔为 " +
                          edit.Minutes +
                          " 分钟，自动清理开关未变。",
                      );
                    } catch (e) {
                      S(msg(e));
                    } finally {
                      B(false);
                      void history();
                    }
                  }}
                />
              )}
              {night && (
                <NightEditor
                  value={night}
                  busy={busy}
                  save={async (edit) => {
                    B(true);
                    S("正在核对并保存夜间时段…");
                    try {
                      await request("action", {
                        family,
                        subject,
                        action: "nightWindow",
                        night: edit,
                        confirm: true,
                        requestID: crypto.randomUUID(),
                      });
                      S("已回读确认夜间时段，原开关状态保持不变。");
                    } catch (e) {
                      S(msg(e));
                    } finally {
                      B(false);
                      void history();
                    }
                  }}
                />
              )}
              {sensors?.length ? (
                <>
                  <h3>感应与报满</h3>
                  {sensors.map((item) => (
                    <SensorRow
                      key={item.Key}
                      item={item}
                      busy={busy}
                      save={async (sensor) => {
                        B(true);
                        S("");
                        try {
                          await request("action", {
                            family,
                            subject,
                            action: "sensor",
                            sensor,
                            confirm: true,
                            requestID: crypto.randomUUID(),
                          });
                        } finally {
                          B(false);
                          if (logs) void history();
                        }
                      }}
                    />
                  ))}
                </>
              ) : null}
              {litter && (
                <LitterEditor
                  value={litter}
                  busy={busy}
                  load={() =>
                    request("litter-options", {
                      family,
                      subject,
                      action: "catalog",
                    })
                  }
                  submit={async (Name, Previous, save, Custom) => {
                    B(true);
                    S("");
                    try {
                      await request(save ? "action" : "check-action", {
                        family,
                        subject,
                        action: "litter",
                        litter: { Name, Previous, Custom },
                        confirm: save,
                        requestID: crypto.randomUUID(),
                      });
                    } finally {
                      B(false);
                      if (save && logs) void history();
                    }
                  }}
                />
              )}
              {typeof tolerance === "number" && (
                <ToleranceEditor
                  value={tolerance}
                  pets={weights}
                  busy={busy}
                  save={async (edit) => {
                    B(true);
                    S("");
                    try {
                      await request("action", {
                        family,
                        subject,
                        action: "tolerance",
                        tolerance: edit,
                        confirm: true,
                        requestID: crypto.randomUUID(),
                      });
                    } finally {
                      B(false);
                      if (logs) void history();
                    }
                  }}
                />
              )}
              {info}
            </section>
          )}
          <CareContext.Provider
            value={{
              busy,
              save: async (action, care) => {
                B(true);
                S("");
                try {
                  await request("action", {
                    family,
                    subject,
                    action,
                    care,
                    confirm: true,
                    requestID: crypto.randomUUID(),
                  });
                } finally {
                  B(false);
                  if (logs) void history();
                }
              },
            }}
          >
            {children}
          </CareContext.Provider>
        </div>
      )}
      <dialog
        ref={dialog}
        aria-label={labels[action]}
        className="confirmSheet"
        onClose={() => {
          sequence.current++;
          setCheck(null);
        }}
      >
        <div className="dialogHead">
          <span
            className={
              "artwork " + (actions?.includes("feed") ? "feedArt" : "boxArt")
            }
          />
          <div>
            <small>{name}</small>
            <h3>{labels[action]}</h3>
          </div>
        </div>
        {portions && (
          <div className="stepper">
            <span>操作份数</span>
            <button
              aria-label="减少一份"
              disabled={n <= 1}
              onClick={() => N(n - 1)}
            >
              <Minus />
            </button>
            <b>{n} 份</b>
            <button
              aria-label="增加一份"
              disabled={n >= (action === "fill" ? 3 : 8)}
              onClick={() => N(n + 1)}
            >
              <Plus />
            </button>
          </div>
        )}
        {!setting && (
          <div
            className={
              "deviceCheck " +
              (!checked ? "pending" : check?.error ? "blocked" : "ready")
            }
            role="status"
          >
            {!checked ? (
              <RefreshCw />
            ) : check?.error ? (
              <TriangleAlert />
            ) : (
              <ShieldCheck />
            )}
            <div>
              <b>
                {!checked
                  ? "正在核对设备状态"
                  : check?.error
                    ? "暂不能执行"
                    : "设备状态已核对"}
              </b>
              <small>
                {!checked
                  ? "正在读取霍曼云端数据"
                  : check?.error || "发送前会再次检查。云端状态可能有延迟。"}
              </small>
            </div>
            {checked && check?.error && (
              <button type="button" onClick={() => void inspect(action)}>
                重新检查
              </button>
            )}
          </div>
        )}
        <p>
          {setting
            ? action === "blockSensorOff"
              ? "关闭后，食物堆积时设备可能继续出粮，面板会暂停手动喂食。请先检查出粮口。"
              : action === "outputSensorOff"
                ? "关闭后，设备不再按实际出粮检测结果计量，记录可能与实际出粮量不同。"
                : "请确认修改设备设置。"
            : action === "feed"
              ? "请核对今日喂食量及下一次计划。"
              : "请确认猫咪已离开，设备周围安全。"}
          {setting ? "确认后会回读设置。" : "请以现场情况为准。"}
        </p>
        <div className="filters">
          <Button variant="outline" onClick={() => dialog.current?.close()}>
            取消
          </Button>
          <Button
            disabled={busy || (!setting && (!checked || !!check?.error))}
            onClick={() => void send()}
          >
            确认{labels[action]}
            {portions ? " " + n + " 份" : ""}
          </Button>
        </div>
      </dialog>
    </>
  );
}
