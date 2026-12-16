package subnet

import (
	"fmt"
	"net/netip"
	"strings"
)

// Parse разбирает разделённый запятыми список CIDR.
func Parse(value string) ([]netip.Prefix, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}

	values := strings.Split(value, ",")
	prefixes := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("trusted subnet is empty")
		}

		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, fmt.Errorf("parse trusted subnet %q: %w", value, err)
		}
		prefixes = append(prefixes, prefix.Masked())
	}

	return prefixes, nil
}
