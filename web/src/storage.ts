// Some browsers deny access to the Storage property itself. Keep changes
// for this tab when the underlying store is unavailable or full.
function browserStore(name: "localStorage" | "sessionStorage") {
  const fallback = new Map<string, string>();
  return {
    get(key: string) {
      if (fallback.has(key)) return fallback.get(key);
      try {
        return window[name].getItem(key);
      } catch {
        return undefined;
      }
    },
    set(key: string, value: string) {
      try {
        window[name].setItem(key, value);
        fallback.delete(key);
      } catch {
        fallback.set(key, value);
      }
    },
  };
}

export const preferences = browserStore("localStorage");
export const tabStorage = browserStore("sessionStorage");
