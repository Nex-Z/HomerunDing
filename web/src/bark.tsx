import { Confirm } from "./confirm";
import { useEffect, useState } from "react";
import { Bell, ShieldAlert, PawPrint, Clock3, Wrench } from "lucide-react";
import { Button } from "./components/ui/button";
import { request } from "./details";
const options = {
  Enabled: "启用自动通知",
  SyncInterrupted: "霍曼同步中断",
  SessionExpired: "霍曼登录失效",
  Alerts: "新增设备异常和余量不足",
  Offline: "设备离线",
  Recovery: "异常解除和恢复在线",
  Feeding: "今日出粮份数变化",
  FeedIssues: "部分出粮或出粮失败",
  Outlet: "出粮口持续遮挡",
  Toilet: "今日如厕次数变化",
  Care: "清洗与擦拭提醒",
  Summary: "每日家庭摘要",
};
const groups = [
  ["通知开关", Bell, ["Enabled", "SessionExpired", "SyncInterrupted"]],
  [
    "设备提醒",
    ShieldAlert,
    ["Alerts", "Offline", "Recovery", "FeedIssues", "Outlet"],
  ],
  ["宠物动态", PawPrint, ["Feeding", "Toilet"]],
  ["日常维护", Wrench, ["Care"]],
  ["定时汇总", Clock3, ["Summary"]],
] as const;
type Config = {
  Configured: boolean;
  Server: string;
  History: string[];
  Rules: Record<keyof typeof options, boolean> & {
    Hour: number;
    CareDays: number;
    CareHour: number;
  };
};
export function Bark({ initial = false }: { initial?: boolean }) {
  const [cfg, C] = useState<Config>(),
    [key, K] = useState(""),
    [note, N] = useState(""),
    [busy, B] = useState(false),
    [open, O] = useState(initial);
  useEffect(() => {
    if (initial) void run("read");
  }, [initial]);
  async function run(action: string) {
    B(true);
    N("");
    try {
      const result = await request<Config>("bark", {
        action: action === "refresh" ? "read" : action,
        value: action === "save" ? key : "",
        rules: cfg?.Rules,
      });
      const preserve = action === "refresh" || action === "test";
      C((current) =>
        preserve && current ? { ...result, Rules: current.Rules } : result,
      );
      if (!preserve) K("");
      N(
        (
          {
            save: "已保存。下一次同步会记录当前状态，之后只推送变化。",
            test: "Bark 已受理测试通知。",
            clear: "已清除通知配置。",
            refresh: "已刷新推送记录，保留当前编辑。",
          } as Record<string, string>
        )[action] || "",
      );
    } catch (e) {
      N(e instanceof Error ? e.message : "操作失败");
    } finally {
      B(false);
    }
  }
  return (
    <section className="bark">
      {initial ? (
        <h2>
          <Bell />
          Bark 通知
        </h2>
      ) : (
        <Button
          variant="outline"
          aria-expanded={open}
          onClick={() => {
            O(!open);
            if (!open) void run("read");
          }}
        >
          <Bell />
          Bark 通知
        </Button>
      )}
      {open && (
        <article>
          <h3>接收方式</h3>
          {cfg && (
            <>
              <p>
                通过 {cfg.Server}{" "}
                推送。启用后，匹配规则的设备名称和动态会发送到该服务。关闭网页后仍可接收。
              </p>
              <label htmlFor="bark">Bark Key 或完整推送地址</label>
              <div className="input">
                <input
                  id="bark"
                  type="password"
                  autoComplete="new-password"
                  placeholder={
                    cfg.Configured
                      ? "已加密保存，留空保持不变"
                      : "粘贴 Bark App 的推送链接"
                  }
                  value={key}
                  disabled={busy}
                  onChange={(e) => K(e.target.value)}
                />
              </div>
              {groups.map(([title, Icon, keys]) => (
                <section className="ruleGroup" key={title}>
                  <h3>
                    <Icon aria-hidden="true" />
                    {title}
                  </h3>
                  {keys.map((k) => (
                    <label className="rule" key={k}>
                      <input
                        type="checkbox"
                        disabled={busy}
                        aria-label={options[k]}
                        checked={cfg.Rules[k]}
                        onChange={(e) =>
                          C({
                            ...cfg,
                            Rules: { ...cfg.Rules, [k]: e.target.checked },
                          })
                        }
                      />
                      <span>
                        {options[k]}
                        {k === "Care" && (
                          <small>
                            从提前提醒日到到期日，在选定时段提醒一次。已逾期的项目不补发，登记维护后重新计时。
                          </small>
                        )}
                        {k === "Outlet" && (
                          <small>
                            Real 喂食器连续上报遮挡满 10
                            分钟后提醒一次。两次同步相隔超过 5
                            分钟会重新计时。开启恢复提醒后，传感器恢复正常也会通知。
                          </small>
                        )}
                        {k === "FeedIssues" && (
                          <small>
                            按设备记录提醒。同一餐可能有多次尝试，短时间内的异常会合并。同步可能延迟几分钟。
                          </small>
                        )}
                        {k === "SyncInterrupted" && (
                          <small>
                            连续同步失败满 10
                            分钟后提醒一次。若断网导致提醒未送达，恢复后补发中断时长。开启恢复提醒后，已送达的中断也会通知恢复。
                          </small>
                        )}
                        {k === "SessionExpired" && (
                          <small>
                            霍曼要求重新登录时提醒一次。主动退出和临时断网不会触发。
                          </small>
                        )}
                        {k === "Enabled" && (
                          <small>
                            {cfg.Rules.Enabled
                              ? "保存后按下方规则推送"
                              : "自动推送关闭时，仍可编辑规则和发送测试"}
                          </small>
                        )}
                      </span>
                    </label>
                  ))}
                  {title === "日常维护" && cfg.Rules.Care && (
                    <div className="careTiming">
                      <label className="summaryHour">
                        提前天数
                        <select
                          disabled={busy}
                          value={cfg.Rules.CareDays || 1}
                          onChange={(e) =>
                            C({
                              ...cfg,
                              Rules: {
                                ...cfg.Rules,
                                CareDays: Number(e.target.value),
                              },
                            })
                          }
                        >
                          {Array.from({ length: 7 }, (_, i) => (
                            <option key={i} value={i + 1}>
                              {i + 1} 天
                            </option>
                          ))}
                        </select>
                      </label>
                      <label className="summaryHour">
                        提醒时间（北京）
                        <select
                          disabled={busy}
                          value={cfg.Rules.CareHour}
                          onChange={(e) =>
                            C({
                              ...cfg,
                              Rules: {
                                ...cfg.Rules,
                                CareHour: Number(e.target.value),
                              },
                            })
                          }
                        >
                          {Array.from({ length: 24 }, (_, i) => (
                            <option key={i} value={i}>
                              {String(i).padStart(2, "0")}:00
                            </option>
                          ))}
                        </select>
                      </label>
                    </div>
                  )}
                  {title === "定时汇总" && cfg.Rules.Summary && (
                    <label className="summaryHour">
                      北京时间{" "}
                      <select
                        disabled={busy}
                        value={cfg.Rules.Hour}
                        onChange={(e) =>
                          C({
                            ...cfg,
                            Rules: {
                              ...cfg.Rules,
                              Hour: Number(e.target.value),
                            },
                          })
                        }
                      >
                        {Array.from({ length: 24 }, (_, i) => (
                          <option key={i} value={i}>
                            {i}:00
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                </section>
              ))}
              <div className="filters">
                <Button disabled={busy} onClick={() => run("save")}>
                  保存设置
                </Button>
                <Button
                  variant="outline"
                  disabled={busy || !cfg.Configured || !!key}
                  onClick={() => run("test")}
                >
                  发送测试通知
                </Button>
                <Button
                  variant="ghost"
                  disabled={busy}
                  onClick={() => run("refresh")}
                >
                  刷新记录
                </Button>
                <Confirm
                  title="清除配置"
                  description="将删除 Bark 密钥、规则和推送记录。重新配置前不会再发送通知。"
                  disabled={busy || !cfg.Configured}
                  accept={() => void run("clear")}
                >
                  清除配置
                </Confirm>
              </div>
              <h3>最近推送</h3>
              {!cfg.History?.length && <p>暂无推送记录</p>}
              {cfg.History?.map((x, i) => (
                <p className="event whitespace-pre-line" key={i}>
                  {x}
                </p>
              ))}
            </>
          )}
          <p role="status">{note}</p>
        </article>
      )}
    </section>
  );
}
