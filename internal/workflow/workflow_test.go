package workflow

import (
	"errors"
	"testing"
)

func TestOrderWorkflowHappyPath(t *testing.T) {
	m := OrderWorkflow()
	steps := []struct {
		event string
		want  string
	}{
		{"pay", "paid"},
		{"pick", "picked"},
		{"ship", "shipped"},
		{"deliver", "delivered"},
	}
	state := m.Initial()
	for _, s := range steps {
		next, err := m.Next(state, s.event)
		if err != nil {
			t.Fatalf("Next(%q,%q): %v", state, s.event, err)
		}
		if next != s.want {
			t.Fatalf("Next(%q,%q) = %q, want %q", state, s.event, next, s.want)
		}
		state = next
	}
}

func TestOrderWorkflowInvalidTransition(t *testing.T) {
	m := OrderWorkflow()
	_, err := m.Next("created", "deliver")
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected ErrInvalidTransition, got %v", err)
	}
}

func TestOrderWorkflowCancel(t *testing.T) {
	m := OrderWorkflow()
	next, err := m.Next("created", "cancel")
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if next != "cancelled" {
		t.Fatalf("cancel = %q, want cancelled", next)
	}
	if m.Can("cancelled", "pay") {
		t.Fatal("cancelled should not allow pay")
	}
}

func TestPaymentWorkflow(t *testing.T) {
	m := PaymentWorkflow()
	if m.Initial() != "pending" {
		t.Fatalf("initial = %q", m.Initial())
	}
	next, err := m.Next("pending", "authorize")
	if err != nil || next != "authorized" {
		t.Fatalf("authorize: %v %q", err, next)
	}
	next, err = m.Next("authorized", "capture")
	if err != nil || next != "captured" {
		t.Fatalf("capture: %v %q", err, next)
	}
}

func TestShipmentWorkflow(t *testing.T) {
	m := ShipmentWorkflow()
	next, err := m.Next("dispatched", "in_transit")
	if err != nil || next != "in_transit" {
		t.Fatalf("in_transit: %v %q", err, next)
	}
}

func TestReturnWorkflow(t *testing.T) {
	m := ReturnWorkflow()
	next, err := m.Next("requested", "approve")
	if err != nil || next != "approved" {
		t.Fatalf("approve: %v %q", err, next)
	}
	_, err = m.Next("approved", "approve")
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected invalid, got %v", err)
	}
}

func TestRegistryGet(t *testing.T) {
	r := NewRegistry()
	m, err := r.Get(WorkflowOrder)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if m.Name() != WorkflowOrder {
		t.Fatalf("name = %q", m.Name())
	}
	if len(r.Names()) != 4 {
		t.Fatalf("names = %d, want 4", len(r.Names()))
	}
}

func TestRegistryUnknown(t *testing.T) {
	r := NewRegistry()
	_, err := r.Get("nope")
	if !errors.Is(err, ErrUnknownWorkflow) {
		t.Fatalf("expected ErrUnknownWorkflow, got %v", err)
	}
}
