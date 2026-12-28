import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { ConfirmButton, Feedback, Field, Section } from "../components/ManageUI";
import { formValues, useAction, useLoad } from "../lib/useManage";
import { request } from "../lib/api";
import {
  cents,
  decimal,
  describeTerms,
  download,
  integer,
  list,
  message,
  money,
  newId,
  send,
  statusLabel,
} from "../lib/manage";
import type { DealEntry, Principal, SavedMandate } from "../lib/manage";
import type { DealRecord, Mandate, Merchant, Negotiation, TermPreferences } from "../lib/types";

function isExpired(value?: string): boolean {
  return value ? new Date(value).getTime() < Date.now() : false;
}

function localDate(value?: string): string {
  if (!value) return "";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "";
  const local = new Date(d.getTime() - d.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 16);
}

function describePreferences(p: TermPreferences, currency: string): string {
  const parts: string[] = [];
  if (p.preferredWarrantyMonths !== undefined) parts.push(`${p.preferredWarrantyMonths}-month warranty`);
  if (p.preferredShippingDays !== undefined) parts.push(`${p.preferredShippingDays}-day shipping`);
  if (p.preferredReturnsDays !== undefined) parts.push(`${p.preferredReturnsDays}-day returns`);
  if (p.warrantyMonthValueCents) parts.push(`${money(p.warrantyMonthValueCents, currency)} per warranty month`);
  if (p.shippingDayValueCents) parts.push(`${money(p.shippingDayValueCents, currency)} per shipping day`);
  if (p.returnsDayValueCents) parts.push(`${money(p.returnsDayValueCents, currency)} per return day`);
  return parts.join(", ") || "None";
}

function MandateEditor({
  initial,
  principal,
  merchants,
  onCancel,
  onSaved,
}: {
  initial: SavedMandate | null;
  principal: Principal;
  merchants: Merchant[];
  onCancel: () => void;
  onSaved: () => void;
}) {
  const action = useAction();
  const m = initial?.mandate;
  const buyer = principal.role === "buyer" ? principal.agentId ?? "" : initial?.buyerAgentId || "buyer-demo-001";
  const skus = Array.from(new Set(merchants.flatMap((x) => (x.catalog ?? []).map((p) => p.sku))));

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const get = formValues(form);
    void action.run(async () => {
      const mandate: Mandate = {
        sku: get("sku"),
        quantity: integer(get("quantity"), "Quantity", 1),
        currency: get("currency").toUpperCase(),
        maxUnitPriceCents: cents(get("maxPrice"), "Maximum unit price"),
        autoApproveMaxCents: get("autoApprove") ? cents(get("autoApprove"), "Automatic approval limit") : 0,
        minWarrantyMonths: integer(get("warranty") || "0", "Minimum warranty"),
        requireApproval: (form.elements.namedItem("requireApproval") as HTMLInputElement).checked,
      };
      if (get("maxTotal")) mandate.maxTotalCents = cents(get("maxTotal"), "Maximum total");
      if (get("opening")) mandate.openingPriceCents = cents(get("opening"), "Opening price");
      if (get("shipping")) mandate.maxShippingDays = integer(get("shipping"), "Maximum shipping time");
      if (get("returns")) mandate.minReturnsDays = integer(get("returns"), "Minimum return period");
      if (get("category")) mandate.category = get("category");
      if (get("merchants")) mandate.allowedMerchants = list(get("merchants"));
      if (get("expires")) {
        const original = m?.expiresAt;
        mandate.expiresAt =
          original && localDate(original) === get("expires") ? original : new Date(get("expires")).toISOString();
      }
      if (m?.allowedAgentId) mandate.allowedAgentId = m.allowedAgentId;
      const preferences: TermPreferences = {};
      if (get("warrantyValue")) preferences.warrantyMonthValueCents = cents(get("warrantyValue"), "Warranty value");
      if (get("shippingValue")) preferences.shippingDayValueCents = cents(get("shippingValue"), "Shipping value");
      if (get("returnsValue")) preferences.returnsDayValueCents = cents(get("returnsValue"), "Return period value");
      if (get("preferWarranty")) preferences.preferredWarrantyMonths = integer(get("preferWarranty"), "Preferred warranty");
      if (get("preferShipping")) preferences.preferredShippingDays = integer(get("preferShipping"), "Preferred shipping time");
      if (get("preferReturns")) preferences.preferredReturnsDays = integer(get("preferReturns"), "Preferred return period");
      if (Object.keys(preferences).length > 0) mandate.preferences = preferences;
      const body = {
        ...(initial ? { id: initial.id } : {}),
        name: get("name"),
        buyerAgentId: get("buyer"),
        mandate,
      };
      if (initial) await send(`/v1/mandates/${encodeURIComponent(initial.id)}`, "PUT", body);
      else await send("/v1/mandates", "POST", body);
      onSaved();
    });
  }

  return (
    <form className="manage-panel manage-form" onSubmit={submit} aria-label="Mandate editor">
      <h2>{initial ? `Edit ${initial.name}` : "Create a buyer mandate"}</h2>
      <Feedback errors={[action.error]} />
      <fieldset disabled={action.busy}>
        <div className="manage-grid">
          <Field label="Mandate name" name="name" initial={initial?.name} required />
          <Field
            label="Buyer agent ID"
            name="buyer"
            initial={buyer}
            required
            readOnly={principal.role === "buyer"}
          />
          <Field label="Product SKU" name="sku" initial={m?.sku} required list="mandate-skus" />
          <datalist id="mandate-skus">
            {skus.map((s) => (
              <option key={s} value={s} />
            ))}
          </datalist>
          <Field label="Quantity" name="quantity" type="number" min={1} max={1000000} initial={m?.quantity ?? 1} required />
          <Field label="Currency" name="currency" initial={m?.currency ?? "USD"} required />
          <Field
            label="Maximum unit price"
            name="maxPrice"
            initial={m ? decimal(m.maxUnitPriceCents) : ""}
            required
          />
          <Field
            label="Maximum total"
            name="maxTotal"
            initial={m?.maxTotalCents ? decimal(m.maxTotalCents) : ""}
            hint="Optional limit for the whole purchase."
          />
          <Field
            label="Opening unit price"
            name="opening"
            initial={m?.openingPriceCents ? decimal(m.openingPriceCents) : ""}
            hint="Optional first offer."
          />
          <Field
            label="Automatic approval limit per unit"
            name="autoApprove"
            initial={m?.autoApproveMaxCents ? decimal(m.autoApproveMaxCents) : ""}
            hint="Prices above this limit need approval. Leave empty to allow any price within the maximum."
          />
          <Field label="Minimum warranty (months)" name="warranty" type="number" min={0} initial={m?.minWarrantyMonths ?? 0} />
          <Field label="Maximum shipping (days)" name="shipping" type="number" min={0} initial={m?.maxShippingDays} />
          <Field label="Minimum return period (days)" name="returns" type="number" min={0} initial={m?.minReturnsDays ?? 0} />
          <Field label="Required category" name="category" initial={m?.category} />
          <Field
            label="Allowed merchant IDs"
            name="merchants"
            initial={(m?.allowedMerchants ?? []).join(", ")}
            hint="Separate IDs with commas. Leave empty to consider every merchant."
          />
          <Field label="Expires at" name="expires" type="datetime-local" initial={localDate(m?.expiresAt)} />
        </div>
        <details className="manage-details" open={Boolean(m?.preferences)}>
          <summary>Term preferences</summary>
          <p className="manage-muted">
            Optional. Values are what each improvement is worth to you per unit. The buyer uses them to compare quotes
            and to decide whether preferred terms are worth their cost.
          </p>
          <div className="manage-grid">
            <Field
              label="Value per warranty month"
              name="warrantyValue"
              initial={m?.preferences?.warrantyMonthValueCents ? decimal(m.preferences.warrantyMonthValueCents) : ""}
            />
            <Field
              label="Value per day of faster shipping"
              name="shippingValue"
              initial={m?.preferences?.shippingDayValueCents ? decimal(m.preferences.shippingDayValueCents) : ""}
            />
            <Field
              label="Value per return day"
              name="returnsValue"
              initial={m?.preferences?.returnsDayValueCents ? decimal(m.preferences.returnsDayValueCents) : ""}
            />
            <Field
              label="Preferred warranty (months)"
              name="preferWarranty"
              type="number"
              min={0}
              initial={m?.preferences?.preferredWarrantyMonths}
            />
            <Field
              label="Preferred shipping (days)"
              name="preferShipping"
              type="number"
              min={0}
              initial={m?.preferences?.preferredShippingDays}
            />
            <Field
              label="Preferred return period (days)"
              name="preferReturns"
              type="number"
              min={0}
              initial={m?.preferences?.preferredReturnsDays}
            />
          </div>
        </details>
        <label className="manage-check">
          <input type="checkbox" name="requireApproval" defaultChecked={m?.requireApproval ?? false} />
          Always ask for my approval before accepting a deal
        </label>
        <div className="manage-actions manage-form-end">
          <button type="submit" className="btn btn-brass">
            {action.busy ? "Saving…" : "Save mandate"}
          </button>
          <button type="button" className="btn btn-timber" onClick={onCancel}>
            Cancel
          </button>
        </div>
      </fieldset>
    </form>
  );
}

export function ManageMandates({ principal }: { principal: Principal }) {
  const mandates = useLoad<{ mandates: SavedMandate[] }>("/v1/mandates");
  const merchants = useLoad<{ merchants: Merchant[] }>("/v1/merchants");
  const [editing, setEditing] = useState<{ mandate: SavedMandate | null; key: string } | null>(null);
  const action = useAction();
  const navigate = useNavigate();

  return (
    <>
      <Feedback errors={[mandates.error, action.error]} notice={action.notice} />
      {editing && (
        <MandateEditor
          key={editing.key}
          initial={editing.mandate}
          principal={principal}
          merchants={merchants.data?.merchants ?? []}
          onCancel={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            mandates.reload();
            void action.run(async () => {}, "Mandate saved.");
          }}
        />
      )}
      <Section
        title="Buyer mandates"
        description="A mandate tells your buyer agent what to buy and the limits it must respect. Merchants never receive your budget."
        actions={
          <button type="button" className="btn btn-brass" onClick={() => setEditing({ mandate: null, key: newId() })}>
            Create mandate
          </button>
        }
      >
        {!mandates.data && !mandates.error && <p className="manage-muted">Loading mandates…</p>}
        {mandates.data?.mandates.length === 0 && (
          <p className="manage-empty">No saved mandates. Create one to start negotiating.</p>
        )}
        <div className="manage-stack">
          {mandates.data?.mandates.map((s) => {
            const m = s.mandate;
            const expired = isExpired(m.expiresAt);
            return (
              <article className="manage-panel" key={s.id}>
                <div className="manage-row-head">
                  <div>
                    <h3>{s.name}</h3>
                    <p className="manage-muted">Buyer: {s.buyerAgentId}</p>
                  </div>
                  <div className="manage-actions">
                    <button
                      type="button"
                      className="btn btn-brass"
                      disabled={action.busy || expired}
                      onClick={() =>
                        void action.run(async () => {
                          const n = await send<Negotiation>("/v1/negotiations", "POST", {
                            mandateId: s.id,
                            buyerAgentId: s.buyerAgentId,
                            autoRun: true,
                            idempotencyKey: newId(),
                          });
                          navigate(`/manage/negotiations?id=${encodeURIComponent(n.id)}`);
                        })
                      }
                    >
                      Start negotiation
                    </button>
                    <button type="button" className="btn btn-timber" onClick={() => setEditing({ mandate: s, key: newId() })}>
                      Edit
                    </button>
                    <ConfirmButton
                      label="Delete"
                      question={`Delete ${s.name}?`}
                      disabled={action.busy}
                      onConfirm={() =>
                        void action.run(async () => {
                          await send(`/v1/mandates/${encodeURIComponent(s.id)}`, "DELETE");
                          if (editing?.mandate?.id === s.id) setEditing(null);
                          mandates.reload();
                        }, "Mandate deleted.")
                      }
                    />
                  </div>
                </div>
                <dl className="manage-facts">
                  <div>
                    <dt>Product</dt>
                    <dd>
                      {m.quantity} × {m.sku}
                    </dd>
                  </div>
                  <div>
                    <dt>Maximum unit price</dt>
                    <dd>{money(m.maxUnitPriceCents, m.currency)}</dd>
                  </div>
                  <div>
                    <dt>Approval</dt>
                    <dd>
                      {m.requireApproval
                        ? "Always required"
                        : m.autoApproveMaxCents > 0
                          ? `Above ${money(m.autoApproveMaxCents, m.currency)} per unit`
                          : "Automatic within limits"}
                    </dd>
                  </div>
                  {m.preferences && (
                    <div>
                      <dt>Term preferences</dt>
                      <dd>{describePreferences(m.preferences, m.currency)}</dd>
                    </div>
                  )}
                  <div>
                    <dt>Expiration</dt>
                    <dd>{m.expiresAt ? `${expired ? "Expired " : ""}${new Date(m.expiresAt).toLocaleString()}` : "No expiration"}</dd>
                  </div>
                </dl>
              </article>
            );
          })}
        </div>
      </Section>
    </>
  );
}

export function ManageNegotiations() {
  const [params, setParams] = useSearchParams();
  const selected = params.get("id");
  const [filter, setFilter] = useState("");
  const negotiations = useLoad<{ negotiations: Negotiation[] }>(
    `/v1/negotiations${filter ? `?status=${encodeURIComponent(filter)}` : ""}`,
  );
  const [storedDetail, setDetail] = useState<Negotiation | null>(null);
  const [failure, setFailure] = useState<{ id: string; message: string } | null>(null);
  const detail = storedDetail && storedDetail.id === selected ? storedDetail : null;
  const detailError = failure && failure.id === selected ? failure.message : "";
  const action = useAction();
  const navigate = useNavigate();

  useEffect(() => {
    let cancelled = false;
    if (selected) {
      request<Negotiation>(`/v1/negotiations/${encodeURIComponent(selected)}`)
        .then((n) => {
          if (!cancelled) {
            setDetail(n);
            setFailure(null);
          }
        })
        .catch((e: unknown) => {
          if (!cancelled) setFailure({ id: selected, message: message(e) });
        });
    }
    return () => {
      cancelled = true;
    };
  }, [selected]);

  function perform(command: "approve" | "decline" | "run" | "step", success: string) {
    if (!detail) return;
    const id = detail.id;
    void action.run(async () => {
      try {
        const n = await send<Negotiation>(`/v1/negotiations/${encodeURIComponent(id)}/${command}`, "POST");
        setDetail(n);
      } finally {
        negotiations.reload();
      }
    }, success);
  }

  const merchantName = detail
    ? detail.steps?.find((s) => s.merchantId === detail.winnerMerchantId && s.merchantName)?.merchantName ||
      detail.winnerMerchantId
    : "";

  return (
    <>
      <Feedback errors={[negotiations.error, detailError, action.error]} notice={action.notice} />
      {detail && (
        <section className="manage-panel manage-section" aria-label="Negotiation details">
          <div className="manage-row-head">
            <div>
              <h2>
                {detail.mandate.quantity} × {detail.mandate.sku}
              </h2>
              <p className="manage-muted">
                {statusLabel(detail.status)} — buyer {detail.buyerAgentId}
              </p>
            </div>
            <button type="button" className="btn btn-timber" onClick={() => setParams({})}>
              Close details
            </button>
          </div>
          {detail.winnerTerms && (
            <div className="manage-product">
              <h3>{detail.status === "completed" ? "Agreed terms" : "Selected quote"}</h3>
              <p>{merchantName}</p>
              <p>{describeTerms(detail.winnerTerms)}</p>
              <p>
                <strong>
                  Total: {money(detail.winnerTerms.quantity * detail.winnerTerms.unitPriceCents, detail.winnerTerms.currency)}
                </strong>
              </p>
            </div>
          )}
          {detail.plainEnglish && <p className="manage-text">{detail.plainEnglish}</p>}
          {detail.error && <div className="manage-error">{detail.error.message}</div>}
          <div className="manage-actions">
            {detail.status === "approval_required" && (
              <>
                <button type="button" className="btn btn-moss" disabled={action.busy} onClick={() => perform("approve", "Deal approved.")}>
                  Approve deal
                </button>
                <button type="button" className="btn btn-timber" disabled={action.busy} onClick={() => perform("decline", "Deal declined.")}>
                  Decline deal
                </button>
              </>
            )}
            {detail.status === "running" && (
              <>
                <button type="button" className="btn btn-timber" disabled={action.busy} onClick={() => perform("step", "")}>
                  Next step
                </button>
                <button type="button" className="btn btn-brass" disabled={action.busy} onClick={() => perform("run", "")}>
                  Continue negotiation
                </button>
              </>
            )}
            {detail.deal && (
              <button type="button" className="btn btn-timber" onClick={() => navigate("/manage/deals")}>
                View deals
              </button>
            )}
          </div>
          <h3 className="manage-subhead">Negotiation history</h3>
          <ol className="manage-timeline">
            {(detail.steps ?? []).map((s) => (
              <li key={s.index}>
                <div>
                  <strong>{s.summary}</strong>
                </div>
                {s.merchantName && <div className="manage-muted">{s.merchantName}</div>}
                {s.detail && s.detail !== s.summary && <div className="manage-muted">{s.detail}</div>}
              </li>
            ))}
          </ol>
        </section>
      )}
      <Section
        title="Negotiations"
        actions={
          <button type="button" className="btn btn-timber" onClick={negotiations.reload}>
            Refresh
          </button>
        }
      >
        <div className="manage-toolbar">
          <div className="manage-field">
            <label htmlFor="negotiation-filter">Status</label>
            <select
              id="negotiation-filter"
              className="manage-input"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            >
              <option value="">All negotiations</option>
              <option value="approval_required">Awaiting approval</option>
              <option value="running">Running</option>
              <option value="completed">Completed</option>
              <option value="rejected">Rejected</option>
              <option value="declined">Declined</option>
            </select>
          </div>
        </div>
        {!negotiations.data && !negotiations.error && <p className="manage-muted">Loading negotiations…</p>}
        {negotiations.data?.negotiations.length === 0 && (
          <p className="manage-empty">
            No negotiations found.{" "}
            <button type="button" className="manage-link" onClick={() => navigate("/manage/mandates")}>
              Open buyer mandates
            </button>
          </p>
        )}
        {!!negotiations.data?.negotiations.length && (
          <div className="manage-panel manage-table-wrap">
            <table className="manage-table">
              <thead>
                <tr>
                  <th>Purchase</th>
                  <th>Buyer</th>
                  <th>Status</th>
                  <th>Created</th>
                  <th>
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {negotiations.data.negotiations.map((n) => (
                  <tr key={n.id} aria-current={n.id === selected ? "true" : undefined}>
                    <td>
                      {n.mandate.quantity} × {n.mandate.sku}
                    </td>
                    <td>{n.buyerAgentId}</td>
                    <td>
                      <span className={`manage-status manage-status-${n.status}`}>{statusLabel(n.status)}</span>
                    </td>
                    <td>{new Date(n.createdAt).toLocaleString()}</td>
                    <td>
                      <button
                        type="button"
                        className="btn btn-timber"
                        onClick={() => {
                          setParams({ id: n.id });
                          window.scrollTo({ top: 0 });
                        }}
                      >
                        {n.status === "approval_required" ? "Review" : "View"}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>
    </>
  );
}

type Verification = {
  valid: boolean;
  signaturesValid: boolean;
  recordHash: string;
  computedHash: string;
  signatureError?: string;
};

function DealCard({ entry }: { entry: DealEntry }) {
  const action = useAction();
  const [result, setResult] = useState<Verification | null>(null);
  const d = entry.deal;
  return (
    <article className="manage-panel">
      <div className="manage-row-head">
        <div>
          <h3>
            {d.terms.quantity} × {d.terms.title || d.terms.sku}
          </h3>
          <p className="manage-muted">
            {d.parties.buyer.agentId} bought from {entry.merchantName || d.parties.merchant.agentId}
          </p>
        </div>
        <strong className="manage-total">{money(d.terms.quantity * d.terms.unitPriceCents, d.terms.currency)}</strong>
      </div>
      <p className="manage-text">{describeTerms(d.terms)}</p>
      <p className="manage-muted manage-break">
        Record hash: <code>{d.recordHash}</code>
      </p>
      <p className="manage-muted">
        Signatures: {d.signatures?.length ? d.signatures.map((s) => s.party).join(" and ") : "none"}
      </p>
      <Feedback errors={[action.error]} />
      {result && (
        <div className={result.valid ? "manage-notice" : "manage-error"} role="status">
          {result.valid
            ? result.signaturesValid
              ? "The deal record and both signatures are valid."
              : "The deal record hash is valid. This record is unsigned."
            : `Verification failed. ${result.signatureError ?? "The record does not match its hash."}`}
        </div>
      )}
      <div className="manage-actions manage-form-end">
        <button
          type="button"
          className="btn btn-timber"
          disabled={action.busy}
          onClick={() =>
            void action.run(async () => {
              setResult(await send<Verification>("/v1/deals/verify", "POST", { deal: d }));
            })
          }
        >
          Verify deal
        </button>
        <button type="button" className="btn btn-timber" onClick={() => download(`deal-${d.sessionId}.json`, d)}>
          Download record
        </button>
      </div>
    </article>
  );
}

export function ManageDeals() {
  const deals = useLoad<{ deals: DealEntry[] }>("/v1/deals");
  const [query, setQuery] = useState("");
  const [imported, setImported] = useState<DealRecord | null>(null);
  const action = useAction();
  const q = query.trim().toLowerCase();
  const filtered = (deals.data?.deals ?? []).filter((e) =>
    [e.merchantName, e.deal.terms.sku, e.deal.terms.title, e.deal.parties.buyer.agentId, e.deal.recordHash]
      .some((v) => (v ?? "").toLowerCase().includes(q)),
  );
  return (
    <>
      <Feedback errors={[deals.error, action.error]} />
      <Section
        title="Deals"
        description="Completed agreements signed by the buyer and the merchant."
        actions={
          <button type="button" className="btn btn-timber" onClick={deals.reload}>
            Refresh
          </button>
        }
      >
        <div className="manage-toolbar">
          <Field label="Search deals" name="deal-search" value={query} onChange={setQuery} />
        </div>
        <details className="manage-details">
          <summary>Verify a downloaded deal record</summary>
          <input
            aria-label="Deal record file"
            type="file"
            accept=".json,application/json"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (!file) return;
              void action.run(async () => {
                const parsed = JSON.parse(await file.text());
                const d = (parsed?.deal ?? parsed) as DealRecord;
                if (!d || !d.terms || !d.parties?.buyer || !d.parties?.merchant) {
                  throw new Error("This file does not contain a deal record.");
                }
                setImported(d);
              });
            }}
          />
        </details>
        {imported && (
          <div className="manage-section">
            <DealCard
              key={JSON.stringify(imported)}
              entry={{ negotiationId: "", merchantName: imported.parties.merchant.agentId, deal: imported }}
            />
          </div>
        )}
        <div className="manage-stack manage-form-end">
          {!deals.data && !deals.error && <p className="manage-muted">Loading deals…</p>}
          {deals.data && filtered.length === 0 && (
            <p className="manage-empty">{q ? "No deals match your search." : "No deals yet. Completed negotiations appear here."}</p>
          )}
          {filtered.map((e) => (
            <DealCard key={e.deal.sessionId} entry={e} />
          ))}
        </div>
      </Section>
    </>
  );
}
