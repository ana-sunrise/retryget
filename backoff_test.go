package main

import (
	"testing"
	"time"
)

func TestBackoffGrowsAndCaps(t *testing.T) {
	b := NewBackoff(100*time.Millisecond, 500*time.Millisecond, 0, 1)
	want := []time.Duration{100, 200, 400, 500, 500}
	for i, ms := range want {
		got := b.Delay(i + 1)
		if got != time.Duration(ms)*time.Millisecond {
			t.Fatalf("delay %d = %v want %dms", i+1, got, ms)
		}
	}
}

func TestBackoffDefaults(t *testing.T) {
	b := NewBackoff(0, 0, -1, 2)
	if b.Base <= 0 || b.Max < b.Base {
		t.Fatalf("bad defaults: %#v", b)
	}
	if got := b.Delay(0); got != b.Base {
		t.Fatalf("attempt 0 delay = %v want base %v", got, b.Base)
	}
}

func TestBackoffJitterStaysWithinCap(t *testing.T) {
	b := NewBackoff(10*time.Millisecond, 40*time.Millisecond, 0.5, 3)
	for i := 1; i <= 10; i++ {
		if d := b.Delay(i); d < 0 || d > b.Max {
			t.Fatalf("delay %d out of range: %v", i, d)
		}
	}
}
