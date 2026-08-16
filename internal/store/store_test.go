package store

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	"example.com/fulfillment/internal/model"
)

func newOrder(id string) *model.Order {
	return &model.Order{
		ID:         id,
		CustomerID: "cust-1",
		Status:     model.StatusCreated,
		Items:      []model.Item{{SKU: "a", Name: "A", Price: 100, Qty: 2}},
	}
}

func TestStorePutGet(t *testing.T) {
	s := New()
	if err := s.Put(newOrder("o1")); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, err := s.Get("o1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Total() != 200 {
		t.Fatalf("total = %d", got.Total())
	}
	if got.Status != model.StatusCreated {
		t.Fatalf("status = %q", got.Status)
	}
	if _, err := s.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestStoreConflict(t *testing.T) {
	s := New()
	if err := s.Put(newOrder("o1")); err != nil {
		t.Fatalf("put: %v", err)
	}
	if err := s.Put(newOrder("o1")); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestStoreUpdate(t *testing.T) {
	s := New()
	s.Put(newOrder("o1"))
	if err := s.Update("o1", func(o *model.Order) error {
		o.Status = model.StatusPaid
		return nil
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := s.Get("o1")
	if got.Status != model.StatusPaid {
		t.Fatalf("status = %q", got.Status)
	}
	if err := s.Update("missing", func(o *model.Order) error { return nil }); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestStoreConcurrent(t *testing.T) {
	s := New()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_ = s.Put(newOrder("o" + strconv.Itoa(n)))
		}(i)
	}
	wg.Wait()
	if s.Count() != 100 {
		t.Fatalf("count = %d, want 100", s.Count())
	}
}

func TestConcurrentStatusUpdateIsSerialized(t *testing.T) {
	s := New()
	if err := s.Put(newOrder("o1")); err != nil {
		t.Fatalf("put: %v", err)
	}
	const n = 32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := s.Update("o1", func(o *model.Order) error {
				o.Status = model.StatusPaid
				return nil
			}); err != nil {
				t.Errorf("update: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	got, err := s.Get("o1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != model.StatusPaid {
		t.Fatalf("status = %q, want paid", got.Status)
	}
}
