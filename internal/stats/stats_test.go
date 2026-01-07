package stats

import "testing"

func TestStatsSnapshot(t *testing.T) {
	s := &Stats{}
	s.AddPackets(2, 100)
	s.AddErr(1)
	s.AddLost(3)
	s.AddReordered(4)
	s.AddDup(5)
	s.AddBadMagic(6)
	s.AddBadCRC(7)
	s.AddUnknownTID(8)

	p, b, e, lost, reord, dup, badMagic, badCRC, unknown := s.Snapshot()
	if p != 2 || b != 100 || e != 1 || lost != 3 || reord != 4 || dup != 5 || badMagic != 6 || badCRC != 7 || unknown != 8 {
		t.Fatalf("unexpected snapshot values")
	}
}
