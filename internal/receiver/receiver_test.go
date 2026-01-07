package receiver

import (
	"testing"

	"spack/internal/stats"
)

func TestUpdateSeqStats(t *testing.T) {
	local := &stats.Stats{}
	global := &stats.Stats{}
	st := &flowState{}

	updateSeqStats(st, 1, local, global)
	updateSeqStats(st, 2, local, global)
	updateSeqStats(st, 4, local, global) // lost 3
	updateSeqStats(st, 4, local, global) // dup
	updateSeqStats(st, 3, local, global) // reordered

	_, _, _, lost, reord, dup, _, _, _ := local.Snapshot()
	if lost != 1 || dup != 1 || reord != 1 {
		t.Fatalf("unexpected stats: lost=%d dup=%d reord=%d", lost, dup, reord)
	}
}
