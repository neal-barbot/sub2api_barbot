package cursor

import "testing"

func TestNormalizeModelID(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"composer-2 - Composer 2", "composer-2"},
		{"composer-2.5-fast - Composer 2.5 Fast (default)", "composer-2.5-fast"},
		{"gpt-5.4", "gpt-5.4"},
		{"  kimi-k2.5 - Kimi K2.5  ", "kimi-k2.5"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := NormalizeModelID(tt.in); got != tt.want {
			t.Fatalf("NormalizeModelID(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
