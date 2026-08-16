package recovery

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrCircuitOpen is returned when the circuit breaker refuses a call.
var ErrCircuitOpen = errors.New("circuit breaker open")

// Retry calls fn up to maxAttempts times with exponential backoff. It returns
// the last error when all attempts fail.
func Retry(ctx context.Context, maxAttempts int, baseDelay time.Duration, fn func() error) error {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		lastErr = fn()
		if lastErr == nil {
			return nil
		}
		if attempt == maxAttempts {
			break
		}
		delay := baseDelay * time.Duration(1<<(attempt-1))
		select {
		case <-time.After(delay):
		}
	}
	return lastErr
}

// CircuitState describes the breaker state.
type CircuitState int

const (
	StateClosed CircuitState = iota
	StateOpen
	StateHalfOpen
)

func (s CircuitState) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	}
	return "unknown"
}

// CircuitBreaker blocks calls after a threshold of failures, then allows a
// probe once the cooldown elapses.
type CircuitBreaker struct {
	mu          sync.Mutex
	state       CircuitState
	threshold   int
	failures    int
	halfSuccess int
	cooldown    time.Duration
	openedAt    time.Time
}

// NewCircuitBreaker builds a breaker that opens after threshold failures and
// stays open for at least cooldown.
func NewCircuitBreaker(threshold int, cooldown time.Duration) *CircuitBreaker {
	if threshold <= 0 {
		threshold = 1
	}
	if cooldown <= 0 {
		cooldown = time.Second
	}
	return &CircuitBreaker{
		threshold: threshold,
		cooldown:  cooldown,
		state:     StateClosed,
	}
}

// State returns the current state, transitioning open->half-open as needed.
func (c *CircuitBreaker) State() CircuitState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.currentState()
}

func (c *CircuitBreaker) currentState() CircuitState {
	if c.state == StateOpen && time.Since(c.openedAt) >= c.cooldown {
		c.state = StateHalfOpen
		c.halfSuccess = 0
	}
	return c.state
}

// Allow returns ErrCircuitOpen when calls should be rejected.
func (c *CircuitBreaker) Allow() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.currentState() == StateOpen {
		return ErrCircuitOpen
	}
	return nil
}

// Record reports the outcome of a call, updating the breaker state.
func (c *CircuitBreaker) Record(success bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.currentState() {
	case StateClosed:
		if success {
			c.failures = 0
		} else {
			c.failures++
			if c.failures >= c.threshold {
				c.state = StateOpen
				c.openedAt = time.Now()
			}
		}
	case StateHalfOpen:
		if success {
			c.halfSuccess++
			if c.halfSuccess >= 1 {
				c.state = StateClosed
				c.failures = 0
			}
		} else {
			c.state = StateOpen
			c.openedAt = time.Now()
		}
	}
}
