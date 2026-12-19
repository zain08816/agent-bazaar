"""Agent Bazaar — negotiation protocol and state machine."""

from agent_bazaar.deal import (
    DealRecord,
    build_deal_record,
    sha256_hex,
    transcript_hash,
    verify_deal_record_hash,
)
from agent_bazaar.mandate import BuyerMandate
from agent_bazaar.policy import MerchantPolicy
from agent_bazaar.serialize import act_from_wire, act_to_wire, make_act, new_act_id
from agent_bazaar.session import (
    GoodsTerms,
    NegotiationAct,
    NegotiationSession,
    ProtocolError,
    SessionState,
)

__version__ = "0.1.0"

__all__ = [
    "BuyerMandate",
    "DealRecord",
    "GoodsTerms",
    "MerchantPolicy",
    "NegotiationAct",
    "NegotiationSession",
    "ProtocolError",
    "SessionState",
    "act_from_wire",
    "act_to_wire",
    "build_deal_record",
    "make_act",
    "new_act_id",
    "sha256_hex",
    "transcript_hash",
    "verify_deal_record_hash",
    "__version__",
]
