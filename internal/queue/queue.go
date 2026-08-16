package queue

import (
	"context"
	"sync"
	"sync/atomic"
)

// Handler processes a single job payload.
type Handler func(ctx context.Context, payload string) error

type job struct {
	payload string
}

// Queue is a concurrent worker pool fed by a buffered channel.
type Queue struct {
	jobs      chan job
	handler   Handler
	workers   int
	wg        sync.WaitGroup
	processed atomic.Int64
	failed    atomic.Int64
	closed    atomic.Bool
	stopOnce  sync.Once
	stopCh    chan struct{}
}

// New constructs a queue with the given worker count and buffer size.
func New(workers, buffer int, handler Handler) *Queue {
	if workers <= 0 {
		workers = 1
	}
	if buffer < 0 {
		buffer = 0
	}
	return &Queue{
		jobs:    make(chan job, buffer),
		handler: handler,
		workers: workers,
		stopCh:  make(chan struct{}),
	}
}

// Start launches the worker goroutines.
func (q *Queue) Start(ctx context.Context) {
	for i := 0; i < q.workers; i++ {
		q.wg.Add(1)
		go q.worker(ctx)
	}
}

func (q *Queue) worker(ctx context.Context) {
	defer q.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.stopCh:
			return
		case j, ok := <-q.jobs:
			if !ok {
				return
			}
			if err := q.handler(ctx, j.payload); err != nil {
				q.failed.Add(1)
			} else {
				q.processed.Add(1)
			}
		}
	}
}

// Submit enqueues a payload. It returns false when the queue is full or stopped.
func (q *Queue) Submit(payload string) bool {
	if q.closed.Load() {
		return false
	}
	select {
	case q.jobs <- job{payload: payload}:
		return true
	default:
		return false
	}
}

// Stop signals workers to exit and blocks until they have all returned.
func (q *Queue) Stop() {
	q.stopOnce.Do(func() {
		q.closed.Store(true)
		close(q.stopCh)
	})
	q.wg.Wait()
}

func (q *Queue) Processed() int64 { return q.processed.Load() }
func (q *Queue) Failed() int64    { return q.failed.Load() }
