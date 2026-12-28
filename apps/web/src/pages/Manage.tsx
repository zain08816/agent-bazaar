import { useCallback, useEffect, useState } from "react";
import { Navigate, NavLink, useParams } from "react-router-dom";
import { ConfirmButton, Feedback, Field, Section } from "../components/ManageUI";
import { formValues, useAction, useLoad } from "../lib/useManage";
import { getApiKey, request, setApiKey } from "../lib/api";
import { message, send } from "../lib/manage";
import type { Health, Principal } from "../lib/manage";
import { ManageDeals, ManageMandates, ManageNegotiations } from "./ManageBuying";
import { ManageMerchants } from "./ManageMerchants";

type APIKey = { id: string; role: string; agentId: string; createdAt: string };

function Access({ enabled }: { enabled: boolean }) {
  const keys = useLoad<{ keys: APIKey[]; enabled: boolean }>("/v1/keys");
  const [issued, setIssued] = useState<{ key: APIKey; secret: string } | null>(null);
  const action = useAction();

  if (!enabled) {
    return (
      <Section title="API keys">
        <p className="manage-empty">
          Authentication is disabled for this local server. Set <code>AGENT_BAZAAR_API_KEY</code> and restart the server
          to require API keys and issue keys to buyers and merchants.
        </p>
      </Section>
    );
  }
  return (
    <Section title="API keys" description="Give each buyer or merchant its own key. Buyers can access only their own mandates, negotiations, and deals.">
      <Feedback errors={[keys.error, action.error]} notice={action.notice} />
      <form
        className="manage-panel manage-form"
        onSubmit={(e) => {
          e.preventDefault();
          const form = e.currentTarget;
          const get = formValues(form);
          void action.run(async () => {
            const result = await send<{ key: APIKey; secret: string }>("/v1/keys", "POST", {
              role: get("role"),
              agentId: get("agentId"),
            });
            setIssued(result);
            form.reset();
            keys.reload();
          });
        }}
      >
        <div className="manage-grid">
          <div className="manage-field">
            <label htmlFor="key-role">Role</label>
            <select id="key-role" name="role" className="manage-input" defaultValue="buyer">
              <option value="buyer">Buyer</option>
              <option value="merchant">Merchant</option>
            </select>
          </div>
          <Field label="Agent ID" name="agentId" required />
        </div>
        <div className="manage-actions">
          <button type="submit" className="btn btn-brass" disabled={action.busy}>
            Create API key
          </button>
        </div>
      </form>
      {issued && (
        <div className="manage-panel manage-section" role="status">
          <h3>New key for {issued.key.agentId}</h3>
          <p className="manage-muted">Copy this key now. It is shown only once.</p>
          <div className="manage-actions manage-form-end">
            <code className="manage-secret">{issued.secret}</code>
            <button
              type="button"
              className="btn btn-timber"
              onClick={() =>
                void action.run(async () => {
                  await navigator.clipboard.writeText(issued.secret);
                }, "API key copied.")
              }
            >
              Copy key
            </button>
            <button type="button" className="btn btn-timber" onClick={() => setIssued(null)}>
              Done
            </button>
          </div>
        </div>
      )}
      <div className="manage-panel manage-table-wrap manage-form-end">
        <table className="manage-table">
          <thead>
            <tr>
              <th>Agent</th>
              <th>Role</th>
              <th>Created</th>
              <th>
                <span className="sr-only">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {(keys.data?.keys ?? []).map((k) => (
              <tr key={k.id}>
                <td>{k.agentId}</td>
                <td>{k.role === "buyer" ? "Buyer" : "Merchant"}</td>
                <td>{new Date(k.createdAt).toLocaleString()}</td>
                <td>
                  {k.id.startsWith("bootstrap_") ? (
                    <span className="manage-muted">Configured by the server</span>
                  ) : (
                    <ConfirmButton
                      label="Revoke"
                      question={`Revoke the key for ${k.agentId}?`}
                      disabled={action.busy}
                      onConfirm={() =>
                        void action.run(async () => {
                          await send(`/v1/keys/${encodeURIComponent(k.id)}`, "DELETE");
                          if (issued?.key.id === k.id) setIssued(null);
                          keys.reload();
                        }, "API key revoked.")
                      }
                    />
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {keys.data?.keys.length === 0 && <p className="manage-muted">No agent keys have been created.</p>}
      </div>
    </Section>
  );
}

export function Manage() {
  const { section } = useParams();
  const [health, setHealth] = useState<Health | null>(null);
  const [principal, setPrincipal] = useState<Principal | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [key, setKey] = useState("");
  const [session, setSession] = useState(0);
  const [changing, setChanging] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const res = await fetch("/v1/health");
      if (!res.ok) throw new Error(`Unable to read server status (HTTP ${res.status}).`);
      const h = (await res.json()) as Health;
      setHealth(h);
      if (h.authRequired && !getApiKey()) {
        setPrincipal(null);
      } else {
        try {
          const a = await request<{ principal: Principal }>("/v1/auth");
          setPrincipal(a.principal);
        } catch (e) {
          setPrincipal(null);
          setError(message(e));
        }
      }
    } catch (e) {
      setError(message(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function signIn() {
    const candidate = key.trim();
    if (!candidate) return;
    setError("");
    try {
      const res = await fetch("/v1/auth", { headers: { Authorization: `Bearer ${candidate}` } });
      const body = await res.json();
      if (!res.ok) throw new Error(body?.error?.message ?? `HTTP ${res.status}`);
      setApiKey(candidate);
      setPrincipal(body.principal as Principal);
      setKey("");
      setChanging(false);
      setSession((s) => s + 1);
    } catch (e) {
      setError(message(e));
    }
  }

  function signOut() {
    setApiKey("");
    setPrincipal(null);
    setChanging(false);
    setSession((s) => s + 1);
  }

  const standalone = health?.service === "agent-bazaar-merchant";
  const tabs = principal
    ? [
        { id: "merchants", label: "Merchants", show: true },
        { id: "mandates", label: "Mandates", show: !standalone && principal.role !== "merchant" },
        { id: "negotiations", label: "Negotiations", show: !standalone && principal.role !== "merchant" },
        { id: "deals", label: "Deals", show: standalone || principal.role !== "merchant" },
        { id: "access", label: "API keys", show: principal.role === "admin" },
      ].filter((t) => t.show)
    : [];

  return (
    <main className="manage mx-auto max-w-6xl px-4 py-8 sm:px-6">
      <div className="manage-page-head">
        <div>
          <h1>{standalone ? "Merchant management" : "Manage marketplace"}</h1>
          <p className="manage-muted">
            {standalone
              ? "Edit this merchant's catalog and review its deals."
              : "Configure merchants, set buying limits, and review negotiations."}
          </p>
        </div>
        {principal && health?.authRequired && (
          <div className="manage-actions">
            <span className="manage-muted">
              Signed in as {principal.role === "admin" ? "administrator" : `${principal.role} ${principal.agentId}`}
            </span>
            <button type="button" className="btn btn-timber" onClick={() => setChanging((v) => !v)}>
              Switch key
            </button>
            <button type="button" className="btn btn-timber" onClick={signOut}>
              Sign out
            </button>
          </div>
        )}
      </div>

      <Feedback errors={[error]} />
      {loading && <p className="manage-muted">Connecting to the server…</p>}
      {!loading && !health && (
        <button type="button" className="btn btn-timber" onClick={() => void load()}>
          Try again
        </button>
      )}

      {!loading && health && (!principal || changing) && health.authRequired && (
        <form
          className="manage-panel manage-form manage-login"
          onSubmit={(e) => {
            e.preventDefault();
            void signIn();
          }}
        >
          <h2>Sign in</h2>
          <Field
            label="API key"
            name="apiKey"
            type="password"
            value={key}
            onChange={setKey}
            required
            hint="The key is kept for this browser tab until you sign out or close the tab."
          />
          <div className="manage-actions">
            <button type="submit" className="btn btn-brass">
              Sign in
            </button>
          </div>
        </form>
      )}

      {!loading && principal && (
        <>
          <nav className="manage-tabs" aria-label="Marketplace management">
            {tabs.map((t) => (
              <NavLink key={t.id} to={`/manage/${t.id}`} className={({ isActive }) => (isActive ? "active" : "")}>
                {t.label}
              </NavLink>
            ))}
          </nav>
          <div key={session}>
            {!section || !tabs.some((t) => t.id === section) ? (
              <Navigate to={`/manage/${principal.role === "buyer" ? "mandates" : "merchants"}`} replace />
            ) : (
              <>
                {section === "merchants" && <ManageMerchants principal={principal} standalone={standalone} />}
                {section === "mandates" && <ManageMandates principal={principal} />}
                {section === "negotiations" && <ManageNegotiations />}
                {section === "deals" && <ManageDeals />}
                {section === "access" && <Access enabled={!!health?.authRequired} />}
              </>
            )}
          </div>
        </>
      )}
    </main>
  );
}
