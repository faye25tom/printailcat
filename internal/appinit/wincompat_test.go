package appinit

import "testing"

func TestAppendDisabledFeature(t *testing.T) {
	tests := []struct {
		existing string
		feature  string
		want     string
	}{
		{"", "useproxy", "useproxy"},
		{"  ", "useproxy", "useproxy"},
		{"useproxy", "useproxy", "useproxy"},
		{"ssh,taildrop", "useproxy", "ssh,taildrop,useproxy"},
		{"ssh, USEPROXY , taildrop", "useproxy", "ssh,USEPROXY,taildrop"},
		{"ssh,,taildrop", "", "ssh,,taildrop"},
	}

	for _, tt := range tests {
		got := appendDisabledFeature(tt.existing, tt.feature)
		if got != tt.want {
			t.Errorf("appendDisabledFeature(%q, %q) = %q, want %q", tt.existing, tt.feature, got, tt.want)
		}
	}
}
