package zonetext

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/miekg/dns"
)

// Canonical parses a zonefile and returns one canonical string per record,
// sorted. Rules:
//   - owner names fully qualified and lowercased
//   - TTLs made explicit by the parser ($TTL and BIND inheritance)
//   - the SOA serial is zeroed: Hetzner bumps it on every import
//   - everything lowercased except TXT record data, which is case-sensitive
//
// The file's $ORIGIN wins; fallbackOrigin (zone name, no trailing dot) covers
// exports that omit the directive. $INCLUDE stays disabled (parser default),
// so no file system access can be smuggled in via content.
func Canonical(zonefile, fallbackOrigin string) ([]string, error) {
	origin, err := Origin(zonefile)
	if err != nil {
		if fallbackOrigin == "" {
			return nil, err
		}
		origin = fallbackOrigin
	}

	zp := dns.NewZoneParser(strings.NewReader(zonefile), dns.Fqdn(origin), "")

	var lines []string
	for rr, ok := zp.Next(); ok; rr, ok = zp.Next() {
		if soa, isSOA := rr.(*dns.SOA); isSOA {
			soa.Serial = 0
		}
		lines = append(lines, canonicalString(rr))
	}
	if err := zp.Err(); err != nil {
		return nil, fmt.Errorf("parsing zonefile: %w", err)
	}

	sort.Strings(lines)
	return lines, nil
}

// canonicalString renders a record for comparison. Lowercasing everything
// except TXT data trades a theoretical case-only-difference collision for
// robustness against case-insensitive DNS name handling.
func canonicalString(rr dns.RR) string {
	s := rr.String()
	if _, isTXT := rr.(*dns.TXT); isTXT {
		if i := strings.Index(s, "\t"); i >= 0 {
			return strings.ToLower(s[:i]) + s[i:]
		}
	}
	return strings.ToLower(s)
}

// Equal reports whether two zonefiles describe the same record set under
// Canonical's rules.
func Equal(a, b, fallbackOrigin string) (bool, error) {
	ca, err := Canonical(a, fallbackOrigin)
	if err != nil {
		return false, err
	}
	cb, err := Canonical(b, fallbackOrigin)
	if err != nil {
		return false, err
	}
	return slices.Equal(ca, cb), nil
}
