package utils

import (
	"testing"
	"time"
)

func TestCursorRoundTrip(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 30, 0, 123456789, time.UTC)

	encoded := EncodeCursor(created, 42)
	decoded, id, err := DecodeCursor(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !decoded.Equal(created) {
		t.Fatalf("time = %v, want %v", decoded, created)
	}
	if id != 42 {
		t.Fatalf("id = %d, want 42", id)
	}
}

func TestCursorIsOpaque(t *testing.T) {
	encoded := EncodeCursor(time.Now(), 7)
	if encoded == "" || encoded == "7" {
		t.Fatalf("cursor %q leaks the raw id", encoded)
	}
}

func TestDecodeCursorRejectsGarbage(t *testing.T) {
	cases := []string{
		"",
		"%%%",
		"bm90LWEtY3Vyc29y", // base64 of "not-a-cursor"
		"MTIz",             // base64 of "123" (no separator)
		"MDow",             // base64 of "0:0" (id 0 is invalid)
	}

	for _, raw := range cases {
		if _, _, err := DecodeCursor(raw); err == nil {
			t.Fatalf("DecodeCursor(%q) accepted garbage", raw)
		}
	}
}
