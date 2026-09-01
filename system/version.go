package system

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// SupportedVersion is the UGOS Pro version this SDK is tested against.
// The tested-version table in docs/api.md lists the verified builds; a
// NAS running a different version still works, but CheckVersion warns.
const SupportedVersion = "1.17.0.0095"

// CheckVersion compares a NAS-reported UGOS version against
// SupportedVersion. It returns a non-empty warning when the versions
// differ and "" when they match; it never returns an error — a version
// mismatch is a warning, not a failure (issue #12).
//
// Versions are compared component-wise as numbers, so "1.17.0.95" and
// "1.17.0.0095" are equal. A version that cannot be parsed is compared
// as a string; an empty version (the NAS did not report one) warns with
// a dedicated message.
func CheckVersion(reported string) string {
	if reported == "" {
		return fmt.Sprintf("NAS did not report a UGOS version; ugreen-go %s is tested against %s (see docs/api.md)",
			client.Version, SupportedVersion)
	}
	if compareVersions(reported, SupportedVersion) == 0 {
		return ""
	}
	return fmt.Sprintf("NAS runs UGOS %s; ugreen-go %s is tested against %s (see docs/api.md)",
		reported, client.Version, SupportedVersion)
}

// VersionString formats an encoded UGOS version number (e.g. 117000095)
// as a dotted string ("1.17.0.0095"). The encoding is
// major*10^8 + minor*10^6 + patch*10^4 + build, which assumes major,
// minor, and patch are below 100 and build below 10000 (the captured
// builds, e.g. 119010126 = 1.19.1.0126, fit).
func VersionString(encoded int) string {
	return fmt.Sprintf("%d.%d.%d.%04d",
		encoded/100000000,
		encoded/1000000%100,
		encoded/10000%100,
		encoded%10000)
}

// compareVersions compares two dotted numeric versions, returning -1, 0,
// or 1. Components are compared numerically; missing components count as
// 0. When a component is not a number, the comparison falls back to a
// string comparison of the whole version.
func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		av, aerr := strconv.Atoi(component(as, i))
		bv, berr := strconv.Atoi(component(bs, i))
		if aerr != nil || berr != nil {
			return strings.Compare(a, b)
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	return 0
}

// component returns the i-th dot-separated component of a version,
// counting missing components as "0".
func component(parts []string, i int) string {
	if i < len(parts) {
		return parts[i]
	}
	return "0"
}
