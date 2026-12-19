import { useEffect, useState } from "react";
import { checkHealth } from "../lib/api";

export function ServerBanner() {
  const [up, setUp] = useState<boolean | null>(null);

  useEffect(() => {
    let cancelled = false;
    const tick = async () => {
      const ok = await checkHealth();
      if (!cancelled) setUp(ok);
    };
    void tick();
    const id = window.setInterval(tick, 8000);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, []);

  if (up !== false) return null;

  return (
    <div className="border-b border-amber/30 bg-amber-soft px-4 py-2.5 text-center text-[13px] text-ink">
      Go API offline. Start it with{" "}
      <code className="rounded-[4px] bg-surface px-1.5 py-0.5 font-mono text-[12px]">
        go run ./cmd/agentpay serve
      </code>{" "}
      then refresh.
    </div>
  );
}
