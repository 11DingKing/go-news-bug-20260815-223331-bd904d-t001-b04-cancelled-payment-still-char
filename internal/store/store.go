package store

import (
	"errors"
	"sync"
	"time"

	"example.com/fulfillment/internal/model"
)

var (
	ErrNotFound = errors.New("order not found")
	ErrConflict = errors.New("order already exists")
)

// Store is a concurrency-safe in-memory order store.
type Store struct {
	mu     sync.RWMutex
	orders map[string]*model.Order
}

func New() *Store {
	return &Store{orders: make(map[string]*model.Order)}
}

// Put inserts a new order. It returns ErrConflict on duplicate IDs.
func (s *Store) Put(o *model.Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.orders[o.ID]; exists {
		return ErrConflict
	}
	if o.CreatedAt.IsZero() {
		o.CreatedAt = time.Now()
	}
	o.UpdatedAt = time.Now()
	cp := *o
	s.orders[o.ID] = &cp
	return nil
}

// Get returns a copy of the order with the given ID.
func (s *Store) Get(id string) (*model.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *o
	return &cp, nil
}

// Update mutates the stored order under the write lock.
func (s *Store) Update(id string, fn func(*model.Order) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return ErrNotFound
	}
	if err := fn(o); err != nil {
		return err
	}
	o.UpdatedAt = time.Now()
	return nil
}

// List returns copies of all stored orders.
func (s *Store) List() []*model.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Order, 0, len(s.orders))
	for _, o := range s.orders {
		cp := *o
		out = append(out, &cp)
	}
	return out
}

// Count returns the number of stored orders.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.orders)
}
