import { useEffect, useState } from "react";
import type { State } from "./main";
import { preferences, tabStorage } from "./storage";

const enabled = () => preferences.get("notifications") === "yes";
const alertKey = "homerunding.activeAlerts";

function previousAlerts(): Set<string> {
  try {
    const stored = JSON.parse(tabStorage.get(alertKey) || "[]");
    if (Array.isArray(stored)) return new Set(stored);
  } catch {
    // A damaged checkpoint should never prevent the next update.
  }
  return new Set();
}

function notifyChanges(state: State) {
  if (!state.connected) {
    tabStorage.set(alertKey, "[]");
    return;
  }
  if (
    !state.snapshot ||
    !enabled() ||
    !("Notification" in window) ||
    Notification.permission !== "granted"
  )
    return;

  const active = new Map<string, string>();
  for (const family of state.snapshot.Families ?? []) {
    for (const device of family.Devices ?? []) {
      for (const alert of device.Alerts ?? []) {
        const id = JSON.stringify([family.ID, device.Serial, alert]);
        active.set(id, device.Name + " · " + alert);
      }
    }
  }
  const previous = previousAlerts();
  const added = [...active].filter(([id]) => !previous.has(id));
  if (added.length) {
    new Notification("霍曼设备提醒", {
      body: added.map(([, message]) => message).join("，"),
      tag: "homerunding",
    });
  }
  // Record only successful deliveries, and forget resolved alerts.
  tabStorage.set(alertKey, JSON.stringify([...active.keys()]));
}

export function usePanelStream(onError: (message: string) => void) {
  const [state, setState] = useState<State>();
  const [offline, setOffline] = useState(false);
  const [notifications, setNotifications] = useState(enabled);

  useEffect(() => {
    const stream = new EventSource("/api/stream");
    stream.onmessage = (event) => {
      const next: State = JSON.parse(event.data);
      setState(next);
      setOffline(false);
      try {
        notifyChanges(next);
      } catch {
        onError("当前浏览器无法显示通知");
      }
    };
    stream.onerror = () => setOffline(true);
    return () => stream.close();
  }, [onError]);

  async function toggleNotifications() {
    try {
      const on =
        !notifications &&
        (await Notification.requestPermission()) === "granted";
      setNotifications(on);
      preferences.set("notifications", on ? "yes" : "no");
      tabStorage.set(alertKey, "[]");
      if (!notifications && !on) onError("浏览器未允许通知");
      else onError("");
    } catch {
      onError("当前浏览器无法设置通知");
    }
  }

  return { state, setState, offline, notifications, toggleNotifications };
}
