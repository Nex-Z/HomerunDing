import { useEffect, useState } from "react";
import { Button } from "./components/ui/button";

export function SmsButton({
  nextSMS,
  disabled,
  send,
}: {
  nextSMS: string;
  disabled: boolean;
  send: () => void;
}) {
  const deadline = Date.parse(nextSMS) || 0;
  const [now, setNow] = useState(Date.now);
  const wait = Math.max(0, Math.ceil((deadline - now) / 1000));

  useEffect(() => {
    if (!wait) return;
    const timer = setTimeout(() => setNow(Date.now()), 1000);
    return () => clearTimeout(timer);
  }, [now, wait]);

  return (
    <Button
      variant="ghost"
      type="button"
      disabled={disabled || wait > 0}
      onClick={send}
    >
      {wait ? wait + " 秒后重发" : "获取验证码"}
    </Button>
  );
}
