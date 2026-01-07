package pps

import (
	"context"
	"time"
)

//
// =======================================================
// PPS limiter
// =======================================================
//

type Limiter struct{ ch <-chan time.Time }

func New(pps float64) *Limiter {
	if pps <= 0 {
		return &Limiter{ch: nil}
	}
	interval := time.Duration(float64(time.Second) / pps)
	if interval <= 0 {
		interval = time.Nanosecond
	}
	t := time.NewTicker(interval)
	return &Limiter{ch: t.C}
}

func (l *Limiter) Wait(ctx context.Context) error {
	if l.ch == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.ch:
		return nil
	}
}
