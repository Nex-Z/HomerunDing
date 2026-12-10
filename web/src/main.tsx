import "./style.css";
import { Dashboard } from "./dashboard";
import type { Settings } from "./metrics";
import { request as fetchAPI } from "./details";
import { ArrowRight, ShieldCheck, Eye, EyeOff, RefreshCw } from "lucide-react";
import { Button } from "./components/ui/button";
import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
const request = (path: string, body?: unknown) => fetchAPI<State>(path, body);
export type Device = {
  Settings: Settings;
  Serial: string;
  Available: string[];
  Feed: Record<string, string>;
  Care?: import("./care").Care[];
  PlanEditable?: boolean;
  Plan: { Time: string; Enabled: boolean; Mask: number; Portions: number }[];
  Name: string;
  Room: string;
  Model: string;
  Product: string;
  ModelID: string;
  Status: string;
  Alerts: string[];
  Warnings: string[];
  Margin: Record<string, boolean | null> | null;
};
export type Family = {
  Profiles: {
    Breed: string;
    WeightGrams: string;
    Birthdate?: string;
    Age?: string;
    Sex?: string;
    Neuter?: string;
  }[];
  ID: string;
  PetIDs: string[];
  Name: string;
  Devices: Device[];
  Pets: string[];
  Warnings: string[];
};
export type State = {
  connected: boolean;
  problem: string;
  nextSMS: string;
  snapshot: null | { At: string; Families: Family[] };
};
function mainlandPhone(raw: string) {
  const compact = raw.normalize("NFKC").replace(/[\s()–-]/g, "");
  return compact.replace(/^(?:[+]86|0086|86(?=1[0-9]{10}$))/, "");
}
function App() {
  const sending = useRef(false);
  const [visible, show] = useState(false);
  const [frameKey, reloadFrame] = useState(0);
  const [s, set] = useState<State>(),
    [phone, P] = useState(""),
    [email, setEmail] = useState(""),
    [value, V] = useState(""),
    [mode, M] = useState("sms"),
    [busy, B] = useState(""),
    [error, E] = useState(""),
    [note, N] = useState(""),
    [now, T] = useState(Date.now());
  useEffect(() => {
    const stream = new EventSource("/api/stream");
    stream.onmessage = (e) => {
      const next: State = JSON.parse(e.data);
      set(next);
      setOffline(false);
      const alerts = (next.snapshot?.Families ?? []).flatMap((f) =>
        (f.Devices ?? []).flatMap((d) =>
          (d.Alerts ?? []).map((x) => d.Name + " · " + x),
        ),
      );
      const key = JSON.stringify(alerts);
      if (
        localStorage.getItem("notifications") === "yes" &&
        "Notification" in window &&
        Notification.permission === "granted" &&
        alerts.length &&
        sessionStorage.getItem("alerts") !== key
      ) {
        try {
          new Notification("霍曼设备提醒", {
            body: alerts.join("，"),
            tag: "homerunding",
          });
        } catch {
          E("当前浏览器无法显示通知");
        }
      }
      sessionStorage.setItem("alerts", key);
    };
    stream.onerror = () => setOffline(true);
    return () => stream.close();
  }, []);
  const [offline, setOffline] = useState(false);
  const [notifications, notify] = useState(
    localStorage.getItem("notifications") === "yes",
  );
  useEffect(() => {
    const t = setInterval(() => T(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const [challenge, challengeSet] = useState<Record<string, string>>();
  useEffect(() => {
    if (!s?.connected) return;
    P("");
    setEmail("");
    V("");
    show(false);
    challengeSet(undefined);
    N("");
    E("");
  }, [s?.connected]);
  useEffect(() => {
    if (challenge)
      document
        .querySelector(".loginChallenge")
        ?.scrollIntoView({ block: "nearest", behavior: "instant" });
  }, [challenge, frameKey]);
  useEffect(() => {
    if (!challenge) return;
    const expiry = setTimeout(() => {
      challengeSet(undefined);
      N("");
      E("图形验证已过期，请重新获取验证码。");
    }, 300000);
    return () => clearTimeout(expiry);
  }, [challenge]);
  useEffect(() => {
    const listener = (e: MessageEvent) => {
      const frame = document.querySelector<HTMLIFrameElement>("#challenge");
      if (
        !challenge ||
        !frame ||
        e.source !== frame.contentWindow ||
        e.origin !== "null" ||
        typeof e.data?.proof !== "string" ||
        !e.data.proof
      )
        return;
      void run("sms", e.data.proof);
    };
    window.addEventListener("message", listener);
    return () => window.removeEventListener("message", listener);
  }, [challenge, phone, busy]);
  async function run(path: string, proof = "") {
    if (sending.current) return;
    sending.current = true;
    B(path);
    E("");
    N("");
    try {
      const data = await request(
        path,
        path === "login"
          ? mode === "email"
            ? { email, mode, value }
            : { phone, mode, value }
          : path === "sms"
            ? { phone, value: proof }
            : {},
      );
      if ("challenge" in data) {
        reloadFrame((k) => k + 1);
        challengeSet(data.challenge as Record<string, string>);
        N("请完成图形验证后接收短信。");
        return;
      }
      challengeSet(undefined);
      set(data);
      if (path === "sms") N("短信请求已提交，请查看手机。");
      else V("");
      if (path === "logout") P("");
    } catch (e) {
      challengeSet(undefined);
      E(e instanceof Error ? e.message : "操作失败");
    } finally {
      sending.current = false;
      B("");
    }
  }
  const wait = Math.max(
    0,
    Math.ceil((Date.parse(s?.nextSMS || "1970-01-01") - now) / 1000),
  );
  const warning = offline
    ? "与本地服务断开，正在重连。"
    : error || s?.problem || "";
  if (s?.connected)
    return (
      <Dashboard
        state={s}
        busy={busy}
        run={run}
        warning={warning}
        notice={notifications}
        notify={async () => {
          const on =
            !notifications &&
            (await Notification.requestPermission()) === "granted";
          notify(on);
          localStorage.setItem("notifications", on ? "yes" : "no");
          if (!notifications && !on) E("浏览器未允许通知");
        }}
      />
    );
  return (
    <>
      <header>
        <strong>
          <span className="artwork mascot" />
          HomerunDing
        </strong>
        <small>中国大陆</small>
      </header>
      <main>
        {!s && warning && (
          <p role="alert" className="warn">
            {warning}
          </p>
        )}
        {!s ? (
          <p>正在连接本地服务…</p>
        ) : (
          <div className="login">
            <span className="artwork familyArt loginArt" />
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void run("login");
              }}
            >
              <h1>连接霍曼家庭</h1>
              <p>
                {mode === "email"
                  ? "仅连接国内服务区。邮箱登录尚待实机验证。"
                  : "使用霍曼宠物 App 的大陆手机号登录。"}
              </p>
              <aside className="accountHint">
                手机和面板共用账号，可能导致另一端退出登录。
                <details>
                  <summary>如何给面板单独登录？</summary>
                  手机保留主账号。在霍曼 App「我的 → 家庭共享」中邀请另一个账号。只查看可选普通成员，需要控制设备可选管理员（也能管理成员）。用新账号接受邀请后，在这里登录新账号。
                  <br />
                  如果首页为空，请切换到有设备的共享家庭，无需重新绑定设备。
                </details>
              </aside>
              <div className="tabs">
                {["sms", "password", "email"].map((m) => (
                  <button
                    type="button"
                    key={m}
                    aria-pressed={mode === m}
                    disabled={!!busy}
                    onClick={() => {
                      challengeSet(undefined);
                      show(false);
                      M(m);
                      V("");
                      E("");
                      N("");
                    }}
                  >
                    {m === "sms"
                      ? "短信验证码"
                      : m === "email"
                        ? "邮箱密码"
                        : "手机密码"}
                  </button>
                ))}
              </div>
              {mode === "email" ? (
                <>
                  <label htmlFor="email">邮箱</label>
                  <div className="input">
                    <input
                      id="email"
                      type="email"
                      autoComplete="username"
                      autoCapitalize="none"
                      spellCheck={false}
                      required
                      readOnly={!!busy}
                      value={email}
                      placeholder="请输入绑定的邮箱"
                      onChange={(e) => {
                        setEmail(e.target.value);
                        show(false);
                        E("");
                      }}
                    />
                  </div>
                </>
              ) : (
                <>
                  <label htmlFor="phone">手机号</label>
                  <div className="input">
                    <span>+86</span>
                    <input
                      id="phone"
                      autoComplete="username"
                      inputMode="tel"
                      required
                      pattern="1[0-9]{10}"
                      readOnly={!!busy}
                      title="请输入 11 位大陆手机号"
                      value={phone}
                      placeholder="请输入手机号"
                      onChange={(e) => {
                        challengeSet(undefined);
                        P(mainlandPhone(e.target.value));
                        if (mode === "sms") V("");
                        show(false);
                        E("");
                        N("");
                      }}
                    />
                  </div>
                </>
              )}
              <label htmlFor="secret">
                {mode === "sms" ? "验证码" : "霍曼密码"}
              </label>
              <div className="input">
                <input
                  id="secret"
                  key={mode}
                  readOnly={!!busy}
                  type={mode === "sms" || visible ? "text" : "password"}
                  inputMode={mode === "sms" ? "numeric" : "text"}
                  autoComplete={
                    mode === "sms" ? "one-time-code" : "current-password"
                  }
                  required
                  value={value}
                  placeholder={
                    mode === "sms" ? "请输入短信验证码" : "请输入登录密码"
                  }
                  onChange={(e) => {
                    V(
                      mode === "sms"
                        ? e.target.value.normalize("NFKC").replace(/\s/g, "")
                        : e.target.value,
                    );
                    E("");
                  }}
                />
                {mode !== "sms" && (
                  <button
                    className="revealSecret"
                    aria-label={visible ? "隐藏密码" : "显示密码"}
                    type="button"
                    onClick={() => show(!visible)}
                  >
                    {visible ? <EyeOff size={19} /> : <Eye size={19} />}
                  </button>
                )}
                {mode === "sms" && (
                  <Button
                    variant="ghost"
                    type="button"
                    disabled={!!busy || wait > 0 || !/^1[0-9]{10}$/.test(phone)}
                    onClick={() => run("sms")}
                  >
                    {wait ? wait + " 秒后重发" : "获取验证码"}
                  </Button>
                )}
              </div>
              {warning && (
                <p role="alert" className="loginWarning">
                  {warning}
                </p>
              )}
              <p role="status">{note}</p>
              {challenge && (
                <div className="loginChallenge">
                  <button
                    type="button"
                    disabled={!!busy}
                    onClick={() => reloadFrame((k) => k + 1)}
                  >
                    <RefreshCw size={16} />
                    重新加载图形验证
                  </button>
                  <iframe
                    key={frameKey}
                    id="challenge"
                    title="霍曼短信安全验证"
                    sandbox="allow-scripts"
                    className="w-full h-80"
                    src={"/challenge.html#" + new URLSearchParams(challenge)}
                  />
                </div>
              )}
              <Button className="w-full h-12" disabled={!!busy}>
                {busy ? "正在请求…" : "登录并同步"}
                <ArrowRight />
              </Button>
              <small>
                <ShieldCheck size={16} />
                本地加密保存会话，不保存密码或验证码
              </small>
            </form>
          </div>
        )}
      </main>
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
