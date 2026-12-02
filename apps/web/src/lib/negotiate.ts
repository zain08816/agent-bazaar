export type Party = "buyer" | "merchant";
export type ActKind = "offer" | "counteroffer" | "accept" | "reject" | "withdraw";

export type GoodsTerms = {
  dealType: "goods";
  sku: string;
  title?: string;
  quantity: number;
  unitPriceCents: number;
  currency: string;
  warrantyMonths?: number;
  shippingDays?: number;
  returnsDays?: number;
};

export type NegotiationAct = {
  kind: ActKind;
  actId: string;
  sessionId: string;
  round: number;
  sequence: number;
  sender: Party;
  inReplyTo: string | null;
  terms?: GoodsTerms;
};

export type TimelineItem = {
  merchantId: string;
  merchantName: string;
  kind: string;
  terms?: GoodsTerms;
  commentary?: string;
  recordHash?: string;
};

export type MerchantSpec = {
  id: string;
  name: string;
  style: "premium" | "budget" | "warranty";
  listUnitPriceCents: number;
  floorUnitPriceCents: number;
  defaultWarrantyMonths: number;
  defaultShippingDays: number;
  concessionCents: number;
};

export type Mandate = {
  sku: string;
  maxUnitPriceCents: number;
  minWarrantyMonths: number;
  currency: string;
  quantity: number;
};

export type DemoResult = {
  contextId: string;
  timeline: TimelineItem[];
  winnerName: string | null;
  winnerTerms: GoodsTerms | null;
  winnerHash: string | null;
};

function id(prefix: string): string {
  return `${prefix}-${Math.random().toString(16).slice(2, 10)}`;
}

function sha256SyncFallback(input: string): string {
  // Lightweight deterministic hash for demo display (not cryptographic parity with Python).
  // Uses FNV-1a 64-bit expanded to 64 hex chars for stable UI hashes.
  let h1 = 0x811c9dc5;
  let h2 = 0x811c9dc5 ^ 0xabcdef;
  for (let i = 0; i < input.length; i += 1) {
    const c = input.charCodeAt(i);
    h1 ^= c;
    h1 = Math.imul(h1, 0x01000193);
    h2 ^= c + i;
    h2 = Math.imul(h2, 0x01000193);
  }
  const part = (n: number) => (n >>> 0).toString(16).padStart(8, "0");
  return `${part(h1)}${part(h2)}${part(h1 ^ h2)}${part(~h1)}${part(h2 ^ 0x9e3779b9)}${part(h1 + h2)}${part(h1 * 31)}${part(h2 * 17)}`.slice(0, 64);
}

async function sha256Hex(value: unknown): Promise<string> {
  const canonical = JSON.stringify(value, Object.keys(value as object).sort());
  if (globalThis.crypto?.subtle) {
    const bytes = new TextEncoder().encode(
      typeof value === "string" ? value : JSON.stringify(value, Object.keys(value as object).sort()),
    );
    const digest = await crypto.subtle.digest("SHA-256", bytes);
    return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
  }
  return sha256SyncFallback(canonical);
}

function allows(mandate: Mandate, terms: GoodsTerms): boolean {
  if (terms.sku !== mandate.sku) return false;
  if (terms.currency !== mandate.currency) return false;
  if (terms.quantity !== mandate.quantity) return false;
  if (terms.unitPriceCents > mandate.maxUnitPriceCents) return false;
  if ((terms.warrantyMonths ?? 0) < mandate.minWarrantyMonths) return false;
  return true;
}

function merchantCounter(spec: MerchantSpec, incoming: GoodsTerms): GoodsTerms | "accept" {
  const comfort = spec.floorUnitPriceCents + spec.concessionCents;
  const warranty = Math.max(incoming.warrantyMonths ?? spec.defaultWarrantyMonths, spec.defaultWarrantyMonths);
  if (incoming.unitPriceCents >= comfort) {
    if (spec.style === "warranty" && warranty < 24) {
      // keep going
    } else {
      return "accept";
    }
  }

  let target = Math.max(
    spec.floorUnitPriceCents,
    Math.floor((incoming.unitPriceCents + comfort) / 2),
  );
  let nextWarranty = warranty;
  let shipping = incoming.shippingDays ?? spec.defaultShippingDays;

  if (spec.style === "premium") {
    target = Math.max(target, spec.floorUnitPriceCents + 200);
  } else if (spec.style === "budget") {
    target = Math.max(spec.floorUnitPriceCents, Math.min(target, comfort));
  } else {
    nextWarranty = Math.max(nextWarranty, 24);
  }

  return {
    dealType: "goods",
    sku: incoming.sku,
    title: incoming.title,
    quantity: incoming.quantity,
    unitPriceCents: target,
    currency: incoming.currency,
    warrantyMonths: nextWarranty,
    shippingDays: shipping,
    returnsDays: incoming.returnsDays ?? 30,
  };
}

type Session = {
  sequence: number;
  round: number;
  turn: Party;
  latestOfferId: string | null;
  state: "negotiating" | "completed" | "withdrawn";
  accepted?: GoodsTerms;
  transcript: NegotiationAct[];
};

function applyBuyer(
  session: Session,
  act: NegotiationAct,
): void {
  session.transcript.push(act);
  session.sequence = act.sequence;
  if (act.kind === "offer" || act.kind === "counteroffer") {
    session.round = act.round;
    session.latestOfferId = act.actId;
    session.turn = "merchant";
  } else if (act.kind === "accept") {
    const last = [...session.transcript].reverse().find((a) => a.terms);
    session.accepted = last?.terms;
    session.state = "completed";
  } else if (act.kind === "withdraw") {
    session.state = "withdrawn";
  }
}

export const DEFAULT_MERCHANTS: MerchantSpec[] = [
  {
    id: "merchant-premium",
    name: "Premium Audio Co",
    style: "premium",
    listUnitPriceCents: 8999,
    floorUnitPriceCents: 8200,
    defaultWarrantyMonths: 12,
    defaultShippingDays: 2,
    concessionCents: 250,
  },
  {
    id: "merchant-budget",
    name: "Budget Electronics",
    style: "budget",
    listUnitPriceCents: 8499,
    floorUnitPriceCents: 7400,
    defaultWarrantyMonths: 12,
    defaultShippingDays: 5,
    concessionCents: 100,
  },
  {
    id: "merchant-warranty",
    name: "Warranty Plus Shop",
    style: "warranty",
    listUnitPriceCents: 8799,
    floorUnitPriceCents: 7600,
    defaultWarrantyMonths: 24,
    defaultShippingDays: 4,
    concessionCents: 180,
  },
];

export const DEFAULT_MANDATE: Mandate = {
  sku: "WH-1000XM5",
  maxUnitPriceCents: 8000,
  minWarrantyMonths: 24,
  currency: "USD",
  quantity: 1,
};

export async function runShoppingTrip(
  mandate: Mandate = DEFAULT_MANDATE,
  merchants: MerchantSpec[] = DEFAULT_MERCHANTS,
): Promise<DemoResult> {
  const contextId = id("ctx");
  const timeline: TimelineItem[] = [];
  const deals: { name: string; terms: GoodsTerms; hash: string }[] = [];

  for (const merchant of merchants) {
    const sessionId = id("task");
    const session: Session = {
      sequence: 0,
      round: 0,
      turn: "buyer",
      latestOfferId: null,
      state: "negotiating",
      transcript: [],
    };

    const openPrice = Math.min(
      mandate.maxUnitPriceCents,
      Math.max(merchant.floorUnitPriceCents, mandate.maxUnitPriceCents - 300),
    );
    const opening: GoodsTerms = {
      dealType: "goods",
      sku: mandate.sku,
      title: "Sony WH-1000XM5",
      quantity: mandate.quantity,
      unitPriceCents: openPrice,
      currency: mandate.currency,
      warrantyMonths: Math.max(mandate.minWarrantyMonths, merchant.defaultWarrantyMonths),
      shippingDays: merchant.defaultShippingDays,
      returnsDays: 30,
    };

    const offer: NegotiationAct = {
      kind: "offer",
      actId: id("act"),
      sessionId,
      round: 1,
      sequence: 1,
      sender: "buyer",
      inReplyTo: null,
      terms: opening,
    };
    applyBuyer(session, offer);
    timeline.push({
      merchantId: merchant.id,
      merchantName: merchant.name,
      kind: "offer",
      terms: opening,
    });

    for (let step = 0; step < 8; step += 1) {
      if (session.state !== "negotiating") break;

      if (session.turn === "merchant") {
        const latest = [...session.transcript].reverse().find((a) => a.terms)?.terms;
        if (!latest) break;
        const decision = merchantCounter(merchant, latest);
        if (decision === "accept") {
          const accept: NegotiationAct = {
            kind: "accept",
            actId: id("act"),
            sessionId,
            round: session.round,
            sequence: session.sequence + 1,
            sender: "merchant",
            inReplyTo: session.latestOfferId,
          };
          session.transcript.push(accept);
          session.sequence = accept.sequence;
          session.accepted = latest;
          session.state = "completed";
          timeline.push({
            merchantId: merchant.id,
            merchantName: merchant.name,
            kind: "accept",
            commentary: `${merchant.name}: Agreed — locking these terms.`,
            terms: latest,
          });
        } else {
          const counter: NegotiationAct = {
            kind: "counteroffer",
            actId: id("act"),
            sessionId,
            round: session.round + 1,
            sequence: session.sequence + 1,
            sender: "merchant",
            inReplyTo: session.latestOfferId,
            terms: decision,
          };
          session.transcript.push(counter);
          session.sequence = counter.sequence;
          session.round = counter.round;
          session.latestOfferId = counter.actId;
          session.turn = "buyer";
          timeline.push({
            merchantId: merchant.id,
            merchantName: merchant.name,
            kind: "counteroffer",
            terms: decision,
            commentary: `${merchant.name}: Counter at $${(decision.unitPriceCents / 100).toFixed(2)}.`,
          });
        }
        continue;
      }

      // buyer turn
      const latest = [...session.transcript].reverse().find((a) => a.terms)?.terms;
      if (!latest) break;
      if (allows(mandate, latest)) {
        const accept: NegotiationAct = {
          kind: "accept",
          actId: id("act"),
          sessionId,
          round: session.round,
          sequence: session.sequence + 1,
          sender: "buyer",
          inReplyTo: session.latestOfferId,
        };
        session.transcript.push(accept);
        session.sequence = accept.sequence;
        session.accepted = latest;
        session.state = "completed";
        timeline.push({
          merchantId: merchant.id,
          merchantName: merchant.name,
          kind: "accept",
          terms: latest,
        });
      } else if (session.round >= 5) {
        const withdraw: NegotiationAct = {
          kind: "withdraw",
          actId: id("act"),
          sessionId,
          round: session.round,
          sequence: session.sequence + 1,
          sender: "buyer",
          inReplyTo: session.latestOfferId,
        };
        session.transcript.push(withdraw);
        session.state = "withdrawn";
        timeline.push({
          merchantId: merchant.id,
          merchantName: merchant.name,
          kind: "withdraw",
        });
      } else {
        const nextPrice = Math.min(
          mandate.maxUnitPriceCents,
          Math.max(
            merchant.floorUnitPriceCents,
            Math.floor((latest.unitPriceCents + mandate.maxUnitPriceCents) / 2),
          ),
        );
        const terms: GoodsTerms = {
          ...latest,
          unitPriceCents: nextPrice,
          warrantyMonths: Math.max(mandate.minWarrantyMonths, latest.warrantyMonths ?? 0),
        };
        const counter: NegotiationAct = {
          kind: "counteroffer",
          actId: id("act"),
          sessionId,
          round: session.round + 1,
          sequence: session.sequence + 1,
          sender: "buyer",
          inReplyTo: session.latestOfferId,
          terms,
        };
        applyBuyer(session, counter);
        timeline.push({
          merchantId: merchant.id,
          merchantName: merchant.name,
          kind: "counteroffer",
          terms,
        });
      }
    }

    if (session.state === "completed" && session.accepted && allows(mandate, session.accepted)) {
      const hash = await sha256Hex({
        contextId,
        merchant: merchant.id,
        terms: session.accepted,
        acts: session.transcript.map((a) => a.actId),
      });
      timeline.push({
        merchantId: merchant.id,
        merchantName: merchant.name,
        kind: "deal-record",
        terms: session.accepted,
        recordHash: hash,
      });
      deals.push({ name: merchant.name, terms: session.accepted, hash });
    }
  }

  deals.sort((a, b) => {
    if (a.terms.unitPriceCents !== b.terms.unitPriceCents) {
      return a.terms.unitPriceCents - b.terms.unitPriceCents;
    }
    const wa = a.terms.warrantyMonths ?? 0;
    const wb = b.terms.warrantyMonths ?? 0;
    if (wa !== wb) return wb - wa;
    return (a.terms.shippingDays ?? 99) - (b.terms.shippingDays ?? 99);
  });

  const winner = deals[0] ?? null;
  return {
    contextId,
    timeline,
    winnerName: winner?.name ?? null,
    winnerTerms: winner?.terms ?? null,
    winnerHash: winner?.hash ?? null,
  };
}

export function money(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`;
}
