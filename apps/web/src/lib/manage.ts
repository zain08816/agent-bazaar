import { request } from "./api";
import type { DealRecord, GoodsTerms, Mandate, Merchant } from "./types";

export type VolumeDiscount = { minQuantity: number; discountPercent: number };

export type Product = {
  sku: string;
  title?: string;
  listUnitPriceCents: number;
  floorUnitPriceCents: number;
  currency: string;
  defaultWarrantyMonths: number;
  defaultShippingDays: number;
  defaultReturnsDays: number;
  maxWarrantyMonths: number;
  minShippingDays: number;
  allowedLevers?: string[];
  tags?: string[];
  category?: string;
  stock?: number;
  concessionCents?: number;
  volumeDiscounts?: VolumeDiscount[];
  maxReturnsDays?: number;
  warrantyMonthPriceCents?: number;
  expediteDayPriceCents?: number;
  returnsDayPriceCents?: number;
};

export type MerchantConfig = {
  agentId: string;
  name: string;
  style?: string;
  concessionCents?: number;
  offerTtlSeconds?: number;
  products: Product[];
};

export type ManagedMerchant = { config: MerchantConfig; catalogSync: boolean };

export type SavedMandate = {
  id: string;
  name: string;
  buyerAgentId: string;
  mandate: Mandate;
  updatedAt?: string;
};

export type DealEntry = { negotiationId: string; merchantName: string; deal: DealRecord };

export type Principal = { role: string; agentId?: string };

export type Health = { ok: boolean; service: string; authRequired: boolean };

export type PublicMerchant = Merchant;

export function send<T>(path: string, method: string, body?: unknown): Promise<T> {
  return request<T>(path, {
    method,
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });
}

export function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

export function money(cents: number, currency = "USD"): string {
  return `${(cents / 100).toFixed(2)} ${currency || "USD"}`;
}

export function cents(value: string, label: string): number {
  const v = value.trim();
  if (!/^\d+(\.\d{1,2})?$/.test(v)) {
    throw new Error(`${label} must be a non-negative amount with at most two decimal places.`);
  }
  const [whole, fraction = ""] = v.split(".");
  return Number(whole) * 100 + Number(fraction.padEnd(2, "0"));
}

export function decimal(value?: number): string {
  return value === undefined ? "" : (value / 100).toFixed(2);
}

export function integer(value: string, label: string, min = 0): number {
  if (!/^\d+$/.test(value.trim())) throw new Error(`${label} must be a whole number.`);
  const n = Number(value);
  if (!Number.isSafeInteger(n) || n < min) throw new Error(`${label} must be at least ${min}.`);
  return n;
}

export function list(value: string): string[] {
  return value
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

export function describeTerms(t: GoodsTerms): string {
  const parts = [`${t.quantity} × ${money(t.unitPriceCents, t.currency)}`];
  if (t.warrantyMonths !== undefined) parts.push(`${t.warrantyMonths}-month warranty`);
  if (t.shippingDays !== undefined) parts.push(`ships in ${t.shippingDays} days`);
  if (t.returnsDays !== undefined) parts.push(`${t.returnsDays}-day returns`);
  return parts.join(", ");
}

export function statusLabel(status: string): string {
  if (status === "approval_required") return "Awaiting approval";
  return status.charAt(0).toUpperCase() + status.slice(1).replaceAll("_", " ");
}

export function download(name: string, value: unknown) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(value, null, 2) + "\n"], { type: "application/json" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}

export function newId(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}
