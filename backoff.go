package main

import (
	"math/rand"
	"time"
)

// Backoff produces capped exponential delays between retry attempts.
type Backoff struct {
	Base   time.Duration
	Max    time.Duration
	Jitter float64
	rnd    *rand.Rand
}

// NewBackoff fills in defaults for zero values and clamps the jitter ratio.
func NewBackoff(base, max time.Duration, jitter float64, seed int64) *Backoff {
	if base <= 0 {
		base = 200 * time.Millisecond
	}
	if max <= 0 {
		max = 5 * time.Second
	}
	if max < base {
		max = base
	}
	if jitter < 0 {
		jitter = 0
	}
	if jitter > 1 {
		jitter = 1
	}
	return &Backoff{Base: base, Max: max, Jitter: jitter, rnd: rand.New(rand.NewSource(seed))}
}

// Delay returns the wait before attempt n, where n is 1-based.
func (b *Backoff) Delay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := b.Base
	for i := 1; i < attempt; i++ {
		if d >= b.Max/2 {
			d = b.Max
			break
		}
		d *= 2
	}
	if d > b.Max {
		d = b.Max
	}
	if b.Jitter > 0 {
		span := float64(d) * b.Jitter
		d += time.Duration((b.rnd.Float64()*2 - 1) * span)
	}
	if d < 0 {
		d = 0
	}
	if d > b.Max {
		d = b.Max
	}
	return d
}
