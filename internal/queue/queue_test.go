package queue

import (
	"context"
	"testing"
	"time"
)

func TestQueueProcess(t *testing.T) {
	handler := func(ctx context.Context, payload string) error { return nil }
	q := New(2, 8, handler)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.Start(ctx)
	for i := 0; i < 5; i++ {
		if !q.Submit("job") {
			t.Fatalf("submit %d rejected", i)
		}
	}
	deadline := time.After(2 * time.Second)
	for q.Processed() < 5 {
		select {
		case <-deadline:
			t.Fatalf("processed only %d/5", q.Processed())
		case <-time.After(time.Millisecond):
		}
	}
	q.Stop()
}

func TestQueueConcurrent(t *testing.T) {
	handler := func(ctx context.Context, payload string) error { return nil }
	q := New(4, 16, handler)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.Start(ctx)
	for i := 0; i < 50; i++ {
		for {
			if q.Submit("p") {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	deadline := time.After(3 * time.Second)
	for q.Processed() < 50 {
		select {
		case <-deadline:
			t.Fatalf("processed only %d/50", q.Processed())
		case <-time.After(time.Millisecond):
		}
	}
	q.Stop()
}

func TestQueueStopNoPanic(t *testing.T) {
	handler := func(ctx context.Context, payload string) error { return nil }
	q := New(1, 2, handler)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.Start(ctx)
	q.Submit("x")
	q.Stop()
	if q.Submit("y") {
		t.Fatal("submit after stop should be rejected")
	}
}

func TestQueueStopsPromptly(t *testing.T) {
	handler := func(ctx context.Context, payload string) error { return nil }
	q := New(1, 2, handler)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q.Start(ctx)
	q.Submit("x")
	done := make(chan struct{})
	go func() {
		q.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not return promptly")
	}
}
