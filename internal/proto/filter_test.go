package proto

import "testing"

func TestParseFilter(t *testing.T) {
	cases := []struct {
		in      string
		want    Filter
		wantErr bool
	}{
		{"", All, false},
		{"all", All, false},
		{"udp", UDP, false},
		{"tcp", TCP, false},
		{"bad", All, true},
	}
	for _, c := range cases {
		got, err := ParseFilter(c.in)
		if c.wantErr {
			if err == nil {
				t.Fatalf("expected error for %q", c.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("unexpected error for %q: %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("ParseFilter(%q)=%v want %v", c.in, got, c.want)
		}
	}
}

func TestAllowed(t *testing.T) {
	if !Allowed(All, "udp") || !Allowed(All, "tcp") {
		t.Fatalf("All should allow both protocols")
	}
	if !Allowed(UDP, "udp") || Allowed(UDP, "tcp") {
		t.Fatalf("UDP filter not behaving as expected")
	}
	if !Allowed(TCP, "tcp") || Allowed(TCP, "udp") {
		t.Fatalf("TCP filter not behaving as expected")
	}
}
