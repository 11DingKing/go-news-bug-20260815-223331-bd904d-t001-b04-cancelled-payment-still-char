package service

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"example.com/fulfillment/internal/model"
	"example.com/fulfillment/internal/recovery"
	"example.com/fulfillment/internal/store"
	"example.com/fulfillment/internal/workflow"
)

var (
	ErrInvalidOrder   = errors.New("invalid order")
	ErrTransitionFail = errors.New("transition failed")
)

// ChargeFunc charges an order for the given amount. It is injectable so the
// service has no hard dependency on an external payment provider.
type ChargeFunc func(ctx context.Context, orderID string, amount int64) error

// Service orchestrates the store, workflows, and recovery policies.
type Service struct {
	store      *store.Store
	workflow   *workflow.Registry
	breaker    *recovery.CircuitBreaker
	charge     ChargeFunc
	deadLetter atomic.Int64
}

// New builds a Service backed by the given store and workflow registry.
func New(s *store.Store, r *workflow.Registry) *Service {
	return &Service{
		store:    s,
		workflow: r,
		breaker:  recovery.NewCircuitBreaker(3, 50*time.Millisecond),
	}
}

// CreateOrder validates and persists a new order.
func (svc *Service) CreateOrder(o *model.Order) error {
	if o.ID == "" {
		return fmt.Errorf("%w: empty id", ErrInvalidOrder)
	}
	o.Status = model.StatusCreated
	o.Amount = o.Total()
	return svc.store.Put(o)
}

// Get returns an order by ID.
func (svc *Service) Get(id string) (*model.Order, error) {
	return svc.store.Get(id)
}

// List returns all orders.
func (svc *Service) List() []*model.Order {
	return svc.store.List()
}

// Transition applies a workflow event to an order.
func (svc *Service) Transition(orderID, event string) (*model.Order, error) {
	o, err := svc.store.Get(orderID)
	if err != nil {
		return nil, err
	}
	machine, err := svc.workflow.Get(workflow.WorkflowOrder)
	if err != nil {
		return nil, err
	}
	next, err := machine.Next(string(o.Status), event)
	if err != nil {
		return nil, err
	}
	if err := svc.store.Update(orderID, func(ord *model.Order) error {
		ord.Status = model.Status(next)
		return nil
	}); err != nil {
		return nil, err
	}
	o.Status = model.Status(next)
	return o, nil
}

// Advance moves an order one step forward along the happy path.
func (svc *Service) Advance(orderID string) (*model.Order, error) {
	o, err := svc.store.Get(orderID)
	if err != nil {
		return nil, err
	}
	var event string
	switch o.Status {
	case model.StatusPaid:
		event = "pick"
	case model.StatusPicked:
		event = "ship"
	case model.StatusShipped:
		event = "deliver"
	default:
		return nil, fmt.Errorf("%w: no advance from %s", ErrTransitionFail, o.Status)
	}
	return svc.Transition(orderID, event)
}

// Pay charges the order and marks it paid, using retry and circuit-breaker
// recovery. Terminally failed payments are counted as dead letters.
func (svc *Service) Pay(ctx context.Context, orderID string) (*model.Order, error) {
	o, err := svc.store.Get(orderID)
	if err != nil {
		return nil, err
	}
	if o.Status != model.StatusCreated {
		return nil, fmt.Errorf("%w: cannot pay from %s", ErrTransitionFail, o.Status)
	}
	amount := o.Total()
	if err := svc.breaker.Allow(); err != nil {
		svc.deadLetter.Add(1)
		return nil, err
	}
	charge := svc.charge
	if charge == nil {
		charge = func(context.Context, string, int64) error { return nil }
	}
	if err := recovery.Retry(ctx, 3, time.Millisecond, func() error {
		return charge(ctx, orderID, amount)
	}); err != nil {
		svc.breaker.Record(false)
		svc.deadLetter.Add(1)
		return nil, fmt.Errorf("payment failed: %w", err)
	}
	svc.breaker.Record(true)
	if err := svc.store.Update(orderID, func(ord *model.Order) error {
		ord.Status = model.StatusPaid
		return nil
	}); err != nil {
		return nil, err
	}
	o.Status = model.StatusPaid
	return o, nil
}

// HandleJob is the queue handler: it advances an order referenced by payload.
func (svc *Service) HandleJob(ctx context.Context, payload string) error {
	_, err := svc.Advance(payload)
	return err
}

// DeadLetters returns the number of terminally failed work items.
func (svc *Service) DeadLetters() int64 {
	return svc.deadLetter.Load()
}
