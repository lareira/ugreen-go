package system_test

// Version-contract tests (issue #12): CheckVersion warns on mismatch and
// never errors, and VersionString formats the encoded version numbers.
// Pure logic — no mock, like the validate package (docs/testing.md).

import (
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/system"
)

func TestCheckVersion(t *testing.T) {
	cases := []struct {
		reported string
		wantWarn bool
	}{
		{system.SupportedVersion, false},
		{"1.17.0.95", false}, // leading zeros are insignificant
		{"1.17.0.0095.0", false},
		{"1.17.0.0096", true},
		{"1.18.0.0000", true},
		{"1.16.9.9999", true},
		{"2.0.0.0000", true},
		{"1.17", true}, // older build: the 0095 component is missing
		{"", true},
		{"garbage", true},
	}
	for _, tc := range cases {
		got := system.CheckVersion(tc.reported)
		if tc.wantWarn && got == "" {
			t.Errorf("CheckVersion(%q) = \"\", want a warning", tc.reported)
		}
		if !tc.wantWarn && got != "" {
			t.Errorf("CheckVersion(%q) = %q, want no warning", tc.reported, got)
		}
		if got != "" && !strings.Contains(got, system.SupportedVersion) {
			t.Errorf("CheckVersion(%q) = %q, want it to name the supported version", tc.reported, got)
		}
	}
}

func TestVersionString(t *testing.T) {
	cases := []struct {
		encoded int
		want    string
	}{
		{117000095, "1.17.0.0095"},
		{119010126, "1.19.1.0126"},
		{100000000, "1.0.0.0000"},
		{0, "0.0.0.0000"},
	}
	for _, tc := range cases {
		if got := system.VersionString(tc.encoded); got != tc.want {
			t.Errorf("VersionString(%d) = %q, want %q", tc.encoded, got, tc.want)
		}
	}
}
