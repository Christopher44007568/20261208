package versioncmp

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		rel  string
	}{
		{"test-endpoint-v1", "test-endpoint-v3", -1, "older"},
		{"test-endpoint-v3", "test-endpoint-v2", 1, "newer"},
		{"test-endpoint-v2", "test-endpoint-v2", 0, "equal"},
		{"policy-v10", "policy-v2", 1, "newer"}, // numeric, not lexical
		{"1.2.3", "1.2.4", -1, "older"},
		{"v9", "v10", -1, "older"},
	}
	for _, tc := range cases {
		if got := Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%q,%q)=%d want %d", tc.a, tc.b, got, tc.want)
		}
		if got := Relation(tc.a, tc.b); got != tc.rel {
			t.Errorf("Relation(%q,%q)=%q want %q", tc.a, tc.b, got, tc.rel)
		}
	}
	r := BuildCompare("test-endpoint-v1", "test-endpoint-v3")
	if r.Message == "" || r.Compare != -1 {
		t.Fatalf("BuildCompare wrong: %+v", r)
	}
}
