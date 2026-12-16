package ratelimit

import (
	"testing"
	"time"
)

func TestBuckets(t *testing.T) {
	t0 := time.Unix(1000, 0)
	b := New(2, 3, 2)
	for i := range 3 {
		if _, ok := b.Allow("a", t0); !ok {
			t.Fatalf("request %d within the burst refused", i+1)
		}
	}
	wait, ok := b.Allow("a", t0)
	if ok || wait < time.Second {
		t.Fatalf("over the burst: ok=%v wait=%v, want refused with at least 1 s", ok, wait)
	}
	if _, ok := b.Allow("b", t0); !ok {
		t.Fatal("another key shares the bucket")
	}
	if _, ok := b.Allow("a", t0.Add(500*time.Millisecond)); !ok {
		t.Fatal("one token should be back after 0.5 s at 2/s")
	}
	// A third key drops the least recently used one ("b").
	b.Allow("c", t0)
	if n := b.Len(); n != 2 {
		t.Fatalf("%d keys, max 2", n)
	}
	// The refill never exceeds the burst.
	for i := range 3 {
		if _, ok := b.Allow("c", t0.Add(time.Hour)); !ok {
			t.Fatalf("after an hour, request %d refused", i+1)
		}
	}
	if _, ok := b.Allow("c", t0.Add(time.Hour)); ok {
		t.Fatal("the refill went over the burst")
	}
}
