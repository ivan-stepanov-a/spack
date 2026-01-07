package stats

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"
)

//
// =======================================================
// Статистика: per-target/per-listener + потери seq + reordered/duplicates
// =======================================================
//

type Stats struct {
	Packets uint64
	Bytes   uint64
	Errors  uint64

	SeqLost    uint64
	Reordered  uint64
	Duplicates uint64
	BadMagic   uint64
	BadCRC     uint64
	UnknownTID uint64 // если target_id не найден в known_targets
}

func (s *Stats) AddPackets(nPackets uint64, nBytes uint64) {
	atomic.AddUint64(&s.Packets, nPackets)
	atomic.AddUint64(&s.Bytes, nBytes)
}
func (s *Stats) AddErr(n uint64)        { atomic.AddUint64(&s.Errors, n) }
func (s *Stats) AddLost(n uint64)       { atomic.AddUint64(&s.SeqLost, n) }
func (s *Stats) AddReordered(n uint64)  { atomic.AddUint64(&s.Reordered, n) }
func (s *Stats) AddDup(n uint64)        { atomic.AddUint64(&s.Duplicates, n) }
func (s *Stats) AddBadMagic(n uint64)   { atomic.AddUint64(&s.BadMagic, n) }
func (s *Stats) AddBadCRC(n uint64)     { atomic.AddUint64(&s.BadCRC, n) }
func (s *Stats) AddUnknownTID(n uint64) { atomic.AddUint64(&s.UnknownTID, n) }

func (s *Stats) Snapshot() (p, b, e, lost, reord, dup, badMagic, badCRC, unknown uint64) {
	return atomic.LoadUint64(&s.Packets),
		atomic.LoadUint64(&s.Bytes),
		atomic.LoadUint64(&s.Errors),
		atomic.LoadUint64(&s.SeqLost),
		atomic.LoadUint64(&s.Reordered),
		atomic.LoadUint64(&s.Duplicates),
		atomic.LoadUint64(&s.BadMagic),
		atomic.LoadUint64(&s.BadCRC),
		atomic.LoadUint64(&s.UnknownTID)
}

//
// =======================================================
// Логгер статистики
// =======================================================
//

func Logger(ctx context.Context, title string, global *Stats, per map[string]*Stats, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()

	var prevPackets uint64
	var prevBytes uint64
	prevTime := time.Now()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p, b, e, lost, reord, dup, badMagic, badCRC, unknown := global.Snapshot()
			now := time.Now()
			dt := now.Sub(prevTime).Seconds()
			if dt <= 0 {
				dt = 1
			}
			dp := float64(p - prevPackets)
			db := float64(b - prevBytes)

			fmt.Printf("[%s] total: packets=%d bytes=%d errors=%d lost=%d reordered=%d dup=%d bad_magic=%d bad_crc=%d unknown_tid=%d | rate=%.1f pps, %.1f KB/s\n",
				title, p, b, e, lost, reord, dup, badMagic, badCRC, unknown,
				dp/dt, (db/1024.0)/dt)

			for name, s := range per {
				pp, bb, ee, ll, rr, dd, bm, bc, uu := s.Snapshot()
				fmt.Printf("  - %s: packets=%d bytes=%d errors=%d lost=%d reordered=%d dup=%d bad_magic=%d bad_crc=%d unknown_tid=%d\n",
					name, pp, bb, ee, ll, rr, dd, bm, bc, uu)
			}

			prevPackets = p
			prevBytes = b
			prevTime = now
		}
	}
}
