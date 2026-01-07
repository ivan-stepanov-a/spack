package pps

import (
	"context"
	"testing"
)

func TestLimiterZeroPPS(t *testing.T) {
	lim := New(0)
	if err := lim.Wait(context.Background()); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}
