package handlers

import "testing"

func TestParseFloatRejectsNonFinite(t *testing.T) {
	for _, raw := range []string{"NaN", "nan", "Inf", "+Inf", "-Inf", "Infinity", "-1", "abc", ""} {
		if got := parseFloat(raw); got != 0 {
			t.Fatalf("parseFloat(%q) = %v，期望 0", raw, got)
		}
	}
	if got := parseFloat(" 1.5 "); got != 1.5 {
		t.Fatalf("parseFloat(1.5) = %v，期望 1.5", got)
	}
}
