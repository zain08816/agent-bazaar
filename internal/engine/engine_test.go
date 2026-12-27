package engine

import (
	"testing"
	"time"

	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

func TestWithinMandateCompletesDeal(t *testing.T) {
	e := New()
	n, err := e.Demo(ScenarioWithinMandate, true)
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusCompleted {
		t.Fatalf("status %s error=%v", n.Status, n.Error)
	}
	if n.Deal == nil {
		t.Fatal("expected deal record")
	}
	ok, _, err := agentbazaar.VerifyDealRecord(n.Deal)
	if err != nil || !ok {
		t.Fatalf("deal verification failed: %v ok=%v", err, ok)
	}
}

func TestNeedsApprovalThenApprove(t *testing.T) {
	e := New()
	n, err := e.Create(CreateRequest{ScenarioID: ScenarioNeedsApproval, AutoRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusApprovalRequired {
		t.Fatalf("expected approval_required, got %s (%v)", n.Status, n.Error)
	}
	n2, err := e.Approve(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n2.Status != StatusCompleted || n2.Deal == nil {
		t.Fatalf("status %s deal=%v", n2.Status, n2.Deal)
	}
}

func TestNeedsApprovalDecline(t *testing.T) {
	e := New()
	n, err := e.Create(CreateRequest{ScenarioID: ScenarioNeedsApproval, AutoRun: true})
	if err != nil {
		t.Fatal(err)
	}
	n2, err := e.Decline(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n2.Status != StatusDeclined {
		t.Fatalf("status %s", n2.Status)
	}
	if n2.Deal != nil {
		t.Fatal("declined negotiation should not create a deal record")
	}
}

func TestHardCapExceeded(t *testing.T) {
	e := New()
	n, err := e.Demo(ScenarioHardCap, true)
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusRejected {
		t.Fatalf("status %s", n.Status)
	}
	if n.Error == nil || n.Error.Code != agentbazaar.ErrMandateExceeded {
		t.Fatalf("error %v", n.Error)
	}
}

func TestExpiredMandate(t *testing.T) {
	e := New()
	n, err := e.Demo(ScenarioExpired, true)
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusRejected || n.Error == nil || n.Error.Code != agentbazaar.ErrMandateExpired {
		t.Fatalf("status %s error %v", n.Status, n.Error)
	}
}

func TestUnknownAgent(t *testing.T) {
	e := New()
	n, err := e.Demo(ScenarioUnknownAgent, true)
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusRejected || n.Error == nil || n.Error.Code != agentbazaar.ErrAgentUnregistered {
		t.Fatalf("status %s error %v", n.Status, n.Error)
	}
}

func TestStepByStep(t *testing.T) {
	e := New()
	n, err := e.Create(CreateRequest{ScenarioID: ScenarioWithinMandate})
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Steps) < 1 {
		t.Fatal("expected start step revealed")
	}
	if n.Status != StatusRunning {
		t.Fatalf("fresh negotiation should be running, got %s", n.Status)
	}
	if n.Deal != nil {
		t.Fatal("deal record must remain hidden until revealed")
	}
	prev := len(n.Steps)
	for i := 0; i < 80; i++ {
		n, err = e.Step(n.ID)
		if err != nil {
			t.Fatal(err)
		}
		if n.Status == StatusCompleted {
			break
		}
		if n.Status != StatusRunning {
			t.Fatalf("unexpected mid-flight status %s at step count %d", n.Status, len(n.Steps))
		}
		if len(n.Steps) < prev {
			t.Fatal("steps should not shrink")
		}
		prev = len(n.Steps)
	}
	if n.Status != StatusCompleted {
		t.Fatalf("did not complete: %s after %d steps", n.Status, len(n.Steps))
	}
	if n.Deal == nil {
		t.Fatal("expected deal record after completion")
	}
}

func TestRunToPauseCompletesDeal(t *testing.T) {
	e := New()
	n, err := e.Create(CreateRequest{ScenarioID: ScenarioWithinMandate})
	if err != nil {
		t.Fatal(err)
	}
	n, err = e.RunToPause(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusCompleted {
		t.Fatalf("status %s", n.Status)
	}
	if len(n.Steps) < 5 {
		t.Fatalf("expected full timeline, got %d steps", len(n.Steps))
	}
	if n.Deal == nil {
		t.Fatal("expected deal record after run")
	}
}

func TestIdempotency(t *testing.T) {
	e := New()
	a, err := e.Create(CreateRequest{
		ScenarioID:     ScenarioWithinMandate,
		IdempotencyKey: "key-1",
		AutoRun:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.Create(CreateRequest{
		ScenarioID:     ScenarioWithinMandate,
		IdempotencyKey: "key-1",
		AutoRun:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID {
		t.Fatalf("expected same negotiation %s vs %s", a.ID, b.ID)
	}
	_, err = e.Create(CreateRequest{
		ScenarioID:     ScenarioWithinMandate,
		IdempotencyKey: "key-1",
		Mandate: &agentbazaar.Mandate{
			MaxUnitPriceCents: 1, // conflict
		},
	})
	if err == nil || err.(*agentbazaar.APIError).Code != agentbazaar.ErrIdempotencyConflict {
		t.Fatalf("expected IDEMPOTENCY_CONFLICT, got %v", err)
	}
}

func TestRunToPause(t *testing.T) {
	e := New()
	n, err := e.Create(CreateRequest{ScenarioID: ScenarioNeedsApproval})
	if err != nil {
		t.Fatal(err)
	}
	n, err = e.RunToPause(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusApprovalRequired {
		t.Fatalf("status %s at %s", n.Status, time.Now())
	}
}
