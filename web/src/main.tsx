import "./style.css";
import { usePanelStream } from "./panel-stream";
import { SmsButton } from "./sms-button";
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
  const [visible, setVisible] = useState(false);
  const [frameKey, setFrameKey] = useState(0);
  const [phone, setPhone] = useState(""),
    [email, setEmail] = useState(""),
    [value, setValue] = useState(""),
    [mode, setMode] = useState("sms"),
    [busy, setBusy] = useState(""),
    [error, setError] = useState(""),
    [note, setNote] = useState("");
  const {
    state: panel,
    setState: setPanel,
    offline,
    notifications,
    toggleNotifications,
  } = usePanelStream(setError);
  const [challenge, setChallenge] = useState<Record<string, string>>();
  useEffect(() => {
    if (!panel?.connected) return;
    setPhone("");
    setEmail("");
    setValue("");
    setVisible(false);
    setChallenge(undefined);
    setNote("");
    setError("");
  }, [panel?.connected]);
  useEffect(() => {
    if (challenge)
      document
        .querySelector(".loginChallenge")
        ?.scrollIntoView({ block: "nearest", behavior: "instant" });
  }, [challenge, frameKey]);
  useEffect(() => {
    if (!challenge) return;
    const expiry = setTimeout(() => {
      setChallenge(undefined);
      setNote("");
      setError("图形验证已过期，请重新获取验证码。");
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
    setBusy(path);
    setError("");
    setNote("");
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
        setFrameKey((k) => k + 1);
        setChallenge(data.challenge as Record<string, string>);
        setNote("请完成图形验证后接收短信。");
        return;
      }
      setChallenge(undefined);
      setPanel(data);
      if (path === "sms") setNote("短信请求已提交，请查看手机。");
      else setValue("");
      if (path === "logout") setPhone("");
    } catch (e) {
      setChallenge(undefined);
      setError(e instanceof Error ? e.message : "操作失败");
    } finally {
      sending.current = false;
      setBusy("");
    }
  }
  const warning = offline
    ? "与本地服务断开，正在重连。"
    : error || panel?.problem || "";
  if (panel?.connected)
    return (
      <Dashboard
        state={panel}
        busy={busy}
        run={run}
        warning={warning}
        notice={notifications}
        notify={toggleNotifications}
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
        {!panel && warning && (
          <p role="alert" className="warn">
            {warning}
          </p>
        )}
        {!panel ? (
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
                  手机保留主账号。在霍曼 App「我的 →
                  家庭共享」中邀请另一个账号。只查看可选普通成员，需要控制设备可选管理员（也能管理成员）。用新账号接受邀请后，在这里登录新账号。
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
                      setChallenge(undefined);
                      setVisible(false);
                      setMode(m);
                      setValue("");
                      setError("");
                      setNote("");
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
                        setVisible(false);
                        setError("");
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
                        setChallenge(undefined);
                        setPhone(mainlandPhone(e.target.value));
                        if (mode === "sms") setValue("");
                        setVisible(false);
                        setError("");
                        setNote("");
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
                    setValue(
                      mode === "sms"
                        ? e.target.value.normalize("NFKC").replace(/\s/g, "")
                        : e.target.value,
                    );
                    setError("");
                  }}
                />
                {mode !== "sms" && (
                  <button
                    className="revealSecret"
                    aria-label={visible ? "隐藏密码" : "显示密码"}
                    type="button"
                    onClick={() => setVisible(!visible)}
                  >
                    {visible ? <EyeOff size={19} /> : <Eye size={19} />}
                  </button>
                )}
                {mode === "sms" && (
                  <SmsButton
                    key={panel.nextSMS}
                    nextSMS={panel.nextSMS}
                    disabled={!!busy || !/^1[0-9]{10}$/.test(phone)}
                    send={() => run("sms")}
                  />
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
                    onClick={() => setFrameKey((k) => k + 1)}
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
