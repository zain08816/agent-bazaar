export type GoodsTerms = {
  dealType: string;
  sku: string;
  title?: string;
  quantity: number;
  unitPriceCents: number;
  currency: string;
  warrantyMonths?: number;
  shippingDays?: number;
  returnsDays?: number;
};

export type Mandate = {
  sku: string;
  maxUnitPriceCents: number;
  autoApproveMaxCents: number;
  currency: string;
  quantity: number;
  minWarrantyMonths: number;
  maxShippingDays?: number;
  expiresAt?: string;
  allowedAgentId?: string;
  category?: string;
};

export type PolicyCheck = {
  rule: string;
  passed: boolean;
  detail: string;
};

export type APIError = {
  code: string;
  message: string;
  details?: Record<string, unknown>;
};

export type Act = {
  kind: string;
  actId: string;
  sessionId: string;
  round: number;
  sequence: number;
  sender: string;
  inReplyTo?: string;
  terms?: GoodsTerms;
  commentary?: string;
};

export type Step = {
  index: number;
  kind: string;
  merchantId?: string;
  merchantName?: string;
  summary: string;
  detail?: string;
  act?: Act;
  terms?: GoodsTerms;
  checks?: PolicyCheck[];
  error?: APIError;
  payload?: Record<string, unknown>;
};

export type PaymentAuthorization = {
  token: string;
  dealHash: string;
  amountCents: number;
  currency: string;
  merchantAgentId: string;
  buyerAgentId: string;
  sku: string;
  singleUse: boolean;
  status: string;
  createdAt: string;
  expiresAt: string;
  idempotencyKey?: string;
};

export type Receipt = {
  schema: string;
  negotiationId: string;
  sessionId: string;
  contextId: string;
  acceptedActId: string;
  terms: GoodsTerms;
  parties: {
    buyer: { agentId: string; role?: string };
    merchant: { agentId: string; role?: string };
  };
  transcriptHash: string;
  dealHash: string;
  paymentAuthorization?: PaymentAuthorization;
  ledgerEntry?: Record<string, unknown>;
  receiptHash: string;
};

export type Negotiation = {
  id: string;
  contextId: string;
  scenarioId?: string;
  status: string;
  mandate: Mandate;
  buyerAgentId: string;
  createdAt: string;
  updatedAt: string;
  steps: Step[];
  cursor: number;
  winnerMerchantId?: string;
  winnerTerms?: GoodsTerms;
  payment?: PaymentAuthorization;
  ledger?: Record<string, unknown>;
  receipt?: Receipt;
  webhook?: Record<string, unknown>;
  error?: APIError;
  plainEnglish?: string;
};

export type Scenario = {
  id: string;
  name: string;
  description: string;
  expectedOutcome: string;
  mandate: Mandate;
  buyerAgentId: string;
};

export type Merchant = {
  agentId: string;
  name: string;
  endpoint: string;
  style: string;
  concessionCents: number;
  policy: {
    sku: string;
    title?: string;
    listUnitPriceCents: number;
    floorUnitPriceCents: number;
    currency: string;
    defaultWarrantyMonths: number;
    defaultShippingDays: number;
  };
};

export function formatMoney(cents: number): string {
  const sign = cents < 0 ? "-" : "";
  const abs = Math.abs(cents);
  return `${sign}$${Math.floor(abs / 100)}.${String(abs % 100).padStart(2, "0")}`;
}

export function shortHash(hash: string, n = 12): string {
  if (!hash) return "";
  return hash.length <= n ? hash : `${hash.slice(0, n)}…`;
}
