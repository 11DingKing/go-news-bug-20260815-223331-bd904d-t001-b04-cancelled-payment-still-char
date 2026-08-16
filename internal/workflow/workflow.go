package workflow

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidTransition = errors.New("invalid transition")
	ErrUnknownState      = errors.New("unknown state")
	ErrUnknownWorkflow   = errors.New("unknown workflow")
)

const (
	WorkflowOrder    = "order"
	WorkflowPayment  = "payment"
	WorkflowShipment = "shipment"
	WorkflowReturn   = "return"
)

// Transition defines a single allowed state change.
type Transition struct {
	From, Event, To string
}

// Machine is a reusable state-machine definition describing allowed transitions.
type Machine struct {
	name        string
	initial     string
	transitions map[string]map[string]string
}

// NewMachine builds a state machine from a transition table.
func NewMachine(name, initial string, table []Transition) *Machine {
	m := &Machine{
		name:        name,
		initial:     initial,
		transitions: make(map[string]map[string]string),
	}
	for _, t := range table {
		if m.transitions[t.From] == nil {
			m.transitions[t.From] = make(map[string]string)
		}
		m.transitions[t.From][t.Event] = t.To
	}
	return m
}

func (m *Machine) Name() string    { return m.name }
func (m *Machine) Initial() string { return m.initial }

// Next resolves the destination state for an event fired from a given state.
func (m *Machine) Next(from, event string) (string, error) {
	if m.transitions[from] == nil {
		return "", fmt.Errorf("%w: state %q in workflow %q", ErrUnknownState, from, m.name)
	}
	to, ok := m.transitions[from][event]
	if !ok {
		return "", fmt.Errorf("%w: %q/%q in workflow %q", ErrInvalidTransition, from, event, m.name)
	}
	return to, nil
}

// Can reports whether an event is valid from the given state.
func (m *Machine) Can(from, event string) bool {
	_, err := m.Next(from, event)
	return err == nil
}

// Registry holds the four related fulfillment workflows.
type Registry struct {
	machines map[string]*Machine
}

// NewRegistry builds a registry preloaded with all four workflows.
func NewRegistry() *Registry {
	r := &Registry{machines: make(map[string]*Machine)}
	r.Register(OrderWorkflow())
	r.Register(PaymentWorkflow())
	r.Register(ShipmentWorkflow())
	r.Register(ReturnWorkflow())
	return r
}

func (r *Registry) Register(m *Machine) {
	r.machines[m.Name()] = m
}

func (r *Registry) Get(name string) (*Machine, error) {
	m, ok := r.machines[name]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownWorkflow, name)
	}
	return m, nil
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.machines))
	for n := range r.machines {
		names = append(names, n)
	}
	return names
}

// OrderWorkflow models the order fulfillment lifecycle.
func OrderWorkflow() *Machine {
	return NewMachine(WorkflowOrder, "created", []Transition{
		{"created", "pay", "paid"},
		{"created", "cancel", "cancelled"},
		{"paid", "pick", "picked"},
		{"paid", "cancel", "cancelled"},
		{"picked", "ship", "shipped"},
		{"shipped", "deliver", "delivered"},
		{"paid", "fail", "failed"},
		{"picked", "fail", "failed"},
	})
}

// PaymentWorkflow models authorization, capture, and refund.
func PaymentWorkflow() *Machine {
	return NewMachine(WorkflowPayment, "pending", []Transition{
		{"pending", "authorize", "authorized"},
		{"authorized", "capture", "captured"},
		{"captured", "refund", "refunded"},
		{"pending", "decline", "declined"},
		{"authorized", "void", "voided"},
	})
}

// ShipmentWorkflow models dispatch and delivery tracking.
func ShipmentWorkflow() *Machine {
	return NewMachine(WorkflowShipment, "label_created", []Transition{
		{"label_created", "dispatch", "dispatched"},
		{"dispatched", "in_transit", "in_transit"},
		{"in_transit", "deliver", "delivered"},
		{"in_transit", "return", "returned"},
		{"dispatched", "lose", "lost"},
	})
}

// ReturnWorkflow models the returns and refund process.
func ReturnWorkflow() *Machine {
	return NewMachine(WorkflowReturn, "requested", []Transition{
		{"requested", "approve", "approved"},
		{"approved", "receive", "received"},
		{"received", "refund", "refunded"},
		{"requested", "reject", "rejected"},
	})
}
