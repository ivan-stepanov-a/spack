package util

import (
	"context"
	"testing"
	"time"
)

func TestMaxInt(t *testing.T) {
	if MaxInt(1, 2) != 2 {
		t.Fatalf("MaxInt failed")
	}
	if MaxInt(3, 2) != 3 {
		t.Fatalf("MaxInt failed")
	}
}

func TestSleepWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if SleepWithContext(ctx, 10*time.Millisecond) {
		t.Fatalf("expected false when context canceled")
	}
	if !SleepWithContext(context.Background(), 0) {
		t.Fatalf("expected true for zero duration")
	}
}
