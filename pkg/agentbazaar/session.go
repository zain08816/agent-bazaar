package agentbazaar

// Apply applies a structured act to the negotiation session state machine.
func (s *NegotiationSession) Apply(act Act) error {
	// Apply changes to a copy so that an invalid act leaves the session unchanged.
	next := *s
	if err := next.apply(act); err != nil {
		return err
	}
	*s = next
	return nil
}

func (s *NegotiationSession) apply(act Act) error {
	if act.SessionID != "" && act.SessionID != s.SessionID {
		return &APIError{Code: ErrInvalidAct, Message: "Act belongs to a different session"}
	}
	if act.Sender != PartyBuyer && act.Sender != PartyMerchant {
		return &APIError{Code: ErrInvalidAct, Message: "Sender must be buyer or merchant"}
	}
	for _, previous := range s.Transcript {
		if act.ActID != "" && previous.ActID == act.ActID {
			return &APIError{Code: ErrInvalidAct, Message: "Duplicate actId"}
		}
	}
	switch s.State {
	case StateCompleted, StateRejected, StateWithdrawn, StateExpired, StateDeclined:
		return &APIError{Code: ErrSessionTerminal, Message: "Session is " + string(s.State)}
	}

	expected := s.Sequence + 1
	if act.Sequence != expected {
		return &APIError{
			Code:    ErrInvalidSequence,
			Message: fmtExpectedSequence(expected, act.Sequence),
		}
	}

	switch act.Kind {
	case ActWithdraw:
		return s.applyWithdraw(act)
	case ActOffer, ActCounteroffer:
		return s.applyOffer(act)
	case ActAccept:
		return s.applyAccept(act)
	case ActReject:
		return s.applyReject(act)
	default:
		return &APIError{Code: ErrUnknownAct, Message: "Unknown act kind: " + string(act.Kind)}
	}
}

func fmtExpectedSequence(expected, got int) string {
	return "Expected sequence " + itoa(expected) + ", got " + itoa(got)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func (s *NegotiationSession) assertTurn(sender Party) error {
	if s.CurrentTurn != nil && *s.CurrentTurn != sender {
		return &APIError{
			Code:    ErrNotYourTurn,
			Message: "Expected turn holder " + string(*s.CurrentTurn) + ", got " + string(sender),
		}
	}
	return nil
}

func (s *NegotiationSession) applyOffer(act Act) error {
	if act.Kind == ActOffer {
		if s.State != StateActive {
			return &APIError{Code: ErrSessionWrongState, Message: "Offer only allowed in ACTIVE"}
		}
		if act.Sender != s.Initiator {
			return &APIError{Code: ErrNotYourTurn, Message: "Only initiator may send opening offer"}
		}
		s.Round = 1
		s.State = StateNegotiating
		receiver := PartyMerchant
		if act.Sender == PartyMerchant {
			receiver = PartyBuyer
		}
		s.CurrentTurn = &receiver
	} else {
		if s.State != StateNegotiating {
			return &APIError{Code: ErrSessionWrongState, Message: "Counteroffer requires NEGOTIATING"}
		}
		if err := s.assertTurn(act.Sender); err != nil {
			return err
		}
		if s.LatestOfferActID == nil || act.InReplyTo == nil || *act.InReplyTo != *s.LatestOfferActID {
			return &APIError{Code: ErrInvalidReply, Message: "inReplyTo must reference latest offer"}
		}
		s.Round++
		if s.MaxRounds > 0 && s.Round > s.MaxRounds {
			return &APIError{Code: ErrMaxRounds, Message: "Maximum negotiation rounds exceeded"}
		}
		receiver := PartyMerchant
		if act.Sender == PartyMerchant {
			receiver = PartyBuyer
		}
		s.CurrentTurn = &receiver
	}

	if act.Terms == nil {
		return &APIError{Code: ErrInvalidAct, Message: "Offer acts require terms"}
	}
	if s.Currency == "" {
		s.Currency = act.Terms.Currency
		s.SKU = act.Terms.SKU
	} else {
		if act.Terms.Currency != s.Currency {
			return &APIError{Code: ErrInvalidAct, Message: "Currency immutable after first offer"}
		}
		if act.Terms.SKU != s.SKU {
			return &APIError{Code: ErrInvalidAct, Message: "SKU immutable after first offer"}
		}
	}

	s.commit(act)
	id := act.ActID
	s.LatestOfferActID = &id
	return nil
}

func (s *NegotiationSession) applyAccept(act Act) error {
	if s.State != StateNegotiating {
		return &APIError{Code: ErrSessionWrongState, Message: "Accept requires NEGOTIATING"}
	}
	if err := s.assertTurn(act.Sender); err != nil {
		return err
	}
	if s.LatestOfferActID == nil || act.InReplyTo == nil || *act.InReplyTo != *s.LatestOfferActID {
		return &APIError{Code: ErrInvalidReply, Message: "Accept must reference latest offer"}
	}
	if len(s.Transcript) == 0 || s.Transcript[len(s.Transcript)-1].Terms == nil {
		return &APIError{Code: ErrInvalidAct, Message: "Cannot accept offer without terms"}
	}
	latest := s.Transcript[len(s.Transcript)-1]
	s.commit(act)
	terms := *latest.Terms
	s.AcceptedTerms = &terms
	s.State = StateCompleted
	s.CurrentTurn = nil
	return nil
}

func (s *NegotiationSession) applyReject(act Act) error {
	if s.State != StateNegotiating {
		return &APIError{Code: ErrSessionWrongState, Message: "Reject requires NEGOTIATING"}
	}
	if err := s.assertTurn(act.Sender); err != nil {
		return err
	}
	if s.LatestOfferActID == nil || act.InReplyTo == nil || *act.InReplyTo != *s.LatestOfferActID {
		return &APIError{Code: ErrInvalidReply, Message: "Reject must reference latest offer"}
	}
	s.commit(act)
	if s.MaxRounds > 0 && s.Round >= s.MaxRounds {
		s.State = StateRejected
		s.CurrentTurn = nil
	} else {
		sender := act.Sender
		s.CurrentTurn = &sender
	}
	return nil
}

func (s *NegotiationSession) applyWithdraw(act Act) error {
	s.commit(act)
	s.State = StateWithdrawn
	s.CurrentTurn = nil
	return nil
}

func (s *NegotiationSession) commit(act Act) {
	s.Sequence = act.Sequence
	s.Transcript = append(s.Transcript, act)
}

// NewSession creates an ACTIVE negotiation session.
func NewSession(sessionID, buyerAgentID, merchantAgentID string, initiator Party, maxRounds int) *NegotiationSession {
	if maxRounds <= 0 {
		maxRounds = 10
	}
	return &NegotiationSession{
		SessionID:       sessionID,
		BuyerAgentID:    buyerAgentID,
		MerchantAgentID: merchantAgentID,
		Initiator:       initiator,
		MaxRounds:       maxRounds,
		State:           StateActive,
		Transcript:      []Act{},
	}
}
