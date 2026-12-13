package client

import (
	"strings"
	"testing"
)

func TestParseName(t *testing.T) {
	limit := strings.Repeat("Я", 32)
	for _, tc := range []struct {
		label   string
		raw     string
		want    Name
		wantErr bool
	}{
		{"trim surrounding whitespace", "\t Анна Мария \n", "Анна Мария", false},
		{"32 runes", " " + limit + " ", Name(limit), false},
		{"33 runes", limit + "Я", "", true},
		{"empty", "", "", true},
		{"whitespace only", " \t\u00a0", "", true},
		{"invalid UTF-8", "a\xff", "", true},
		{"embedded control", "a\tb", "", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got, err := ParseName(tc.raw)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("ParseName(%q) = (%q, %v), want name %q, wantErr %t", tc.raw, got, err, tc.want, tc.wantErr)
			}
		})
	}
}
