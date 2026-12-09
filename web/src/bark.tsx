import { Confirm } from "./confirm";
import { useEffect, useState } from "react";
import { Bell } from "lucide-react";
import { Button } from "./components/ui/button";
import { request } from "./details";
const options = {
  Enabled: "启用自动通知",
  Alerts: "新增设备异常和余量不足",
  Offline: "设备离线",
  Recovery: "异常解除和恢复在线",
  Feeding: "今日出粮份数变化",
  Toilet: "今日如厕次数变化",
  Summary: "每日家庭摘要",
};
type Config = {
  Configured: boolean;
  Server: string;
  History: string[];
  Rules: Record<keyof typeof options, boolean> & { Hour: number };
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
      C(
        await request<Config>("bark", {
          action,
          value: action === "save" ? key : "",
          rules: cfg?.Rules,
        }),
      );
      K("");
      N(
        (
          {
            save: "已保存。下一次同步会记录当前状态，之后只推送变化。",
            test: "Bark 已受理测试通知。",
            clear: "已清除通知配置。",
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
                  onChange={(e) => K(e.target.value)}
                />
              </div>
              <h3>推送规则</h3>
              {(Object.keys(options) as (keyof typeof options)[]).map((k) => (
                <label className="rule" key={k}>
                  <input
                    type="checkbox"
                    checked={cfg.Rules[k]}
                    onChange={(e) =>
                      C({
                        ...cfg,
                        Rules: { ...cfg.Rules, [k]: e.target.checked },
                      })
                    }
                  />
                  {options[k]}
                </label>
              ))}
              {cfg.Rules.Summary && (
                <label>
                  北京时间{" "}
                  <select
                    value={cfg.Rules.Hour}
                    onChange={(e) =>
                      C({
                        ...cfg,
                        Rules: { ...cfg.Rules, Hour: Number(e.target.value) },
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
                  onClick={() => run("read")}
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
