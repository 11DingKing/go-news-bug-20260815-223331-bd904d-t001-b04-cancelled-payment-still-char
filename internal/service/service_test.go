package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"example.com/fulfillment/internal/model"
	"example.com/fulfillment/internal/store"
	"example.com/fulfillment/internal/workflow"
)

func newSvc() *Service {
	return New(store.New(), workflow.NewRegistry())
}

func TestServiceCreateOrder(t *testing.T) {
	svc := newSvc()
	o := &model.Order{ID: "o1", CustomerID: "c1", Items: []model.Item{{SKU: "x", Price: 50, Qty: 2}}}
	if err := svc.CreateOrder(o); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := svc.Get("o1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != model.StatusCreated {
		t.Fatalf("status = %q", got.Status)
	}
	if got.Amount != 100 {
		t.Fatalf("amount = %d, want 100", got.Amount)
	}
	if err := svc.CreateOrder(&model.Order{}); err == nil {
		t.Fatal("empty id should fail")
	}
}

func TestServiceTransition(t *testing.T) {
	svc := newSvc()
	svc.CreateOrder(&model.Order{ID: "o1", Items: []model.Item{{Price: 10, Qty: 1}}})
	if _, err := svc.Transition("o1", "pay"); err != nil {
		t.Fatalf("pay: %v", err)
	}
	if _, err := svc.Transition("o1", "pick"); err != nil {
		t.Fatalf("pick: %v", err)
	}
	got, _ := svc.Get("o1")
	if got.Status != model.StatusPicked {
		t.Fatalf("status = %q", got.Status)
	}
	if _, err := svc.Transition("o1", "deliver"); err == nil {
		t.Fatal("deliver from picked should fail")
	}
}

func TestServicePayWithRetry(t *testing.T) {
	svc := newSvc()
	svc.CreateOrder(&model.Order{ID: "o1", Items: []model.Item{{Price: 100, Qty: 1}}})
	var calls atomic.Int64
	svc.charge = func(ctx context.Context, orderID string, amount int64) error {
		if calls.Add(1) < 2 {
			return errors.New("bank busy")
		}
		return nil
	}
	o, err := svc.Pay(context.Background(), "o1")
	if err != nil {
		t.Fatalf("pay: %v", err)
	}
	if o.Status != model.StatusPaid {
		t.Fatalf("status = %q", o.Status)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
}

func TestServicePayDeadLetters(t *testing.T) {
	svc := newSvc()
	svc.CreateOrder(&model.Order{ID: "o1", Items: []model.Item{{Price: 100, Qty: 1}}})
	svc.charge = func(ctx context.Context, orderID string, amount int64) error {
		return errors.New("permanent failure")
	}
	if _, err := svc.Pay(context.Background(), "o1"); err == nil {
		t.Fatal("expected pay error")
	}
	if svc.DeadLetters() != 1 {
		t.Fatalf("dead letters = %d, want 1", svc.DeadLetters())
	}
}

func TestServiceAdvance(t *testing.T) {
	svc := newSvc()
	svc.CreateOrder(&model.Order{ID: "o1", Items: []model.Item{{Price: 10, Qty: 1}}})
	svc.Transition("o1", "pay")
	if _, err := svc.Advance("o1"); err != nil {
		t.Fatalf("advance: %v", err)
	}
	got, _ := svc.Get("o1")
	if got.Status != model.StatusPicked {
		t.Fatalf("status = %q", got.Status)
	}
	if _, err := svc.Advance("missing"); err == nil {
		t.Fatal("advance missing should fail")
	}
}

func TestOrderAmountReflectsEveryItem(t *testing.T) {
	svc := newSvc()
	o := &model.Order{
		ID: "o1",
		Items: []model.Item{
			{SKU: "a", Price: 100, Qty: 2},
			{SKU: "b", Price: 30, Qty: 5},
		},
	}
	if err := svc.CreateOrder(o); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, _ := svc.Get("o1")
	// 100*2 + 30*5 = 350
	if got.Amount != 350 {
		t.Fatalf("amount = %d, want 350", got.Amount)
	}
}

func TestOpenCircuitRejectsPaymentWithoutCharging(t *testing.T) {
	svc := newSvc()
	for _, id := range []string{"a", "b", "c", "d"} {
		if err := svc.CreateOrder(&model.Order{ID: id, Items: []model.Item{{Price: 10, Qty: 1}}}); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	// Always-failing charge drives the circuit breaker open.
	svc.charge = func(ctx context.Context, orderID string, amount int64) error {
		return errors.New("provider down")
	}
	for _, id := range []string{"a", "b", "c"} {
		if _, err := svc.Pay(context.Background(), id); err == nil {
			t.Fatalf("pay %s: expected error", id)
		}
	}
	// The breaker is now open; a further payment must be rejected without charging.
	var charged atomic.Int64
	svc.charge = func(ctx context.Context, orderID string, amount int64) error {
		charged.Add(1)
		return nil
	}
	if _, err := svc.Pay(context.Background(), "d"); err == nil {
		t.Fatal("expected pay to be rejected while circuit is open")
	}
	if charged.Load() != 0 {
		t.Fatalf("charged = %d, want 0", charged.Load())
	}
	got, _ := svc.Get("d")
	if got.Status != model.StatusCreated {
		t.Fatalf("status = %q, want created", got.Status)
	}
}

func TestCancelledRequestDoesNotChargeCustomer(t *testing.T) {
	svc := newSvc()
	if err := svc.CreateOrder(&model.Order{ID: "o1", Items: []model.Item{{Price: 10, Qty: 1}}}); err != nil {
		t.Fatalf("create: %v", err)
	}
	var charged atomic.Int64
	svc.charge = func(ctx context.Context, orderID string, amount int64) error {
		charged.Add(1)
		return errors.New("transient")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := svc.Pay(ctx, "o1")
	if err == nil {
		t.Fatal("expected cancelled pay to fail")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if charged.Load() != 0 {
		t.Fatalf("charged = %d, want 0", charged.Load())
	}
}
