import { useCallback, useEffect, useMemo, useState } from "react";
import {
  ApiUnavailableError,
  approveNegotiation,
  createNegotiation,
  declineNegotiation,
  fetchScenarios,
  runNegotiation,
  stepNegotiation,
  verifyReceipt,
} from "../lib/api";
import {
  formatMoney,
  shortHash,
  type Mandate,
  type Negotiation,
  type Scenario,
  type Step,
} from "../lib/types";
import { Check, Pause, Play, RotateCcw, ShieldCheck, SkipForward, X } from "lucide-react";

type InspectorTab = "payload" | "checks" | "receipt";

const defaultMandate: Mandate = {
  sku: "WH-1000XM5",
  maxUnitPriceCents: 8500,
  autoApproveMaxCents: 8000,
  currency: "USD",
  quantity: 1,
  minWarrantyMonths: 12,
  maxShippingDays: 7,
  allowedAgentId: "buyer-demo-001",
};

export function Demo() {
  const [scenarios, setScenarios] = useState<Scenario[]>([]);
  const [scenarioId, setScenarioId] = useState("within-mandate");
  const [mandate, setMandate] = useState<Mandate>(defaultMandate);
  const [negotiation, setNegotiation] = useState<Negotiation | null>(null);
  const [selectedStep, setSelectedStep] = useState<number>(0);
  const [tab, setTab] = useState<InspectorTab>("payload");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [verifyResult, setVerifyResult] = useState<{ valid: boolean; hash: string } | null>(null);
  const [offline, setOffline] = useState(false);

  useEffect(() => {
    void (async () => {
      try {
        const res = await fetchScenarios();
        setScenarios(res.scenarios);
        setOffline(false);
        const first = res.scenarios.find((s) => s.id === "within-mandate") ?? res.scenarios[0];
        if (first) {
          setScenarioId(first.id);
          setMandate({ ...defaultMandate, ...first.mandate });
        }
      } catch (e) {
        setOffline(e instanceof ApiUnavailableError);
        setError(e instanceof Error ? e.message : "Failed to load scenarios");
      }
    })();
  }, []);

  const activeStep: Step | undefined = useMemo(() => {
    if (!negotiation?.steps?.length) return undefined;
    const idx = Math.min(selectedStep, negotiation.steps.length - 1);
    return negotiation.steps[idx];
  }, [negotiation, selectedStep]);

  const start = useCallback(async () => {
    setBusy(true);
    setError(null);
    setVerifyResult(null);
    try {
      const n = await createNegotiation({
        scenarioId,
        mandate: {
          maxUnitPriceCents: mandate.maxUnitPriceCents,
          autoApproveMaxCents: mandate.autoApproveMaxCents,
          minWarrantyMonths: mandate.minWarrantyMonths,
          maxShippingDays: mandate.maxShippingDays,
        },
        autoRun: false,
      });
      setNegotiation(n);
      setSelectedStep(Math.max(0, n.steps.length - 1));
      setOffline(false);
    } catch (e) {
      setOffline(e instanceof ApiUnavailableError);
      setError(e instanceof Error ? e.message : "Failed to start");
    } finally {
      setBusy(false);
    }
  }, [scenarioId, mandate]);

  const onScenario = (id: string) => {
    setScenarioId(id);
    const sc = scenarios.find((s) => s.id === id);
    if (sc) setMandate({ ...defaultMandate, ...sc.mandate });
  };

  const next = async () => {
    if (!negotiation) return;
    setBusy(true);
    setError(null);
    try {
      const n = await stepNegotiation(negotiation.id);
      setNegotiation(n);
      setSelectedStep(Math.max(0, n.steps.length - 1));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Step failed");
    } finally {
      setBusy(false);
    }
  };

  const play = async () => {
    if (!negotiation) {
      await start();
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const n = await runNegotiation(negotiation.id);
      setNegotiation(n);
      setSelectedStep(Math.max(0, n.steps.length - 1));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Run failed");
    } finally {
      setBusy(false);
    }
  };

  const approve = async () => {
    if (!negotiation) return;
    setBusy(true);
    try {
      const n = await approveNegotiation(negotiation.id);
      setNegotiation(n);
      setSelectedStep(Math.max(0, n.steps.length - 1));
      setTab("receipt");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Approve failed");
    } finally {
      setBusy(false);
    }
  };

  const decline = async () => {
    if (!negotiation) return;
    setBusy(true);
    try {
      const n = await declineNegotiation(negotiation.id);
      setNegotiation(n);
      setSelectedStep(Math.max(0, n.steps.length - 1));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Decline failed");
    } finally {
      setBusy(false);
    }
  };

  const verify = async () => {
    if (!negotiation?.receipt) return;
    setBusy(true);
    try {
      const res = await verifyReceipt(negotiation.receipt);
      setVerifyResult({ valid: res.valid, hash: res.computedHash });
      setTab("receipt");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Verify failed");
    } finally {
      setBusy(false);
    }
  };

  const statusTone = (status?: string) => {
    switch (status) {
      case "completed":
        return "bg-accent-soft text-accent";
      case "approval_required":
        return "bg-amber-soft text-amber";
      case "rejected":
      case "declined":
        return "bg-crimson-soft text-crimson";
      default:
        return "bg-canvas text-muted";
    }
  };

  return (
    <main className="mx-auto max-w-[1400px] px-4 py-8 sm:px-6">
      <div className="mb-6 flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-muted">Live Demo</p>
          <h1 className="mt-1 text-[1.75rem] font-semibold tracking-tight">Negotiation workbench</h1>
          <p className="mt-1 max-w-2xl text-[14px] text-muted">
            Driven by the Go engine over <code className="font-mono text-[12px]">/v1</code>. Step through
            offers, policy checks, human consent, scoped tokens, and receipt verification.
          </p>
        </div>
        {negotiation && (
          <span
            className={`inline-flex w-fit rounded-[5px] px-2.5 py-1 font-mono text-[11px] uppercase tracking-wide ${statusTone(negotiation.status)}`}
          >
            {negotiation.status}
          </span>
        )}
      </div>

      {offline && (
        <div className="mb-4 rounded-[5px] border border-amber/40 bg-amber-soft px-4 py-3 text-[13px]">
          API offline — run{" "}
          <code className="rounded bg-surface px-1.5 py-0.5 font-mono text-[12px]">
            go run ./cmd/agentpay serve
          </code>
        </div>
      )}
      {error && (
        <div className="mb-4 rounded-[5px] border border-crimson/30 bg-crimson-soft px-4 py-3 text-[13px] text-crimson">
          {error}
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[280px_minmax(0,1fr)_340px]">
        {/* Left: scenarios + mandate */}
        <aside className="surface flex min-w-0 flex-col rounded-[6px]">
          <div className="border-b border-hairline px-4 py-3">
            <h2 className="text-[13px] font-semibold">Scenario presets</h2>
          </div>
          <div className="flex flex-col gap-1 p-2">
            {(scenarios.length
              ? scenarios
              : [
                  {
                    id: "within-mandate",
                    name: "Within mandate — auto-pay",
                    description: "",
                    expectedOutcome: "",
                    mandate: defaultMandate,
                    buyerAgentId: "buyer-demo-001",
                  },
                ]
            ).map((sc) => (
              <button
                key={sc.id}
                type="button"
                onClick={() => onScenario(sc.id)}
                className={[
                  "rounded-[5px] px-3 py-2.5 text-left transition-colors",
                  scenarioId === sc.id ? "bg-ink text-canvas" : "hover:bg-canvas text-ink",
                ].join(" ")}
              >
                <div className="text-[13px] font-medium leading-snug">{sc.name}</div>
                {sc.description ? (
                  <div
                    className={[
                      "mt-1 text-[11px] leading-snug",
                      scenarioId === sc.id ? "text-canvas/70" : "text-muted",
                    ].join(" ")}
                  >
                    {sc.description}
                  </div>
                ) : null}
              </button>
            ))}
          </div>

          <div className="mt-auto border-t border-hairline px-4 py-3">
            <h3 className="mb-3 text-[12px] font-semibold uppercase tracking-wide text-muted">
              Mandate
            </h3>
            <div className="grid gap-3">
              <Field
                label="Max price (¢)"
                value={mandate.maxUnitPriceCents}
                onChange={(v) => setMandate((m) => ({ ...m, maxUnitPriceCents: v }))}
              />
              <Field
                label="Auto-approve (¢)"
                value={mandate.autoApproveMaxCents}
                onChange={(v) => setMandate((m) => ({ ...m, autoApproveMaxCents: v }))}
              />
              <Field
                label="Min warranty (mo)"
                value={mandate.minWarrantyMonths}
                onChange={(v) => setMandate((m) => ({ ...m, minWarrantyMonths: v }))}
              />
              <Field
                label="Max shipping (days)"
                value={mandate.maxShippingDays ?? 7}
                onChange={(v) => setMandate((m) => ({ ...m, maxShippingDays: v }))}
              />
            </div>
            <button
              type="button"
              disabled={busy}
              onClick={() => void start()}
              className="mt-4 flex w-full items-center justify-center gap-2 rounded-[5px] bg-accent px-3 py-2 text-[13px] font-medium text-white disabled:opacity-60"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              Start / Reset
            </button>
          </div>
        </aside>

        {/* Center: timeline */}
        <section className="surface flex min-h-[420px] min-w-0 flex-col rounded-[6px] lg:min-h-[560px]">
          <div className="flex flex-wrap items-center gap-2 border-b border-hairline px-4 py-3">
            <button
              type="button"
              disabled={busy}
              onClick={() => void play()}
              className="inline-flex items-center gap-1.5 rounded-[5px] bg-ink px-3 py-1.5 text-[12px] font-medium text-canvas disabled:opacity-50"
            >
              {negotiation?.status === "approval_required" ? (
                <Pause className="h-3.5 w-3.5" />
              ) : (
                <Play className="h-3.5 w-3.5" />
              )}
              Play
            </button>
            <button
              type="button"
              disabled={busy || !negotiation || negotiation.status === "approval_required"}
              onClick={() => void next()}
              className="inline-flex items-center gap-1.5 rounded-[5px] border border-hairline bg-surface px-3 py-1.5 text-[12px] font-medium disabled:opacity-50"
            >
              <SkipForward className="h-3.5 w-3.5" />
              Next step
            </button>
            {negotiation?.status === "approval_required" && (
              <>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void approve()}
                  className="inline-flex items-center gap-1.5 rounded-[5px] bg-accent px-3 py-1.5 text-[12px] font-medium text-white"
                >
                  <Check className="h-3.5 w-3.5" />
                  Approve
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void decline()}
                  className="inline-flex items-center gap-1.5 rounded-[5px] bg-crimson px-3 py-1.5 text-[12px] font-medium text-white"
                >
                  <X className="h-3.5 w-3.5" />
                  Decline
                </button>
              </>
            )}
            {negotiation?.id && (
              <span className="ml-auto font-mono text-[11px] text-muted">{negotiation.id}</span>
            )}
          </div>

          <div className="flex-1 overflow-y-auto p-4">
            {!negotiation ? (
              <div className="flex h-full min-h-[320px] flex-col items-center justify-center text-center">
                <p className="text-[14px] text-muted">
                  Choose a scenario and press <strong className="font-medium text-ink">Start</strong> or{" "}
                  <strong className="font-medium text-ink">Play</strong>.
                </p>
              </div>
            ) : (
              <ol className="space-y-2">
                {negotiation.steps.map((step) => {
                  const active = step.index === activeStep?.index;
                  return (
                    <li key={`${step.index}-${step.kind}`}>
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedStep(step.index);
                          if (step.checks?.length) setTab("checks");
                          else if (step.kind === "receipt" || step.kind === "payment_minted")
                            setTab("receipt");
                          else setTab("payload");
                        }}
                        className={[
                          "motion-safe-fade w-full rounded-[5px] border px-3 py-2.5 text-left transition-colors",
                          active
                            ? "border-ink bg-canvas"
                            : "border-transparent hover:border-hairline hover:bg-canvas/60",
                        ].join(" ")}
                      >
                        <div className="flex items-start gap-3">
                          <span className="mt-0.5 font-mono text-[11px] tabular text-muted">
                            {String(step.index).padStart(2, "0")}
                          </span>
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-mono text-[10px] uppercase tracking-wide text-muted">
                                {step.kind}
                              </span>
                              {step.merchantName && (
                                <span className="text-[11px] text-muted">· {step.merchantName}</span>
                              )}
                            </div>
                            <div className="mt-0.5 text-[13px] font-medium leading-snug">
                              {step.summary}
                            </div>
                            {step.detail && (
                              <div className="mt-1 text-[12px] leading-snug text-muted">{step.detail}</div>
                            )}
                          </div>
                          {step.terms && (
                            <span className="font-mono text-[12px] tabular text-ink">
                              {formatMoney(step.terms.unitPriceCents)}
                            </span>
                          )}
                        </div>
                      </button>
                    </li>
                  );
                })}
              </ol>
            )}
          </div>

          {negotiation?.plainEnglish && (
            <div className="border-t border-hairline bg-canvas px-4 py-3 text-[13px] leading-relaxed text-ink">
              <span className="font-mono text-[10px] uppercase tracking-wide text-muted">
                What just happened
              </span>
              <p className="mt-1">{negotiation.plainEnglish}</p>
            </div>
          )}
        </section>

        {/* Right: inspector */}
        <aside className="surface flex min-h-[320px] min-w-0 flex-col rounded-[6px] lg:min-h-[560px]">
          <div className="flex border-b border-hairline">
            {(
              [
                ["payload", "Payload JSON"],
                ["checks", "Policy Checks"],
                ["receipt", "Receipt & Token"],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                onClick={() => setTab(id)}
                className={[
                  "flex-1 px-2 py-3 text-[11px] font-medium sm:text-[12px]",
                  tab === id
                    ? "border-b-2 border-ink text-ink"
                    : "border-b-2 border-transparent text-muted hover:text-ink",
                ].join(" ")}
              >
                {label}
              </button>
            ))}
          </div>

          <div className="flex-1 overflow-auto p-3">
            {tab === "payload" && (
              <pre className="overflow-x-auto rounded-[5px] bg-code p-3 font-mono text-[11px] leading-relaxed text-[#d7dde3]">
                {JSON.stringify(
                  activeStep?.act ??
                    activeStep?.payload ??
                    activeStep ??
                    { hint: "Select a step" },
                  null,
                  2,
                )}
              </pre>
            )}

            {tab === "checks" && (
              <div className="space-y-2">
                {(activeStep?.checks?.length
                  ? activeStep.checks
                  : negotiation?.steps?.flatMap((s) => s.checks ?? []).slice(-8)
                )?.length ? (
                  (activeStep?.checks?.length
                    ? activeStep.checks
                    : negotiation!.steps.flatMap((s) => s.checks ?? []).slice(-8)
                  ).map((c) => (
                    <div
                      key={`${c.rule}-${c.detail}`}
                      className="flex items-start gap-2 rounded-[5px] border border-hairline px-3 py-2"
                    >
                      <span
                        className={[
                          "mt-0.5 inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-[10px] font-bold text-white",
                          c.passed ? "bg-accent" : "bg-crimson",
                        ].join(" ")}
                      >
                        {c.passed ? "✓" : "!"}
                      </span>
                      <div>
                        <div className="font-mono text-[12px] font-medium">{c.rule}</div>
                        <div className="text-[12px] text-muted">{c.detail}</div>
                      </div>
                    </div>
                  ))
                ) : (
                  <p className="text-[13px] text-muted">Policy checks appear after a mandate evaluation.</p>
                )}
              </div>
            )}

            {tab === "receipt" && (
              <div className="space-y-3">
                {negotiation?.payment ? (
                  <div className="rounded-[5px] border border-hairline p-3">
                    <div className="font-mono text-[10px] uppercase tracking-wide text-muted">
                      Scoped token
                    </div>
                    <div className="mt-1 break-all font-mono text-[13px] font-medium text-accent">
                      {negotiation.payment.token}
                    </div>
                    <div className="mt-2 grid grid-cols-2 gap-2 text-[12px]">
                      <div>
                        <div className="text-muted">Amount</div>
                        <div className="font-mono tabular">
                          {formatMoney(negotiation.payment.amountCents)}
                        </div>
                      </div>
                      <div>
                        <div className="text-muted">Status</div>
                        <div className="font-mono">{negotiation.payment.status}</div>
                      </div>
                    </div>
                  </div>
                ) : (
                  <p className="text-[13px] text-muted">Token appears after payment authorization.</p>
                )}

                {negotiation?.receipt && (
                  <div className="rounded-[5px] border border-hairline p-3">
                    <div className="font-mono text-[10px] uppercase tracking-wide text-muted">
                      Receipt hash
                    </div>
                    <div className="mt-1 break-all font-mono text-[11px]">
                      {negotiation.receipt.receiptHash}
                    </div>
                    <div className="mt-2 text-[12px] text-muted">
                      Deal {shortHash(negotiation.receipt.dealHash)}
                    </div>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void verify()}
                      className="mt-3 inline-flex items-center gap-1.5 rounded-[5px] border border-hairline bg-surface px-3 py-1.5 text-[12px] font-medium hover:bg-canvas"
                    >
                      <ShieldCheck className="h-3.5 w-3.5 text-accent" />
                      Verify SHA-256 Hash
                    </button>
                    {verifyResult && (
                      <div
                        className={[
                          "mt-2 rounded-[5px] px-2.5 py-2 text-[12px]",
                          verifyResult.valid
                            ? "bg-accent-soft text-accent"
                            : "bg-crimson-soft text-crimson",
                        ].join(" ")}
                      >
                        {verifyResult.valid
                          ? `Valid — recomputed ${shortHash(verifyResult.hash)}`
                          : `Mismatch — computed ${shortHash(verifyResult.hash)}`}
                      </div>
                    )}
                  </div>
                )}
              </div>
            )}
          </div>
        </aside>
      </div>
    </main>
  );
}

function Field({
  label,
  value,
  onChange,
}: {
  label: string;
  value: number;
  onChange: (v: number) => void;
}) {
  return (
    <label className="block">
      <span className="font-mono text-[10px] uppercase tracking-wide text-muted">{label}</span>
      <input
        type="number"
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        className="mt-1 w-full rounded-[5px] border border-hairline bg-surface px-2.5 py-1.5 font-mono text-[13px] tabular outline-none focus:border-ink"
      />
    </label>
  );
}
