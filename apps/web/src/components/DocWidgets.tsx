import { useState, type ReactNode } from "react";

export function CodeTabs({ tabs }: { tabs: { label: string; code: string }[] }) {
  const [active, setActive] = useState(0);
  return (
    <div className="overflow-hidden rounded-[6px] border border-hairline">
      <div className="flex gap-0 border-b border-hairline bg-surface">
        {tabs.map((t, i) => (
          <button
            key={t.label}
            type="button"
            onClick={() => setActive(i)}
            className={[
              "px-3 py-2 text-[12px] font-medium",
              active === i ? "border-b-2 border-ink text-ink" : "text-muted",
            ].join(" ")}
          >
            {t.label}
          </button>
        ))}
      </div>
      <pre className="overflow-x-auto bg-code p-4 font-mono text-[12px] leading-relaxed text-[#d7dde3]">
        {tabs[active]?.code}
      </pre>
    </div>
  );
}

export function Callout({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-[5px] border border-hairline bg-accent-soft/50 px-4 py-3 text-[13px] text-ink">
      {children}
    </div>
  );
}
