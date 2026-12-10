import { CareRow } from "./care";
import { Confirm } from "./confirm";
import { Schedule } from "./meals";
import { OneTimePlans } from "./once";
import { useState, useEffect } from "react";
import {
  House,
  PawPrint,
  History,
  Settings2,
  Bell,
  RefreshCw,
  ChevronRight,
  ArrowLeft,
  LogOut,
  Clock3,
  TriangleAlert,
  Wifi,
  ChevronDown,
  CalendarDays,
  Box,
  Wrench,
  Info,
  ShieldCheck,
} from "lucide-react";
import type { State, Family, Device } from "./main";
import { Choice, Reports, Empty } from "./records";
import { Actions } from "./details";
import { Metrics } from "./metrics";
import { Bark } from "./bark";
import "./dashboard.css";
import "./interior.css";

const tabs = [
  ["home", "首页", House],
  ["pets", "宠物", PawPrint],
  ["activity", "记录", History],
  ["settings", "设置", Settings2],
] as const;
const blockedOutlet = (d: Device) =>
  d.Status === "1" && d.Settings?.OutPutSensorStatus === "Block";
const alerts = (d: Device) => [
  ...(blockedOutlet(d)
    ? [
        "出粮口传感器检测到遮挡，请检查食盆积粮和出粮口。遮挡期间，面板会拦截手动喂食和开启单次喂食。",
      ]
    : []),
  ...(d.Alerts || []),
  ...(d.Warnings || []),
];
function Art({ kind }: { kind: string }) {
  return <span className={"artwork " + kind} aria-hidden="true" />;
}
function Hero({
  title,
  sub,
  art = "mascot",
}: {
  title: string;
  sub: string;
  art?: string;
}) {
  return (
    <div className="sectionHero">
      <div>
        <h1>{title}</h1>
        <p>{sub}</p>
      </div>
      <Art kind={art} />
    </div>
  );
}
function Face({ index }: { index: number }) {
  return <span className={"face face" + (index % 4)} aria-hidden="true" />;
}
function DeviceView({
  d,
  f,
  full = false,
}: {
  d: Device;
  f: Family;
  full?: boolean;
}) {
  const s = d.Settings || {},
    box = d.Available?.includes("clean"),
    feed = d.Available?.includes("feed");
  const url = "#device/" + encodeURIComponent(d.Serial),
    warnings = alerts(d),
    alertLabel = blockedOutlet(d) ? "出粮口遮挡" : warnings.length + " 条提醒";
  const [tab, T] = useState(
    location.hash === url + "/care" ? "care" : "overview",
  );
  const sections: Record<string, string> = { overview: "概览" };
  if (feed) sections.plan = "喂食计划";
  else if (box && d.Product === "10" && d.ModelID === "18")
    sections.plan = "清理计划";
  sections.care = "维护";
  sections.settings = "设置";
  const switches = {
    lock: s.ChildLock ?? s.KeyLockStatus,
    ...(d.Product === "8" && d.ModelID === "3"
      ? { blockSensor: s.BlockSensorSwitch, outputSensor: s.OutputSensorSwitch }
      : {}),
    night: s.NightMode?.Switch,
    cleaning: s.AutoShovel?.Switch,
    sand: s.AutomaticSandAddingSwitch,
  };
  return (
    <article
      className={
        "machine " + (box ? "litter" : "feeder") + (full ? " full" : "")
      }
    >
      <a className="machineTop" href={url} aria-label={"查看" + d.Name}>
        <div className="machineCopy">
          <div className="location">
            <span className={d.Status === "1" ? "live" : "away"}>
              {d.Status === "1" ? "在线" : d.Status === "0" ? "离线" : "未知"}
            </span>
            {d.Room}
          </div>
          <h2>{d.Name || d.Model || "家庭设备"}</h2>
          {feed ? (
            <>
              <div className="measure">
                <strong>{d.Feed?.timer || "—"}</strong> / {d.Feed?.total || "—"}{" "}
                份
              </div>
              <p>今日计划出粮</p>
            </>
          ) : box ? (
            <>
              <div className="measure">
                <strong>{s.Today?.num ?? "—"}</strong> 次
              </div>
              <p>今日如厕</p>
            </>
          ) : null}
        </div>
        {box || feed ? (
          <Art kind={box ? "boxArt" : "feedArt"} />
        ) : (
          <Box size={64} />
        )}
      </a>
      <div className="machineBody">
        <div className="lineInfo">
          <Clock3 />
          {feed
            ? s.NextMealInfo?.Enable
              ? "下次 " +
                s.NextMealInfo.FeedTime +
                " · " +
                s.NextMealInfo.FeedSize +
                " 份"
              : "暂无下次喂食信息"
            : s.Today?.dateTime
              ? "最近如厕 " + s.Today.dateTime.slice(5, 16)
              : "暂无最近活动"}
          {warnings.length > 0 &&
            (full ? (
              <button className="alertCount" onClick={() => T("care")}>
                <TriangleAlert />
                {alertLabel}
              </button>
            ) : (
              <a className="alertCount" href="#alerts">
                <TriangleAlert />
                {alertLabel}
              </a>
            ))}
        </div>
        <Actions
          family={f.ID}
          subject={d.Serial}
          actions={d.Available}
          name={d.Name}
          switches={switches}
          litter={
            d.Product === "10" && d.ModelID === "18" ? s.LitterType : undefined
          }
          interval={
            d.Product === "10" && d.ModelID === "18" ? s.AutoShovel : undefined
          }
          tolerance={
            d.Product === "10" && d.ModelID === "18"
              ? s.WeightTolerance
              : undefined
          }
          weights={(f.Pets || []).map((name, i) => ({
            name,
            grams: Number(f.Profiles?.[i]?.WeightGrams),
          }))}
          sensors={s.Sensors}
          night={s.NightWindow}
          quick={!full}
          href={url}
          nav={
            full ? (
              <Choice label="设备栏目" items={sections} value={tab} set={T} />
            ) : null
          }
          showSettings={tab === "settings"}
          info={
            <>
              <h3>
                <Info />
                设备信息
              </h3>
              <Metrics s={s} />
              <small>设备编号 · 尾号 {d.Serial.slice(-6)}</small>
            </>
          }
        >
          {full && (
            <>
              {tab === "overview" && (
                <>
                  <div className="dailyPair">
                    {feed ? (
                      <>
                        <div>
                          今日手动出粮<b>{d.Feed?.manual || "—"} 份</b>
                        </div>
                        <div>
                          干燥剂
                          <b>
                            {s.Desiccant?.RemainingDays == null
                              ? "未知"
                              : s.Desiccant.RemainingDays > 0
                                ? s.Desiccant.RemainingDays + " 天"
                                : "需更换"}
                          </b>
                        </div>
                      </>
                    ) : box ? (
                      <>
                        <div>
                          今日平均停留
                          <b>
                            {s.Today?.num && s.Today.avgDuration != null
                              ? Math.round(s.Today.avgDuration) + " 秒"
                              : "暂无记录"}
                          </b>
                          {Number(s.Today?.avgDuration2) > 0 && (
                            <small>
                              昨日平均{" "}
                              {Math.round(Number(s.Today?.avgDuration2))} 秒
                            </small>
                          )}
                        </div>
                        <div>
                          清理间隔
                          <b>
                            {s.AutoShovel?.Switch
                              ? s.AutoShovel.time + " 分钟"
                              : s.AutoShovel
                                ? "自动清理关闭"
                                : "未知"}
                          </b>
                        </div>
                      </>
                    ) : null}
                  </div>
                  {feed && (
                    <div className="levels">
                      <div>
                        粮桶余量
                        <b>
                          {s.LackFood == null
                            ? "未知"
                            : s.LackFood
                              ? "不足"
                              : "充足"}
                        </b>
                      </div>
                      <div>
                        堵粮感应
                        <b>
                          {s.BlockSensorSwitch == null
                            ? "未知"
                            : s.BlockSensorSwitch
                              ? "开启"
                              : "关闭"}
                        </b>
                      </div>
                      <div>
                        出粮检测
                        <b>
                          {s.OutputSensorSwitch == null
                            ? "未知"
                            : s.OutputSensorSwitch
                              ? "开启"
                              : "关闭"}
                        </b>
                      </div>
                    </div>
                  )}
                  {box && (
                    <div className="levels">
                      {Object.entries({
                        Drum: "砂仓",
                        SandBucket: "补砂桶",
                        Dustbin: "集便箱空间",
                      }).map(([k, v]) => (
                        <div key={k}>
                          {v}
                          <b>
                            {d.Margin?.[k] == null
                              ? "未知"
                              : d.Margin[k]
                                ? "充足"
                                : "需检查"}
                          </b>
                        </div>
                      ))}
                    </div>
                  )}
                  <Reports family={f.ID} subject={d.Serial} box={box} />
                </>
              )}
              {sections.plan && (
                <div hidden={tab !== "plan"}>
                  {d.Plan?.length ||
                  (box && d.PlanEditable && Array.isArray(d.Plan)) ? (
                    <Schedule clean={!!box} d={d} family={f.ID} />
                  ) : (
                    <Empty>
                      {box
                        ? "暂时无法完整核对定时清理计划，请在官方 App 查看。"
                        : "暂无可读取的周期计划"}
                    </Empty>
                  )}
                  {(box || (d.Product === "8" && d.ModelID === "3")) && (
                    <OneTimePlans
                      key={d.Serial}
                      family={f.ID}
                      subject={d.Serial}
                      editable={!!d.PlanEditable}
                      value={s.OneTime}
                      clean={!!box}
                    />
                  )}
                </div>
              )}
              {tab === "care" && (
                <section className="care">
                  <h3>
                    <Wrench />
                    清洁与耗材
                  </h3>
                  {typeof s.LackFood === "boolean" && (
                    <div className="detailLine">
                      粮桶余量<b>{s.LackFood ? "不足" : "充足"}</b>
                    </div>
                  )}
                  {s.LitterType &&
                    (d.Product === "10" && d.ModelID === "18" ? (
                      <button
                        className="sensorLine"
                        onClick={() => T("settings")}
                      >
                        当前猫砂<span>{s.LitterType} · 去设置</span>
                      </button>
                    ) : (
                      <div className="detailLine">
                        当前猫砂<b>{s.LitterType}</b>
                      </div>
                    ))}
                  {s.Desiccant && (
                    <div className="detailLine">
                      干燥剂
                      <b>
                        {s.Desiccant.RemainingDays > 0
                          ? "剩余 " + s.Desiccant.RemainingDays + " 天"
                          : "需更换"}
                      </b>
                    </div>
                  )}
                  {d.Care?.map((item, i) => (
                    <CareRow
                      key={JSON.stringify([f.ID, d.Serial, item.Key, i])}
                      device={d.Name}
                      item={item}
                    />
                  ))}
                  <h3>
                    <Bell />
                    当前提醒
                  </h3>
                  {warnings.length ? (
                    warnings.map((x, i) => (
                      <p className="noticeLine" key={i}>
                        <TriangleAlert />
                        {x}
                      </p>
                    ))
                  ) : (
                    <Empty>暂无设备提醒</Empty>
                  )}
                </section>
              )}
            </>
          )}
        </Actions>
      </div>
    </article>
  );
}
export function Dashboard({
  state,
  busy,
  run,
  notice,
  notify,
  warning,
}: {
  state: State;
  busy: string;
  run: (path: string) => void;
  notice: boolean;
  notify: () => void;
  warning: string;
}) {
  const [route, R] = useState(location.hash.slice(1) || "home"),
    [family, F] = useState(() => {
      try {
        return localStorage.getItem("homerunding.family") || "";
      } catch {
        return "";
      }
    }),
    [filter, setFilter] = useState<{ family: string; room: string }>(),
    [selected, D] = useState("");
  useEffect(() => {
    const change = () => {
      R(location.hash.slice(1) || "home");
      window.scrollTo(0, 0);
    };
    addEventListener("hashchange", change);
    return () => removeEventListener("hashchange", change);
  }, []);
  const families = state.snapshot?.Families || [],
    f =
      families.find((x) => x.ID === family) ||
      families.find((x) => x.Devices?.length) ||
      families[0],
    devices = f?.Devices || [],
    pets = f?.Pets || [];
  const [page, id] = route.split("/"),
    active = page === "device" ? "home" : page === "pet" ? "pets" : page;
  const roomOf = (d: Device) => d.Room?.trim() || "";
  const rooms = [...new Set(devices.map(roomOf))];
  const room =
    rooms.length > 1 &&
    filter &&
    filter.family === f?.ID &&
    rooms.includes(filter.room)
      ? filter.room
      : null;
  const visible =
    room === null ? devices : devices.filter((d) => roomOf(d) === room);
  const device = devices.find((x) => encodeURIComponent(x.Serial) === id),
    pet = f?.PetIDs?.indexOf(id) ?? -1;
  const count = devices.reduce((n, d) => n + alerts(d).length, 0),
    online = devices.filter((d) => d.Status === "1").length;
  const current = devices.find((d) => d.Serial === selected) || devices[0];
  const date = new Date().toLocaleDateString("zh-CN", {
    month: "long",
    day: "numeric",
    weekday: "long",
    timeZone: "Asia/Shanghai",
  });
  const sync = state.snapshot
    ? new Date(state.snapshot.At).toLocaleTimeString("zh-CN", {
        hour: "2-digit",
        minute: "2-digit",
        hour12: false,
      })
    : "—";
  const back = (
    <a className="back" href={page === "pet" ? "#pets" : "#home"}>
      <ArrowLeft />
      返回{page === "pet" ? "宠物" : "首页"}
    </a>
  );
  const petGrid = (
    <div className="petGrid">
      {pets.map((name, i) => (
        <a key={f.PetIDs[i] || i} href={"#pet/" + f.PetIDs[i]}>
          <Face index={i} />
          <div>
            <b>{name || "未命名宠物"}</b>
            <small className="petAge">
              {f.Profiles?.[i]?.Age || "年龄未知"}
            </small>
            <small>
              {[
                f.Profiles?.[i]?.Sex,
                Number(f.Profiles?.[i]?.WeightGrams) > 0
                  ? Number(f.Profiles[i].WeightGrams) / 1000 + " kg"
                  : "",
              ]
                .filter(Boolean)
                .join(" · ")}
            </small>
          </div>
          <ChevronRight />
        </a>
      ))}
    </div>
  );
  return (
    <div className="shell">
      <header className="top">
        <div className="topInner">
          <a href="#home" className="wordmark">
            <Art kind="mascot" />
            HomerunDing
          </a>
          <nav aria-label="主导航">
            {tabs.map(([key, label, Icon]) => (
              <a
                key={key}
                href={"#" + key}
                aria-current={active === key ? "page" : undefined}
              >
                <Icon />
                {label}
              </a>
            ))}
          </nav>
          <div className="tools">
            <button
              aria-label="立即同步"
              title={"最近同步 " + sync}
              disabled={!!busy}
              onClick={() => run("sync")}
            >
              <RefreshCw className={busy ? "animate-spin" : ""} />
            </button>
            <a aria-label={count + " 条设备提醒"} href="#alerts">
              <Bell />
              {count > 0 && <sup>{count}</sup>}
            </a>
          </div>
        </div>
      </header>
      <main className="workspace">
        {warning && (
          <p role="alert" className="warn">
            {warning}
          </p>
        )}
        {families.length > 1 && (
          <label className="choose">
            切换家庭
            <select
              value={f.ID}
              onChange={(e) => {
                F(e.target.value);
                D("");
                setFilter(undefined);
                try {
                  localStorage.setItem("homerunding.family", e.target.value);
                } catch {
                  /* Storage may be disabled. Keep the in-memory selection. */
                }
                location.hash = "home";
              }}
            >
              {families.map((x) => (
                <option key={x.ID} value={x.ID}>
                  {x.Name} · {x.Devices?.length ?? 0} 台设备
                </option>
              ))}
            </select>
            <ChevronDown />
          </label>
        )}
        {page === "home" ? (
          <>
            <section className="welcome">
              <div>
                <span className="date">
                  <CalendarDays />
                  {date}
                </span>
                <h1>{f?.Name || "我的家庭"}</h1>
                <p>
                  {pets.length} 只宠物 <i /> {online} / {devices.length}{" "}
                  台设备在线
                </p>
              </div>
              <Art kind="familyArt" />
              <PawPrint className="print p1" />
              <PawPrint className="print p2" />
            </section>
            <div className="sectionTitle">
              <h2>我的设备</h2>
              <small>
                <Wifi />
                {busy ? "同步中…" : sync + " 已同步"}
              </small>
            </div>
            {rooms.length > 1 && (
              <div
                className="roomFilter"
                role="group"
                aria-label="按房间筛选设备"
              >
                {[null, ...rooms].map((r) => (
                  <button
                    key={JSON.stringify(r)}
                    aria-pressed={room === r}
                    onClick={() =>
                      setFilter(
                        r === null ? undefined : { family: f.ID, room: r },
                      )
                    }
                  >
                    {r === null ? "全部房间" : r || "未分配房间"}
                    <span>
                      {r === null
                        ? devices.length
                        : devices.filter((d) => roomOf(d) === r).length}
                    </span>
                  </button>
                ))}
              </div>
            )}
            <div className="machineGrid">
              {visible.map((d) => (
                <DeviceView key={d.Serial} d={d} f={f} />
              ))}
            </div>
            {!devices.length && <p>暂无设备，请确认家庭或刷新同步。</p>}
            {f?.Warnings?.map((x) => (
              <p key={x} className="warn">
                {x}
              </p>
            ))}
            <div className="sectionTitle">
              <h2>家里的小伙伴</h2>
              <a href="#pets">
                全部宠物
                <ChevronRight />
              </a>
            </div>
            {petGrid}
          </>
        ) : page === "device" && device ? (
          <div className="narrow">
            {back}
            <DeviceView key={device.Serial} full d={device} f={f} />
          </div>
        ) : page === "pets" ? (
          <>
            <Hero
              title="宠物档案"
              sub="查看体重、如厕和每日活动"
              art="familyArt"
            />
            {petGrid}
          </>
        ) : page === "pet" && pet >= 0 ? (
          <div className="narrow">
            {back}
            <article className="surface">
              <div className="profile">
                <Face index={pet} />
                <div>
                  <h1>{pets[pet]}</h1>
                  <p>
                    {[
                      f.Profiles?.[pet]?.Breed,
                      f.Profiles?.[pet]?.Sex,
                      f.Profiles?.[pet]?.Neuter,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </p>
                </div>
              </div>
              <dl className="petFacts">
                {Object.entries({
                  年龄: f.Profiles?.[pet]?.Age,
                  生日: f.Profiles?.[pet]?.Birthdate,
                  档案体重:
                    Number(f.Profiles?.[pet]?.WeightGrams) > 0
                      ? Number(f.Profiles[pet].WeightGrams) / 1000 + " kg"
                      : "",
                }).map(([label, value]) => (
                  <div key={label}>
                    <dt>{label}</dt>
                    <dd>{value || "未填写"}</dd>
                  </div>
                ))}
              </dl>
              {pets.length > 1 && (
                <div className="companions" aria-label="切换宠物">
                  {pets.map((name, i) => (
                    <a
                      key={f.PetIDs[i]}
                      href={"#pet/" + f.PetIDs[i]}
                      aria-current={i === pet ? "page" : undefined}
                    >
                      <Face index={i} />
                      {name}
                    </a>
                  ))}
                </div>
              )}

              <Reports
                key={id}
                family={f.ID}
                subject={id}
                pet
                devices={f.Devices ?? []}
                initial
              />
            </article>
          </div>
        ) : page === "activity" ? (
          <div className="narrow">
            <Hero
              title="活动记录"
              sub="按设备和日期回看家里的动态"
              art="familyArt"
            />
            <div className="seg">
              {devices.map((d) => (
                <button
                  key={d.Serial}
                  aria-pressed={current === d}
                  onClick={() => D(d.Serial)}
                >
                  <Art
                    kind={
                      d.Available?.includes("clean")
                        ? "boxArt"
                        : d.Available?.includes("feed")
                          ? "feedArt"
                          : "mascot"
                    }
                  />
                  {d.Name}
                </button>
              ))}
            </div>
            {current && (
              <article className="surface">
                <Reports
                  key={current.Serial}
                  family={f.ID}
                  subject={current.Serial}
                  box={current.Available?.includes("clean")}
                  initial
                />
              </article>
            )}
          </div>
        ) : page === "alerts" ? (
          <div className="narrow">
            {back}
            <Hero title="设备提醒" sub={count + " 条提醒待查看"} />
            {!count && <Empty>暂无提醒</Empty>}
            {devices
              .filter((d) => alerts(d).length)
              .map((d) => (
                <article className="surface reminders" key={d.Serial}>
                  <a href={"#device/" + encodeURIComponent(d.Serial) + "/care"}>
                    {d.Name}
                    <ChevronRight />
                  </a>
                  {alerts(d).map((x, i) => (
                    <p className="noticeLine" key={i}>
                      <TriangleAlert />
                      {x}
                    </p>
                  ))}
                </article>
              ))}
          </div>
        ) : page === "settings" ? (
          <div className="narrow">
            <Hero title="设置" sub="管理家庭通知与账号" />
            <Bark initial />
            <article className="surface preferences">
              <h3>
                <ShieldCheck />
                面板与账号
              </h3>
              <p>最近同步 {sync}</p>
              {"Notification" in window && (
                <button onClick={notify}>
                  <Bell />
                  {notice ? "关闭页面通知" : "开启页面通知"}
                </button>
              )}
              <Confirm
                title="退出霍曼账号"
                description="退出后会停止同步和通知。家庭成员需要重新登录才能继续使用面板。"
                accept={() => run("logout")}
              >
                <LogOut />
                退出霍曼账号
              </Confirm>
            </article>
          </div>
        ) : (
          back
        )}
      </main>
    </div>
  );
}
