import { useState, type ReactNode } from "react";
import { Check, Copy } from "lucide-react";

export function CodeTabs({
  tabs,
  response,
}: {
  tabs: { label: string; code: string }[];
  response?: string;
}) {
  const [active, setActive] = useState(0);
  const [copied, setCopied] = useState(false);
  const code = tabs[active]?.code ?? "";

  const copy = async () => {
    await navigator.clipboard.writeText(code);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1400);
  };

  return (
    <div className="overflow-hidden rounded-[6px] border border-hairline">
      <div className="flex items-center justify-between gap-2 border-b border-hairline bg-surface">
        <div className="flex min-w-0 flex-1 gap-0 overflow-x-auto">
          {tabs.map((t, i) => (
            <button
              key={t.label}
              type="button"
              onClick={() => setActive(i)}
              className={[
                "shrink-0 px-3 py-2 text-[12px] font-medium",
                active === i ? "border-b-2 border-ink text-ink" : "text-muted",
              ].join(" ")}
            >
              {t.label}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={() => void copy()}
          className="mr-2 inline-flex shrink-0 items-center gap-1 rounded-[4px] border border-hairline px-2 py-1 text-[11px] text-muted hover:text-ink"
        >
          {copied ? <Check className="h-3 w-3 text-accent" /> : <Copy className="h-3 w-3" />}
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <pre className="overflow-x-auto whitespace-pre-wrap break-words bg-code p-4 font-mono text-[12px] leading-relaxed text-[#d7dde3]">
        {code}
      </pre>
      {response ? (
        <>
          <div className="border-t border-[#2a323c] bg-code px-4 py-2 font-mono text-[10px] uppercase tracking-[0.1em] text-[#8b95a1]">
            Response
          </div>
          <pre className="overflow-x-auto whitespace-pre-wrap break-words bg-code px-4 pb-4 font-mono text-[12px] leading-relaxed text-[#d7dde3]">
            {response}
          </pre>
        </>
      ) : null}
    </div>
  );
}

export function CodeBlock({ code }: { code: string }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    await navigator.clipboard.writeText(code);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1400);
  };
  return (
    <div className="overflow-hidden rounded-[6px] border border-hairline">
      <div className="flex justify-end border-b border-hairline bg-surface px-2 py-1.5">
        <button
          type="button"
          onClick={() => void copy()}
          className="inline-flex items-center gap-1 rounded-[4px] border border-hairline px-2 py-1 text-[11px] text-muted hover:text-ink"
        >
          {copied ? <Check className="h-3 w-3 text-accent" /> : <Copy className="h-3 w-3" />}
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <pre className="overflow-x-auto whitespace-pre-wrap break-words bg-code p-4 font-mono text-[12px] leading-relaxed text-[#d7dde3]">
        {code}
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
