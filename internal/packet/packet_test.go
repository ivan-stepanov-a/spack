package packet

import "testing"

func TestMagicTo4(t *testing.T) {
	if _, err := MagicTo4("abc"); err == nil {
		t.Fatalf("expected error for short magic")
	}
	m, err := MagicTo4("ABCD")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(m[:]) != "ABCD" {
		t.Fatalf("magic mismatch: %q", string(m[:]))
	}
}

func TestHeaderRoundTrip(t *testing.T) {
	magic, _ := MagicTo4("ERS1")
	payload := []byte("hello")
	buf := make([]byte, HeaderLen(false))
	BuildHeader(buf, magic, false, 42, 7, 9, payload)

	h, err := ParseHeader(buf, magic)
	if err != nil {
		t.Fatalf("parse header error: %v", err)
	}
	if h.TargetID != 42 || h.WorkerID != 7 || h.Seq != 9 {
		t.Fatalf("unexpected header fields: %+v", h)
	}
	if h.PayloadLen != uint32(len(payload)) {
		t.Fatalf("payload len mismatch: %d", h.PayloadLen)
	}
	if h.HeaderSize != 32 || h.HasTS {
		t.Fatalf("unexpected header size or ts flag")
	}
}

func TestHeaderWithTimestamp(t *testing.T) {
	magic, _ := MagicTo4("ERS1")
	payload := []byte("hello")
	buf := make([]byte, HeaderLen(true))
	BuildHeader(buf, magic, true, 1, 2, 3, payload)

	h, err := ParseHeader(buf, magic)
	if err != nil {
		t.Fatalf("parse header error: %v", err)
	}
	if !h.HasTS || h.HeaderSize != 40 {
		t.Fatalf("expected timestamp header")
	}
}

func TestTargetIDDeterministic(t *testing.T) {
	id1 := TargetIDFromName("alpha")
	id2 := TargetIDFromName("alpha")
	if id1 != id2 {
		t.Fatalf("target id not deterministic")
	}
}
