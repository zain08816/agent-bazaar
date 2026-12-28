import type { Mandate, Merchant, Negotiation, DealRecord, Scenario } from "./types";

const API_KEY_STORAGE = "agent-bazaar-api-key";

export function getApiKey(): string {
  try {
    return sessionStorage.getItem(API_KEY_STORAGE) ?? "";
  } catch {
    return "";
  }
}

export function setApiKey(key: string) {
  if (key) sessionStorage.setItem(API_KEY_STORAGE, key);
  else sessionStorage.removeItem(API_KEY_STORAGE);
}

export class ApiUnavailableError extends Error {
  constructor(message = "Unable to connect to the Agent Bazaar API") {
    super(message);
    this.name = "ApiUnavailableError";
  }
}

export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  const key = getApiKey();
  try {
    res = await fetch(path, {
      ...init,
      headers: {
        "Content-Type": "application/json",
        ...(key ? { Authorization: `Bearer ${key}` } : {}),
        ...(init?.headers ?? {}),
      },
    });
  } catch {
    throw new ApiUnavailableError();
  }

  const text = await res.text();
  let body: unknown = null;
  if (text) {
    try {
      body = JSON.parse(text);
    } catch {
      body = text;
    }
  }

  if (res.status === 204 && res.ok) return undefined as T;

  if (!res.ok) {
    const err = (body as { error?: { code?: string; message?: string } })?.error;
    throw new Error(err?.message ?? `HTTP ${res.status}`);
  }
  return body as T;
}

export async function checkHealth(): Promise<boolean> {
  try {
    await request<{ ok: boolean }>("/v1/health");
    return true;
  } catch {
    return false;
  }
}

export function fetchScenarios() {
  return request<{ scenarios: Scenario[] }>("/v1/scenarios");
}

export function fetchMerchants() {
  return request<{ merchants: Merchant[] }>("/v1/merchants");
}

export function createNegotiation(body: {
  scenarioId?: string;
  mandate?: Partial<Mandate>;
  buyerAgentId?: string;
  autoRun?: boolean;
  idempotencyKey?: string;
}) {
  return request<Negotiation>("/v1/negotiations", {
    method: "POST",
    body: JSON.stringify(body),
  });
}

export function getNegotiation(id: string) {
  return request<Negotiation>(`/v1/negotiations/${id}`);
}

export function stepNegotiation(id: string) {
  return request<Negotiation>(`/v1/negotiations/${id}/step`, { method: "POST" });
}

export function runNegotiation(id: string) {
  return request<Negotiation>(`/v1/negotiations/${id}/run`, { method: "POST" });
}

export function approveNegotiation(id: string) {
  return request<Negotiation>(`/v1/negotiations/${id}/approve`, { method: "POST" });
}

export function declineNegotiation(id: string) {
  return request<Negotiation>(`/v1/negotiations/${id}/decline`, { method: "POST" });
}

export function verifyDeal(deal: DealRecord) {
  return request<{
    valid: boolean;
    signaturesValid: boolean;
    recordHash: string;
    computedHash: string;
    verifiedAt: string;
  }>("/v1/deals/verify", {
    method: "POST",
    body: JSON.stringify({ deal }),
  });
}
