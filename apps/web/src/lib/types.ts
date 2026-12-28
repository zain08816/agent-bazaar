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

export type TermPreferences = {
  warrantyMonthValueCents?: number;
  shippingDayValueCents?: number;
  returnsDayValueCents?: number;
  preferredWarrantyMonths?: number;
  preferredShippingDays?: number;
  preferredReturnsDays?: number;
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
  maxTotalCents?: number;
  minReturnsDays?: number;
  openingPriceCents?: number;
  requireApproval?: boolean;
  allowedMerchants?: string[];
  preferences?: TermPreferences;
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
  schema: string;
  actId: string;
  sessionId: string;
  round: number;
  sequence: number;
  sender: string;
  inReplyTo?: string | null;
  timestamp: string;
  expiresAt?: string | null;
  payload: {
    terms?: GoodsTerms;
    commentary?: string;
    reason?: string;
  };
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

export type DealRecord = {
  schema: string;
  sessionId: string;
  contextId: string;
  acceptedActId: string;
  terms: GoodsTerms;
  parties: {
    buyer: { agentId: string; endpoint?: string };
    merchant: { agentId: string; endpoint?: string };
  };
  transcriptHash: string;
  recordHash: string;
  signatures?: {
    party: string;
    agentId: string;
    algorithm: string;
    publicKey: string;
    value: string;
  }[];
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
  deal?: DealRecord;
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

export type PublicProduct = {
  sku: string;
  title?: string;
  listUnitPriceCents: number;
  currency: string;
  defaultWarrantyMonths: number;
  defaultShippingDays: number;
  defaultReturnsDays: number;
  category?: string;
  tags?: string[];
  available: boolean;
};

export type Merchant = {
  agentId: string;
  name: string;
  endpoint: string;
  publicKey?: string;
  catalog: PublicProduct[];
  remote?: boolean;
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
