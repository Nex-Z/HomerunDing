import { useEffect, useState } from "react";
import { Clock3, Wifi } from "lucide-react";

function elapsed(minutes: number) {
  if (minutes < 1) return "刚刚同步";
  if (minutes < 60) return minutes + " 分钟前同步";
  if (minutes < 1440) return Math.floor(minutes / 60) + " 小时前同步";
  return Math.floor(minutes / 1440) + " 天前同步";
}

export function SyncStatus({ at, syncing }: { at?: string; syncing: boolean }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const refresh = () => setNow(Date.now());
    refresh();
    const timer = setInterval(refresh, 15000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [at]);

  if (syncing)
    return (
      <small>
        <Wifi />
        同步中…
      </small>
    );
  if (!at || !Number.isFinite(Date.parse(at))) return <small>尚未同步</small>;
  const age = now - Date.parse(at);
  // Match the command freshness check in operations.go.
  const stale = age > 120000 || age < -15000;
  return (
    <small
      className={stale ? "staleSync" : undefined}
      title={new Date(at).toLocaleString("zh-CN")}
    >
      {stale ? <Clock3 /> : <Wifi />}
      {age < -15000 ? "请核对时间" : elapsed(Math.floor(age / 60000))}
    </small>
  );
}
