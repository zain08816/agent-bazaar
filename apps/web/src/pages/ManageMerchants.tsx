import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { ConfirmButton, Feedback, Field, Section } from "../components/ManageUI";
import { formValues, useAction, useLoad } from "../lib/useManage";
import { request } from "../lib/api";
import { cents, decimal, download, integer, list, money, newId, send } from "../lib/manage";
import type { ManagedMerchant, MerchantConfig, Principal, Product } from "../lib/manage";
import type { Merchant } from "../lib/types";

type DraftProduct = { key: string; product: Product };

function emptyProduct(): Product {
  return {
    sku: "",
    title: "",
    listUnitPriceCents: 0,
    floorUnitPriceCents: 0,
    currency: "USD",
    defaultWarrantyMonths: 0,
    defaultShippingDays: 3,
    defaultReturnsDays: 30,
    maxWarrantyMonths: 36,
    minShippingDays: 1,
  };
}

function draft(p: Product): DraftProduct {
  return { key: newId(), product: p };
}

function MerchantEditor({
  initial,
  creating,
  onCancel,
  onSaved,
}: {
  initial: MerchantConfig;
  creating: boolean;
  onCancel: () => void;
  onSaved: (name: string) => void;
}) {
  const [products, setProducts] = useState<DraftProduct[]>(() => (initial.products ?? []).map(draft));
  const action = useAction();
  const ref = useRef<HTMLFormElement>(null);

  useEffect(() => {
    ref.current?.scrollIntoView({ block: "start" });
  }, []);

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const get = formValues(e.currentTarget);
    void action.run(async () => {
      const config: MerchantConfig = {
        agentId: get("agentId"),
        name: get("name"),
        style: get("style"),
        concessionCents: get("concession") ? cents(get("concession"), "Price reduction per round") : 0,
        offerTtlSeconds: get("ttl") ? integer(get("ttl"), "Quote lifetime") : 0,
        products: products.map(({ key, product }, i) => {
          const v = (field: string) => get(`${key}.${field}`);
          const label = `Product ${i + 1}`;
          const p: Product = {
            ...product,
            sku: v("sku"),
            title: v("title"),
            currency: v("currency").toUpperCase(),
            category: v("category"),
            listUnitPriceCents: cents(v("list"), `${label} list price`),
            floorUnitPriceCents: cents(v("floor"), `${label} minimum price`),
            defaultWarrantyMonths: integer(v("warranty"), `${label} warranty`),
            maxWarrantyMonths: integer(v("maxWarranty"), `${label} maximum warranty`),
            defaultShippingDays: integer(v("shipping"), `${label} shipping time`),
            minShippingDays: integer(v("minShipping"), `${label} minimum shipping time`),
            defaultReturnsDays: integer(v("returns"), `${label} return period`),
            tags: list(v("tags")),
          };
          delete p.stock;
          delete p.concessionCents;
          delete p.volumeDiscounts;
          delete p.maxReturnsDays;
          delete p.warrantyMonthPriceCents;
          delete p.expediteDayPriceCents;
          delete p.returnsDayPriceCents;
          if (v("maxReturns")) p.maxReturnsDays = integer(v("maxReturns"), `${label} maximum return period`);
          if (v("warrantyPrice")) p.warrantyMonthPriceCents = cents(v("warrantyPrice"), `${label} warranty price`);
          if (v("expeditePrice")) p.expediteDayPriceCents = cents(v("expeditePrice"), `${label} faster shipping price`);
          if (v("returnsPrice")) p.returnsDayPriceCents = cents(v("returnsPrice"), `${label} return period price`);
          if (v("stock")) p.stock = integer(v("stock"), `${label} stock`);
          if (v("concession")) p.concessionCents = cents(v("concession"), `${label} price reduction`);
          if (v("discounts")) {
            p.volumeDiscounts = list(v("discounts")).map((entry) => {
              const match = /^(\d+)\s*:\s*(\d+)\s*%?$/.exec(entry);
              if (!match) throw new Error(`${label}: enter volume discounts as quantity:percent, for example 10:5.`);
              return {
                minQuantity: integer(match[1], "Discount quantity", 1),
                discountPercent: integer(match[2], "Discount percent"),
              };
            });
          }
          return p;
        }),
      };
      if (creating) await send("/v1/manage/merchants", "POST", config);
      else await send(`/v1/manage/merchants/${encodeURIComponent(initial.agentId)}`, "PUT", config);
      onSaved(config.name);
    });
  }

  return (
    <form ref={ref} className="manage-panel manage-form" onSubmit={submit} aria-label="Merchant editor">
      <h2>{creating ? "Add a merchant" : `Edit ${initial.name}`}</h2>
      <Feedback errors={[action.error]} />
      <fieldset disabled={action.busy}>
        <div className="manage-grid">
          <Field label="Merchant name" name="name" initial={initial.name} required />
          <Field
            label="Merchant ID"
            name="agentId"
            initial={initial.agentId}
            required
            readOnly={!creating}
            hint="Letters, digits, dots, underscores, or hyphens."
          />
          <div className="manage-field">
            <label htmlFor="merchant-style">Negotiation style</label>
            <select id="merchant-style" name="style" className="manage-input" defaultValue={initial.style || "standard"}>
              <option value="standard">Standard</option>
              <option value="premium">Premium</option>
              <option value="budget">Budget</option>
              <option value="warranty">Warranty</option>
            </select>
          </div>
          <Field
            label="Price reduction per round"
            name="concession"
            initial={decimal(initial.concessionCents ?? 0)}
            hint="Amount the merchant lowers its quote in each round."
          />
          <Field
            label="Quote lifetime (seconds)"
            name="ttl"
            type="number"
            min={0}
            max={604800}
            initial={initial.offerTtlSeconds ?? 0}
            hint="Use 0 for the default lifetime."
          />
        </div>

        <h3 className="manage-subhead">Products</h3>
        <p className="manage-muted">Minimum prices are visible only to administrators.</p>
        {products.map(({ key, product: p }, i) => {
          const fresh = p.sku === "";
          const n = (field: string) => `${key}.${field}`;
          return (
            <div className="manage-product" key={key}>
              <div className="manage-row-head">
                <h4>{p.title || p.sku || `Product ${i + 1}`}</h4>
                <button
                  type="button"
                  className="btn btn-timber"
                  onClick={() => setProducts((all) => all.filter((d) => d.key !== key))}
                >
                  Remove product
                </button>
              </div>
              <div className="manage-grid">
                <Field label="SKU" name={n("sku")} initial={p.sku} required />
                <Field label="Product name" name={n("title")} initial={p.title} />
                <Field label="Currency" name={n("currency")} initial={p.currency} required />
                <Field label="List price" name={n("list")} initial={fresh ? "" : decimal(p.listUnitPriceCents)} required />
                <Field
                  label="Minimum price"
                  name={n("floor")}
                  initial={fresh ? "" : decimal(p.floorUnitPriceCents)}
                  required
                />
                <Field
                  label="Stock"
                  name={n("stock")}
                  type="number"
                  min={0}
                  initial={p.stock}
                  hint="Leave empty to skip inventory tracking."
                />
                <Field label="Category" name={n("category")} initial={p.category} />
                <Field label="Tags" name={n("tags")} initial={(p.tags ?? []).join(", ")} hint="Separate tags with commas." />
              </div>
              <details className="manage-details">
                <summary>Shipping, warranty, and discounts</summary>
                <div className="manage-grid">
                  <Field label="Warranty (months)" name={n("warranty")} type="number" min={0} initial={p.defaultWarrantyMonths} required />
                  <Field label="Maximum warranty (months)" name={n("maxWarranty")} type="number" min={0} initial={p.maxWarrantyMonths} required />
                  <Field label="Shipping (days)" name={n("shipping")} type="number" min={0} initial={p.defaultShippingDays} required />
                  <Field label="Minimum shipping (days)" name={n("minShipping")} type="number" min={0} initial={p.minShippingDays} required />
                  <Field
                    label="Returns (days)"
                    name={n("returns")}
                    type="number"
                    min={0}
                    initial={p.defaultReturnsDays}
                    required
                    hint="Use 0 for the default 30-day period."
                  />
                  <Field
                    label="Maximum returns (days)"
                    name={n("maxReturns")}
                    type="number"
                    min={0}
                    initial={p.maxReturnsDays || ""}
                    hint="Leave empty for 60 days or the default period, whichever is longer."
                  />
                  <Field
                    label="Price per extra warranty month"
                    name={n("warrantyPrice")}
                    initial={p.warrantyMonthPriceCents ? decimal(p.warrantyMonthPriceCents) : ""}
                    hint="Added to the unit price beyond the included warranty."
                  />
                  <Field
                    label="Price per day of faster shipping"
                    name={n("expeditePrice")}
                    initial={p.expediteDayPriceCents ? decimal(p.expediteDayPriceCents) : ""}
                    hint="Added to the unit price for each day sooner."
                  />
                  <Field
                    label="Price per extra return day"
                    name={n("returnsPrice")}
                    initial={p.returnsDayPriceCents ? decimal(p.returnsDayPriceCents) : ""}
                    hint="Added to the unit price beyond the default return period."
                  />
                  <Field
                    label="Product price reduction per round"
                    name={n("concession")}
                    initial={decimal(p.concessionCents)}
                    hint="Leave empty to use the merchant's setting."
                  />
                  <Field
                    label="Volume discounts"
                    name={n("discounts")}
                    initial={(p.volumeDiscounts ?? []).map((d) => `${d.minQuantity}:${d.discountPercent}`).join(", ")}
                    placeholder="10:5, 50:10"
                    hint="Quantity:discount percent, separated by commas."
                  />
                </div>
              </details>
            </div>
          );
        })}
        <div className="manage-actions">
          <button
            type="button"
            className="btn btn-timber"
            onClick={() => setProducts((all) => [...all, draft(emptyProduct())])}
          >
            Add product
          </button>
        </div>
        <div className="manage-actions manage-form-end">
          <button type="submit" className="btn btn-brass">
            {action.busy ? "Saving…" : "Save merchant"}
          </button>
          <button type="button" className="btn btn-timber" onClick={onCancel}>
            Cancel
          </button>
        </div>
      </fieldset>
    </form>
  );
}

function CatalogImport({ merchant, onDone }: { merchant: MerchantConfig; onDone: () => void }) {
  const [file, setFile] = useState<File | null>(null);
  const action = useAction();
  return (
    <form
      className="manage-import"
      onSubmit={(e) => {
        e.preventDefault();
        const form = e.currentTarget;
        if (!file) return;
        void action.run(async () => {
          const text = await file.text();
          await request(`/v1/manage/merchants/${encodeURIComponent(merchant.agentId)}/import`, {
            method: "POST",
            headers: { "Content-Type": text.trim().startsWith("[") ? "application/json" : "text/csv" },
            body: text,
          });
          setFile(null);
          form.reset();
          onDone();
        }, "Catalog imported.");
      }}
    >
      <p className="manage-muted">
        Importing replaces this merchant's catalog. Use a JSON array or a CSV file with at least{" "}
        <code>sku</code>, <code>listUnitPriceCents</code>, and <code>floorUnitPriceCents</code> columns.
      </p>
      <Feedback errors={[action.error]} notice={action.notice} />
      <div className="manage-actions">
        <input
          aria-label={`Catalog file for ${merchant.name}`}
          type="file"
          accept=".json,.csv,application/json,text/csv"
          onChange={(e) => setFile(e.target.files?.[0] ?? null)}
        />
        <button className="btn btn-timber" type="submit" disabled={!file || action.busy}>
          Replace catalog
        </button>
      </div>
    </form>
  );
}

export function ManageMerchants({ principal, standalone }: { principal: Principal; standalone: boolean }) {
  const admin = principal.role === "admin";
  const managed = useLoad<{ merchants: ManagedMerchant[] }>(admin ? "/v1/manage/merchants" : null);
  const published = useLoad<{ merchants: Merchant[]; warning?: string }>(standalone ? null : "/v1/merchants");
  const [editing, setEditing] = useState<{ config: MerchantConfig; creating: boolean; key: string } | null>(null);
  const [query, setQuery] = useState("");
  const action = useAction();

  function reload() {
    managed.reload();
    published.reload();
  }

  const q = query.trim().toLowerCase();
  const matches = (values: (string | undefined)[]) =>
    !q || values.some((v) => (v ?? "").toLowerCase().includes(q));

  function edit(config: MerchantConfig, creating: boolean) {
    setEditing({ config: structuredClone(config), creating, key: newId() });
  }

  return (
    <>
      <Feedback errors={[managed.error, published.error, published.data?.warning ?? "", action.error]} notice={action.notice} />
      {editing && (
        <MerchantEditor
          key={editing.key}
          initial={editing.config}
          creating={editing.creating}
          onCancel={() => setEditing(null)}
          onSaved={(name) => {
            setEditing(null);
            reload();
            void action.run(async () => {}, `Saved ${name}.`);
          }}
        />
      )}

      {admin && (
        <Section
          title={standalone ? "Merchant catalog" : "Hosted merchants"}
          description="These merchants run on this server. You control their products, inventory, and pricing."
          actions={
            !standalone && (
              <button
                type="button"
                className="btn btn-brass"
                onClick={() =>
                  edit(
                    {
                      agentId: "",
                      name: "",
                      style: "standard",
                      concessionCents: 100,
                      offerTtlSeconds: 3600,
                      products: [emptyProduct()],
                    },
                    true,
                  )
                }
              >
                Add merchant
              </button>
            )
          }
        >
          {!managed.data && !managed.error && <p className="manage-muted">Loading merchants…</p>}
          {managed.data?.merchants.length === 0 && (
            <p className="manage-empty">No merchants are hosted here. Add a merchant or connect an independent merchant below.</p>
          )}
          <div className="manage-stack">
            {managed.data?.merchants.map(({ config: m, catalogSync }) => (
              <article className="manage-panel" key={m.agentId}>
                <div className="manage-row-head">
                  <div>
                    <h3>{m.name}</h3>
                    <div className="manage-muted">
                      <code>{m.agentId}</code>
                    </div>
                  </div>
                  <div className="manage-actions">
                    <button type="button" className="btn btn-timber" onClick={() => edit(m, false)}>
                      Edit merchant
                    </button>
                    {catalogSync && (
                      <button
                        type="button"
                        className="btn btn-timber"
                        disabled={action.busy}
                        onClick={() =>
                          void action.run(async () => {
                            await send(`/v1/manage/merchants/${encodeURIComponent(m.agentId)}/sync`, "POST");
                            reload();
                          }, `Synchronized ${m.name}.`)
                        }
                      >
                        Sync catalog
                      </button>
                    )}
                    <button type="button" className="btn btn-timber" onClick={() => download(`${m.agentId}.json`, m.products ?? [])}>
                      Export catalog
                    </button>
                    {!standalone && (
                      <ConfirmButton
                        label="Delete"
                        question={`Delete ${m.name}?`}
                        disabled={action.busy}
                        onConfirm={() =>
                          void action.run(async () => {
                            await send(`/v1/manage/merchants/${encodeURIComponent(m.agentId)}`, "DELETE");
                            if (editing?.config.agentId === m.agentId) setEditing(null);
                            reload();
                          }, `Deleted ${m.name}.`)
                        }
                      />
                    )}
                  </div>
                </div>
                {(m.products ?? []).length > 0 ? (
                  <div className="manage-table-wrap">
                    <table className="manage-table">
                      <thead>
                        <tr>
                          <th>Product</th>
                          <th>List price</th>
                          <th>Minimum price</th>
                          <th>Stock</th>
                          <th>Warranty</th>
                          <th>Shipping</th>
                        </tr>
                      </thead>
                      <tbody>
                        {m.products.map((p) => (
                          <tr key={p.sku}>
                            <td>
                              {p.title || p.sku}
                              <div className="manage-muted">
                                <code>{p.sku}</code>
                              </div>
                            </td>
                            <td>{money(p.listUnitPriceCents, p.currency)}</td>
                            <td>{money(p.floorUnitPriceCents, p.currency)}</td>
                            <td>{p.stock === undefined ? "Not tracked" : p.stock}</td>
                            <td>{p.defaultWarrantyMonths} months</td>
                            <td>{p.defaultShippingDays} days</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                ) : (
                  <p className="manage-muted">This merchant has no products.</p>
                )}
                <details className="manage-details">
                  <summary>Import catalog</summary>
                  <CatalogImport merchant={m} onDone={reload} />
                </details>
              </article>
            ))}
          </div>
        </Section>
      )}

      {!standalone && (
        <Section
          title={admin ? "Independent merchants" : "Available merchants"}
          description={
            admin
              ? "Independent merchants run as separate services and register with the directory."
              : "Merchants publish their products and list prices here. Buyer budgets remain private."
          }
        >
          {admin && (
            <form
              className="manage-panel manage-form"
              onSubmit={(e) => {
                e.preventDefault();
                const form = e.currentTarget;
                const get = formValues(form);
                void action.run(async () => {
                  await send(`/v1/directory/merchants/${encodeURIComponent(get("remoteId"))}`, "PUT", {
                    endpoint: get("endpoint"),
                  });
                  form.reset();
                  reload();
                }, "Merchant registered.");
              }}
            >
              <div className="manage-grid">
                <Field label="Independent merchant ID" name="remoteId" required placeholder="merchant-books" />
                <Field label="Merchant URL" name="endpoint" type="url" required placeholder="http://127.0.0.1:8001" />
              </div>
              <div className="manage-actions">
                <button type="submit" className="btn btn-timber" disabled={action.busy}>
                  Register merchant
                </button>
              </div>
            </form>
          )}
          <div className="manage-toolbar">
            <Field label="Search merchants and products" name="search" value={query} onChange={setQuery} />
          </div>
          <div className="manage-stack">
            {(published.data?.merchants ?? [])
              .filter((m) => !admin || m.remote)
              .filter((m) =>
                matches([m.name, m.agentId, ...(m.catalog ?? []).flatMap((p) => [p.sku, p.title, p.category])]),
              )
              .map((m) => (
                <article className="manage-panel" key={m.agentId}>
                  <div className="manage-row-head">
                    <div>
                      <h3>{m.name}</h3>
                      <div className="manage-muted">
                        <code>{m.agentId}</code>
                        {m.remote && m.endpoint ? ` — ${m.endpoint}` : ""}
                      </div>
                    </div>
                    {admin && m.remote && (
                      <div className="manage-actions">
                        <button
                          type="button"
                          className="btn btn-timber"
                          disabled={action.busy}
                          onClick={() =>
                            void action.run(async () => {
                              await send(`/v1/directory/merchants/${encodeURIComponent(m.agentId)}`, "PUT", {
                                endpoint: m.endpoint,
                              });
                              reload();
                            }, `Refreshed ${m.name}.`)
                          }
                        >
                          Refresh
                        </button>
                        <ConfirmButton
                          label="Remove"
                          question={`Remove ${m.name} from the directory?`}
                          disabled={action.busy}
                          onConfirm={() =>
                            void action.run(async () => {
                              await send(`/v1/directory/merchants/${encodeURIComponent(m.agentId)}`, "DELETE");
                              reload();
                            }, `Removed ${m.name}.`)
                          }
                        />
                      </div>
                    )}
                  </div>
                  <div className="manage-table-wrap">
                    <table className="manage-table">
                      <thead>
                        <tr>
                          <th>Product</th>
                          <th>List price</th>
                          <th>Availability</th>
                          <th>Warranty</th>
                          <th>Shipping</th>
                        </tr>
                      </thead>
                      <tbody>
                        {(m.catalog ?? []).map((p) => (
                          <tr key={p.sku}>
                            <td>
                              {p.title || p.sku}
                              <div className="manage-muted">
                                <code>{p.sku}</code>
                              </div>
                            </td>
                            <td>{money(p.listUnitPriceCents, p.currency)}</td>
                            <td>{p.available ? "Available" : "Out of stock"}</td>
                            <td>{p.defaultWarrantyMonths} months</td>
                            <td>{p.defaultShippingDays} days</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </article>
              ))}
            {published.data &&
              published.data.merchants
                .filter((m) => !admin || m.remote)
                .filter((m) =>
                  matches([m.name, m.agentId, ...(m.catalog ?? []).flatMap((p) => [p.sku, p.title, p.category])]),
                ).length === 0 && (
                <p className="manage-empty">
                  {q
                    ? "No merchants match your search."
                    : admin
                      ? "No independent merchants are registered."
                      : "No merchants are available."}
                </p>
              )}
          </div>
        </Section>
      )}
    </>
  );
}
