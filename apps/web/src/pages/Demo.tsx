import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ApiUnavailableError,
  approveNegotiation,
  createNegotiation,
  declineNegotiation,
  fetchMerchants,
  fetchScenarios,
  stepNegotiation,
  verifyDeal,
} from "../lib/api";
import {
  formatMoney,
  shortHash,
  type Mandate,
  type Merchant,
  type Negotiation,
  type Scenario,
  type Step,
} from "../lib/types";
import { Check, Pause, Play, RotateCcw, ShieldCheck, SkipForward, X } from "lucide-react";

type InspectorTab = "payload" | "checks" | "deal";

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

function stepDetail(step: Step): string | undefined {
  if (!step.detail) return undefined;
  if (step.detail.trim() === step.summary.trim()) return undefined;
  return step.detail;
}

type StallState = "idle" | "bidding" | "shortlisted" | "winner";

function stallStates(n: Negotiation | null, merchants: Merchant[], sku: string) {
  const wanted = n?.mandate.sku ?? sku;
  return merchants.filter((m) => m.catalog.some((p) => p.sku === wanted)).map((m) => {
    let state: StallState = "idle";
    const product = m.catalog.find((p) => p.sku === wanted);
    let price: number | undefined = product?.listUnitPriceCents;
    if (n) {
      const related = n.steps.filter((s) => s.merchantId === m.agentId);
      const isWinnerMerchant = n.winnerMerchantId === m.agentId;
      if (isWinnerMerchant && n.deal) {
        state = "winner";
      } else if (
        related.some((s) => s.kind === "quote" || s.kind === "accept" || s.kind === "select_winner") ||
        isWinnerMerchant
      ) {
        state = "shortlisted";
      } else if (related.some((s) => s.kind === "offer" || s.kind === "counteroffer")) {
        state = "bidding";
      }

      const lastWithPrice = [...related].reverse().find((s) => s.terms?.unitPriceCents != null);
      if (lastWithPrice?.terms) price = lastWithPrice.terms.unitPriceCents;
      if (isWinnerMerchant && n.winnerTerms) {
        price = n.winnerTerms.unitPriceCents;
      }
    }
    return { merchant: m, state, price, product };
  });
}

export function Demo() {
  const [scenarios, setScenarios] = useState<Scenario[]>([]);
  const [merchants, setMerchants] = useState<Merchant[]>([]);
  const [scenarioId, setScenarioId] = useState("within-mandate");
  const [mandate, setMandate] = useState<Mandate>(defaultMandate);
  const [negotiation, setNegotiation] = useState<Negotiation | null>(null);
  const [selectedStep, setSelectedStep] = useState<number>(0);
  const [tab, setTab] = useState<InspectorTab>("payload");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [verifyResult, setVerifyResult] = useState<{ valid: boolean; hash: string } | null>(null);
  const [offline, setOffline] = useState(false);
  const playTimer = useRef<number | null>(null);
  const negotiationRef = useRef<Negotiation | null>(null);

  useEffect(() => {
    negotiationRef.current = negotiation;
  }, [negotiation]);

  useEffect(() => {
    void (async () => {
      try {
        const [sc, mer] = await Promise.all([fetchScenarios(), fetchMerchants()]);
        setScenarios(sc.scenarios);
        setMerchants(mer.merchants);
        setOffline(false);
        const first = sc.scenarios.find((s) => s.id === "within-mandate") ?? sc.scenarios[0];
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

  useEffect(() => {
    if (negotiation?.status === "approval_required") {
      setTab("checks");
      setPlaying(false);
      if (playTimer.current) {
        window.clearInterval(playTimer.current);
        playTimer.current = null;
      }
    }
  }, [negotiation?.status]);

  useEffect(() => {
    return () => {
      if (playTimer.current) window.clearInterval(playTimer.current);
    };
  }, []);

  const activeStep: Step | undefined = useMemo(() => {
    if (!negotiation?.steps?.length) return undefined;
    const idx = Math.min(selectedStep, negotiation.steps.length - 1);
    return negotiation.steps[idx];
  }, [negotiation, selectedStep]);

  const stalls = useMemo(
    () => stallStates(negotiation, merchants, mandate.sku),
    [negotiation, merchants, mandate.sku],
  );

  const applyNegotiation = useCallback((n: Negotiation) => {
    setNegotiation(n);
    setSelectedStep(Math.max(0, n.steps.length - 1));
    if (n.status === "approval_required") setTab("checks");
    if (n.status === "completed") setTab("deal");
  }, []);

  const start = useCallback(async (): Promise<Negotiation | null> => {
    setBusy(true);
    setError(null);
    setVerifyResult(null);
    setPlaying(false);
    if (playTimer.current) {
      window.clearInterval(playTimer.current);
      playTimer.current = null;
    }
    try {
      const n = await createNegotiation(
        scenarioId === "custom"
          ? { mandate, autoRun: false }
          : {
              scenarioId,
              mandate: {
                sku: mandate.sku,
                quantity: mandate.quantity,
                currency: mandate.currency,
                maxUnitPriceCents: mandate.maxUnitPriceCents,
                autoApproveMaxCents: mandate.autoApproveMaxCents,
                minWarrantyMonths: mandate.minWarrantyMonths,
                maxShippingDays: mandate.maxShippingDays,
              },
              autoRun: false,
            },
      );
      applyNegotiation(n);
      negotiationRef.current = n;
      setTab("payload");
      setOffline(false);
      return n;
    } catch (e) {
      setOffline(e instanceof ApiUnavailableError);
      setError(e instanceof Error ? e.message : "Failed to start");
      return null;
    } finally {
      setBusy(false);
    }
  }, [scenarioId, mandate, applyNegotiation]);

  const onScenario = (id: string) => {
    setScenarioId(id);
    const sc = scenarios.find((s) => s.id === id);
    if (sc) setMandate({ ...defaultMandate, ...sc.mandate });
    if (id === "custom") {
      setMandate((m) => ({ ...m, allowedAgentId: undefined, expiresAt: undefined, category: undefined }));
    }
  };

  const next = useCallback(async () => {
    const current = negotiationRef.current;
    if (!current) return null;
    if (
      current.status === "approval_required" ||
      current.status === "completed" ||
      current.status === "rejected" ||
      current.status === "declined"
    ) {
      setPlaying(false);
      return current;
    }
    setBusy(true);
    setError(null);
    try {
      const n = await stepNegotiation(current.id);
      applyNegotiation(n);
      if (
        n.status === "approval_required" ||
        n.status === "completed" ||
        n.status === "rejected" ||
        n.status === "declined"
      ) {
        setPlaying(false);
        if (playTimer.current) {
          window.clearInterval(playTimer.current);
          playTimer.current = null;
        }
      }
      return n;
    } catch (e) {
      setError(e instanceof Error ? e.message : "Step failed");
      setPlaying(false);
      if (playTimer.current) {
        window.clearInterval(playTimer.current);
        playTimer.current = null;
      }
      return null;
    } finally {
      setBusy(false);
    }
  }, [applyNegotiation]);

  const stopPlay = useCallback(() => {
    setPlaying(false);
    if (playTimer.current) {
      window.clearInterval(playTimer.current);
      playTimer.current = null;
    }
  }, []);

  const play = async () => {
    if (playing) {
      stopPlay();
      return;
    }
    let current = negotiationRef.current;
    if (!current) {
      current = await start();
    }
    if (!current || current.status === "approval_required" || current.status === "completed") {
      return;
    }
    setPlaying(true);
    setError(null);
    await next();
    playTimer.current = window.setInterval(() => {
      void next();
    }, 450);
  };

  const approve = async () => {
    if (!negotiation) return;
    setBusy(true);
    try {
      const n = await approveNegotiation(negotiation.id);
      applyNegotiation(n);
      setTab("deal");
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
      applyNegotiation(n);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Decline failed");
    } finally {
      setBusy(false);
    }
  };

  const verify = async () => {
    if (!negotiation?.deal) return;
    setBusy(true);
    try {
      const res = await verifyDeal(negotiation.deal);
      setVerifyResult({ valid: res.valid, hash: res.computedHash });
      setTab("deal");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Verify failed");
    } finally {
      setBusy(false);
    }
  };

  const statusTone = (status?: string) => {
    switch (status) {
      case "completed":
        return "border-moss/50 bg-bg1 text-moss-bright";
      case "approval_required":
        return "border-terracotta/50 bg-bg1 text-terracotta-bright";
      case "rejected":
      case "declined":
        return "border-crimson/50 bg-bg1 text-crimson-bright";
      default:
        return "border-bg2 bg-bg1 text-fg4";
    }
  };

  const awaitingApproval = negotiation?.status === "approval_required";
  const playLabel = playing ? "Pause" : awaitingApproval ? "Paused" : "Play";
  const canPlay =
    !busy && (!negotiation || (negotiation.status === "running" && !awaitingApproval));

  const approvalMerchant =
    negotiation?.steps?.find((s) => s.kind === "approval_required")?.merchantName ??
    negotiation?.winnerMerchantId;
  const approvalTerms =
    negotiation?.steps?.find((s) => s.kind === "approval_required")?.terms ??
    negotiation?.winnerTerms;

  const stallLabel = (state: StallState) => {
    switch (state) {
      case "bidding":
        return "Negotiating";
      case "shortlisted":
        return "Shortlisted";
      case "winner":
        return "Agreed";
      default:
        return "Waiting";
    }
  };

  const stallClass = (state: StallState) => {
    switch (state) {
      case "bidding":
        return "status-bidding";
      case "shortlisted":
        return "status-shortlist stall-shortlist";
      case "winner":
        return "status-winner stall-winner";
      default:
        return "status-idle";
    }
  };

  return (
    <main className="mx-auto max-w-[1400px] px-4 py-5 sm:px-6 sm:py-6">
      <div className="mb-4 flex flex-col gap-1.5 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-brass">Live Demo</p>
          <h1 className="font-display mt-0.5 text-[1.5rem] font-semibold tracking-tight text-fg sm:text-[1.65rem]">
            Negotiation workbench
          </h1>
          <p className="mt-1 max-w-2xl text-[13px] text-fg3 sm:text-[14px]">
            Negotiate with merchants and select the best offer within your limits.
            A completed negotiation produces a deal record.
          </p>
        </div>
        {negotiation && (
          <span
            className={`inline-flex w-fit rounded-[4px] border px-2.5 py-1 font-mono text-[11px] uppercase tracking-wide ${statusTone(negotiation.status)}`}
          >
            {negotiation.status}
          </span>
        )}
      </div>

      {offline && (
        <div className="mb-4 rounded-[5px] border border-terracotta/40 bg-bg1 px-4 py-3 text-[13px] text-parchment-light">
          API offline — run{" "}
          <code className="rounded bg-bg0h px-1.5 py-0.5 font-mono text-[12px] text-brass-bright">
            go run ./cmd/agent-bazaar serve
          </code>
        </div>
      )}
      {error && (
        <div className="mb-4 rounded-[5px] border border-crimson/40 bg-bg1 px-4 py-3 text-[13px] text-crimson-bright">
          {error}
        </div>
      )}

      {/* Merchant stalls strip */}
      {stalls.length > 0 && (
        <div className="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
          {stalls.map(({ merchant, state, price, product }) => (
            <div
              key={merchant.agentId}
              className={["stall rounded-[5px]", state === "winner" ? "stall-winner" : "", state === "shortlisted" ? "stall-shortlist" : ""].join(" ")}
            >
              <div className="stall-awning" />
              <div className="px-3 py-2.5">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <div className="font-display text-[14px] font-semibold text-fg">{merchant.name}</div>
                    <div className="font-mono text-[10px] text-fg4">{product?.title || product?.sku}</div>
                  </div>
                  <span
                    className={[
                      "rounded-[3px] px-1.5 py-0.5 font-mono text-[9px] font-semibold uppercase tracking-wide",
                      stallClass(state),
                    ].join(" ")}
                  >
                    {stallLabel(state)}
                  </span>
                </div>
                <div className="mt-2 flex items-baseline justify-between">
                  <span className="font-mono text-[10px] uppercase tracking-wide text-fg4">Price</span>
                  <span className="font-mono text-[16px] font-semibold tabular text-brass-bright">
                    {price != null ? formatMoney(price) : "—"}
                  </span>
                </div>
                <div className="mt-1 font-mono text-[10px] text-fg4">
                  list {product ? formatMoney(product.listUnitPriceCents) : "—"}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-[280px_minmax(0,1fr)_340px] lg:items-stretch">
        <aside className="surface flex max-h-[calc(100vh-9.5rem)] min-w-0 flex-col rounded-[6px]">
          <div className="border-b border-bg2 px-4 py-3">
            <h2 className="font-display text-[14px] font-semibold text-fg">Scenario presets</h2>
          </div>
          <div className="flex flex-col gap-1 overflow-y-auto p-2">
            {(scenarios.length
              ? scenarios
              : [
                  {
                    id: "within-mandate",
                    name: "Within mandate — automatic acceptance",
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
                  "rounded-[4px] px-3 py-2.5 text-left transition-colors",
                  scenarioId === sc.id
                    ? "bg-gradient-to-b from-brass-bright to-brass text-bg0h shadow-[inset_0_1px_0_rgba(255,255,220,0.35)]"
                    : "text-fg2 hover:bg-bg1",
                ].join(" ")}
              >
                <div className="text-[13px] font-medium leading-snug">{sc.name}</div>
                {sc.description ? (
                  <div
                    className={[
                      "mt-1 text-[11px] leading-snug",
                      scenarioId === sc.id ? "text-bg0h/75" : "text-fg4",
                    ].join(" ")}
                  >
                    {sc.description}
                  </div>
                ) : null}
              </button>
            ))}
            <button
              type="button"
              onClick={() => onScenario("custom")}
              className={[
                "rounded-[4px] px-3 py-2.5 text-left text-[13px] font-medium",
                scenarioId === "custom" ? "bg-brass text-bg0h" : "text-fg2 hover:bg-bg1",
              ].join(" ")}
            >
              Custom mandate
            </button>
          </div>

          <div className="mt-auto border-t border-bg2 px-4 py-3">
            <h3 className="mb-3 font-mono text-[11px] font-semibold uppercase tracking-wide text-fg4">
              Mandate
            </h3>
            <div className="grid gap-3">
              <label className="grid gap-1 text-[12px] text-fg3">
                Product SKU
                <input
                  className="manage-input"
                  list="demo-products"
                  value={mandate.sku}
                  onChange={(e) => setMandate((m) => ({ ...m, sku: e.target.value }))}
                />
                <datalist id="demo-products">
                  {Array.from(new Set(merchants.flatMap((m) => m.catalog.map((p) => p.sku)))).map((sku) => (
                    <option key={sku} value={sku} />
                  ))}
                </datalist>
              </label>
              <Field
                label="Quantity"
                value={mandate.quantity}
                onChange={(v) => setMandate((m) => ({ ...m, quantity: v }))}
              />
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
              className="btn btn-brass mt-4 w-full"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              Start / Reset
            </button>
          </div>
        </aside>

        <section className="surface flex max-h-[calc(100vh-9.5rem)] min-h-[380px] min-w-0 flex-col rounded-[6px]">
          <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-bg2 bg-bg0s/80 px-4 py-3">
            <button
              type="button"
              disabled={busy || (!canPlay && !playing)}
              onClick={() => void play()}
              className="btn btn-brass"
            >
              {playing || awaitingApproval ? (
                <Pause className="h-3.5 w-3.5" />
              ) : (
                <Play className="h-3.5 w-3.5" />
              )}
              {playLabel}
            </button>
            <button
              type="button"
              disabled={busy || !negotiation || awaitingApproval || playing}
              onClick={() => void next()}
              className="btn btn-timber"
            >
              <SkipForward className="h-3.5 w-3.5" />
              Next step
            </button>
            <button type="button" disabled={busy} onClick={() => void start()} className="btn btn-timber">
              <RotateCcw className="h-3.5 w-3.5" />
              Reset
            </button>
            {awaitingApproval && (
              <>
                <button type="button" disabled={busy} onClick={() => void approve()} className="btn btn-moss">
                  <Check className="h-3.5 w-3.5" />
                  Approve
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => void decline()}
                  className="btn btn-crimson"
                >
                  <X className="h-3.5 w-3.5" />
                  Decline
                </button>
              </>
            )}
            {negotiation?.id && (
              <span className="ml-auto font-mono text-[11px] text-fg4">{negotiation.id}</span>
            )}
          </div>

          {awaitingApproval && approvalTerms && (
            <div className="shrink-0 border-b border-terracotta/40 bg-bg1 px-4 py-2 text-[12px] text-fg">
              <span className="font-mono text-[10px] uppercase tracking-wide text-terracotta-bright">
                Awaiting approval
              </span>
              <span className="mx-2 text-bg3">·</span>
              <span className="font-medium">
                {approvalMerchant}{" "}
                <span className="font-mono tabular text-brass-bright">
                  {formatMoney(approvalTerms.unitPriceCents)}
                </span>
                {approvalTerms.warrantyMonths != null && <> · {approvalTerms.warrantyMonths} mo</>}
                {approvalTerms.shippingDays != null && <> · {approvalTerms.shippingDays}d ship</>}
              </span>
              <span className="text-fg4">
                {" "}
                — above auto-approve{" "}
                <span className="font-mono tabular">
                  {formatMoney(negotiation.mandate.autoApproveMaxCents)}
                </span>
                , within hard max{" "}
                <span className="font-mono tabular">
                  {formatMoney(negotiation.mandate.maxUnitPriceCents)}
                </span>
              </span>
            </div>
          )}

          <div className="min-h-0 flex-1 overflow-y-auto p-4">
            {!negotiation ? (
              <div className="flex h-full min-h-[280px] flex-col items-center justify-center text-center">
                <p className="text-[14px] text-fg3">
                  Choose a scenario and press <strong className="font-medium text-fg">Start</strong> or{" "}
                  <strong className="font-medium text-fg">Play</strong> to begin the negotiation.
                </p>
              </div>
            ) : (
              <ol className="space-y-2">
                {negotiation.steps.map((step) => {
                  const active = step.index === activeStep?.index;
                  const detail = stepDetail(step);
                  const isShortlist = step.kind === "quote";
                  const isWinner = step.kind === "select_winner";
                  return (
                    <li key={`${step.index}-${step.kind}`}>
                      <button
                        type="button"
                        onClick={() => {
                          setSelectedStep(step.index);
                          if (step.checks?.length || step.kind === "approval_required") setTab("checks");
                          else if (step.kind === "deal-record")
                            setTab("deal");
                          else setTab("payload");
                        }}
                        className={[
                          "motion-safe-fade w-full rounded-[4px] border px-3 py-2.5 text-left transition-colors",
                          active
                            ? "border-brass/50 bg-bg1"
                            : "border-transparent hover:border-bg2 hover:bg-bg0s/60",
                          isWinner ? "border-moss/50 bg-bg1" : "",
                        ].join(" ")}
                      >
                        <div className="flex items-start gap-3">
                          <span className="mt-0.5 font-mono text-[11px] tabular text-fg4">
                            {String(step.index).padStart(2, "0")}
                          </span>
                          <div className="min-w-0 flex-1">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-mono text-[10px] uppercase tracking-wide text-fg4">
                                {step.kind}
                              </span>
                              {step.merchantName && (
                                <span className="text-[11px] text-fg3">· {step.merchantName}</span>
                              )}
                              {isShortlist && (
                                <span className="status-shortlist rounded-[3px] px-1.5 py-0.5 font-mono text-[9px] font-semibold uppercase">
                                  shortlist
                                </span>
                              )}
                              {isWinner && (
                                <span className="status-winner rounded-[3px] px-1.5 py-0.5 font-mono text-[9px] font-semibold uppercase">
                                  selected
                                </span>
                              )}
                            </div>
                            <div className="mt-0.5 text-[13px] font-medium leading-snug text-fg">
                              {step.summary}
                            </div>
                            {detail && (
                              <div className="mt-1 text-[12px] leading-snug text-fg4">{detail}</div>
                            )}
                          </div>
                          {step.terms && (
                            <span className="font-mono text-[12px] tabular text-brass-bright">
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

          {awaitingApproval && approvalTerms && (
            <div className="shrink-0 border-t border-terracotta/40 bg-bg1 px-4 py-2.5 text-[12px] leading-snug text-fg sm:text-[13px]">
              <span className="font-mono text-[10px] uppercase tracking-wide text-terracotta-bright">
                Awaiting your approval
              </span>
              <p className="mt-0.5 font-medium">
                Approve deal with {approvalMerchant} for{" "}
                <span className="font-mono tabular text-brass-bright">
                  {formatMoney(approvalTerms.unitPriceCents)}
                </span>
                {approvalTerms.warrantyMonths != null && (
                  <> · {approvalTerms.warrantyMonths} mo warranty</>
                )}
                {approvalTerms.shippingDays != null && (
                  <> · {approvalTerms.shippingDays}d shipping</>
                )}
                ?
              </p>
            </div>
          )}

          {negotiation?.plainEnglish && !awaitingApproval && (
            <div className="shrink-0 border-t border-bg2 bg-bg0s px-4 py-3 text-[13px] leading-relaxed text-fg2">
              <span className="font-mono text-[10px] uppercase tracking-wide text-fg4">
                What just happened
              </span>
              <p className="mt-1">{negotiation.plainEnglish}</p>
            </div>
          )}
        </section>

        <aside className="surface flex max-h-[calc(100vh-9.5rem)] min-h-[280px] min-w-0 flex-col rounded-[6px]">
          <div className="flex border-b border-bg2">
            {(
              [
                ["payload", "Payload JSON"],
                ["checks", "Policy Checks"],
                ["deal", "Deal Record"],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                onClick={() => setTab(id)}
                className={[
                  "flex-1 px-2 py-3 text-[11px] font-medium sm:text-[12px]",
                  tab === id
                    ? "border-b-2 border-brass text-brass-bright"
                    : "border-b-2 border-transparent text-fg4 hover:text-fg2",
                ].join(" ")}
              >
                {label}
              </button>
            ))}
          </div>

          <div className="flex-1 overflow-auto p-3">
            {tab === "payload" && (
              <pre className="tray overflow-x-auto whitespace-pre-wrap break-words rounded-[5px] p-3 font-mono text-[11px] leading-relaxed text-fg2">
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
                {awaitingApproval && approvalTerms && (
                  <div className="mb-3 rounded-[5px] border border-terracotta/40 bg-bg1 px-3 py-2 text-[12px] text-fg">
                    <div className="font-mono text-[10px] uppercase tracking-wide text-terracotta-bright">
                      Why approval is required
                    </div>
                    <p className="mt-1">
                      <span className="font-mono tabular text-brass-bright">
                        {formatMoney(approvalTerms.unitPriceCents)}
                      </span>{" "}
                      &gt;{" "}
                      <span className="font-mono tabular">
                        {formatMoney(negotiation.mandate.autoApproveMaxCents)}
                      </span>{" "}
                      auto-approve cap, ≤{" "}
                      <span className="font-mono tabular">
                        {formatMoney(negotiation.mandate.maxUnitPriceCents)}
                      </span>{" "}
                      hard cap.
                    </p>
                  </div>
                )}
                {(activeStep?.checks?.length
                  ? activeStep.checks
                  : negotiation?.steps
                      ?.filter((s) => s.checks?.length)
                      .flatMap((s) => s.checks ?? [])
                      .slice(-8)
                )?.length ? (
                  (activeStep?.checks?.length
                    ? activeStep.checks
                    : negotiation!.steps
                        .filter((s) => s.checks?.length)
                        .flatMap((s) => s.checks ?? [])
                        .slice(-8)
                  ).map((c) => (
                    <div
                      key={`${c.rule}-${c.detail}`}
                      className="flex items-start gap-2 rounded-[4px] border border-bg2 bg-bg0s px-3 py-2"
                    >
                      <span
                        className={[
                          "mt-0.5 inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-[10px] font-bold text-bg0h",
                          c.passed ? "bg-moss-bright" : "bg-crimson-bright",
                        ].join(" ")}
                      >
                        {c.passed ? "✓" : "!"}
                      </span>
                      <div>
                        <div className="font-mono text-[12px] font-medium text-fg">{c.rule}</div>
                        <div className="text-[12px] text-fg4">{c.detail}</div>
                      </div>
                    </div>
                  ))
                ) : (
                  <p className="text-[13px] text-fg4">Policy checks appear after a mandate evaluation.</p>
                )}
              </div>
            )}

            {tab === "deal" && (
              <div className="space-y-3">
                {negotiation?.deal ? (
                  <div className="parchment parchment-edge rounded-[4px] px-3 pb-4 pt-3">
                    <div className="mb-3">
                      <div className="font-display text-[15px] font-semibold text-ink-dark">
                        Agreed terms
                      </div>
                      <div className="mt-1 text-[13px] text-ink-dark">
                        {negotiation.deal.terms.title || negotiation.deal.terms.sku} ·{" "}
                        {formatMoney(negotiation.deal.terms.unitPriceCents)}
                      </div>
                    </div>
                    <div className="font-mono text-[10px] uppercase tracking-[0.12em] text-[#665c54]">
                      Deal record hash
                    </div>
                    <div className="mt-1 break-all font-mono text-[11px] leading-relaxed text-ink-dark">
                      {negotiation.deal.recordHash}
                    </div>
                    <details className="mt-3 text-[11px] text-ink-dark">
                      <summary className="cursor-pointer">View deal record JSON</summary>
                      <pre className="mt-2 whitespace-pre-wrap break-all font-mono">
                        {JSON.stringify(negotiation.deal, null, 2)}
                      </pre>
                    </details>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void verify()}
                      className="btn btn-moss mt-3"
                    >
                      <ShieldCheck className="h-3.5 w-3.5" />
                      Verify deal record
                    </button>
                    {verifyResult && (
                      <div
                        className={[
                          "mt-2 rounded-[4px] px-2.5 py-2 font-mono text-[11px]",
                          verifyResult.valid
                            ? "bg-[#98971a]/20 text-[#4f4d08]"
                            : "bg-[#cc241d]/15 text-[#9d0006]",
                        ].join(" ")}
                      >
                        {verifyResult.valid
                          ? `Valid — recomputed ${shortHash(verifyResult.hash)}`
                          : `Mismatch — computed ${shortHash(verifyResult.hash)}`}
                      </div>
                    )}
                  </div>
                ) : (
                  <p className="text-[13px] text-fg4">
                    {awaitingApproval
                      ? "The deal record will be created after you approve the deal."
                      : "The deal record appears when the negotiation is completed."}
                  </p>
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
      <span className="font-mono text-[10px] uppercase tracking-wide text-fg4">{label}</span>
      <input
        type="number"
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        className="input-tray mt-1"
      />
    </label>
  );
}
