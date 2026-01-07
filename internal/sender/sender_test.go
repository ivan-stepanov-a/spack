package sender

import "testing"

func TestBuildPayloadTemplate(t *testing.T) {
	template := buildPayloadTemplate(5, "ab")
	if template == nil {
		t.Fatalf("expected template")
	}
	if string(template) != "ababa" {
		t.Fatalf("unexpected template: %q", string(template))
	}
}

func TestFillPayloadWithTemplate(t *testing.T) {
	template := []byte("xyz")
	dst := make([]byte, len(template))
	fillPayload(dst, template)
	if string(dst) != string(template) {
		t.Fatalf("payload not copied")
	}
}
