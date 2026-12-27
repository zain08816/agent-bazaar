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
    <div className="overflow-hidden rounded-[5px] border border-bg2 shadow-[inset_0_2px_8px_rgba(0,0,0,0.45)]">
      <div className="flex items-center justify-between gap-2 border-b border-bg2 bg-bg0s">
        <div className="flex min-w-0 flex-1 gap-0 overflow-x-auto">
          {tabs.map((t, i) => (
            <button
              key={t.label}
              type="button"
              onClick={() => setActive(i)}
              className={[
                "shrink-0 px-3 py-2 text-[12px] font-medium",
                active === i
                  ? "border-b-2 border-brass text-brass-bright"
                  : "text-fg4 hover:text-fg2",
              ].join(" ")}
            >
              {t.label}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={() => void copy()}
          className="btn-timber mr-2 inline-flex shrink-0 items-center gap-1 rounded-[4px] px-2 py-1 text-[11px]"
        >
          {copied ? <Check className="h-3 w-3 text-moss-bright" /> : <Copy className="h-3 w-3" />}
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <pre className="overflow-x-auto whitespace-pre-wrap break-words bg-bg0h p-4 font-mono text-[12px] leading-relaxed text-fg2">
        {code}
      </pre>
      {response ? (
        <>
          <div className="border-t border-bg2 bg-bg0 px-4 py-2 font-mono text-[10px] uppercase tracking-[0.12em] text-brass">
            Response
          </div>
          <pre className="overflow-x-auto whitespace-pre-wrap break-words bg-bg0h px-4 pb-4 font-mono text-[12px] leading-relaxed text-fg2">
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
    <div className="overflow-hidden rounded-[5px] border border-bg2 shadow-[inset_0_2px_8px_rgba(0,0,0,0.45)]">
      <div className="flex justify-end border-b border-bg2 bg-bg0s px-2 py-1.5">
        <button
          type="button"
          onClick={() => void copy()}
          className="btn-timber inline-flex items-center gap-1 rounded-[4px] px-2 py-1 text-[11px]"
        >
          {copied ? <Check className="h-3 w-3 text-moss-bright" /> : <Copy className="h-3 w-3" />}
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <pre className="overflow-x-auto whitespace-pre-wrap break-words bg-bg0h p-4 font-mono text-[12px] leading-relaxed text-fg2">
        {code}
      </pre>
    </div>
  );
}

export function Callout({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-[5px] border border-brass/40 bg-bg1 px-4 py-3 text-[13px] text-fg2 shadow-[inset_1px_1px_0_rgba(251,241,199,0.06)]">
      {children}
    </div>
  );
}
