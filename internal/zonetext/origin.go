// Package zonetext parses and compares BIND zonefile text. It is pure: it
// must not import hcloud-go or the framework's resource machinery, so every
// comparison rule stays unit-testable without network or Terraform.
package zonetext

import (
	"bufio"
	"errors"
	"fmt"
	"strings"
)

const originDirective = "$ORIGIN"

// Origin returns the zone name from the first $ORIGIN directive: lowercase,
// without the trailing dot (e.g. "example.com"). The directive is matched
// case-insensitively, like miekg/dns does.
func Origin(zonefile string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(zonefile))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if len(line) < len(originDirective) || !strings.EqualFold(line[:len(originDirective)], originDirective) {
			continue
		}
		rest := line[len(originDirective):]
		if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
			continue // e.g. $ORIGINAL — a different token
		}
		if i := strings.Index(rest, ";"); i >= 0 {
			rest = rest[:i]
		}
		fields := strings.Fields(rest)
		if len(fields) != 1 {
			return "", fmt.Errorf("malformed $ORIGIN directive: %q", line)
		}
		name := strings.ToLower(strings.TrimSuffix(fields[0], "."))
		if name == "" {
			return "", errors.New("$ORIGIN names the root zone, which is not supported")
		}
		return name, nil
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", errors.New("zonefile must contain an $ORIGIN directive")
}
