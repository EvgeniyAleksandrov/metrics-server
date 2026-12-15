package middleware

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// ParseTrustedSubnets разбирает разделённый запятыми список CIDR.
func ParseTrustedSubnets(value string) ([]netip.Prefix, error) {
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

const RealIPHeader = "X-Real-IP"

// TrustedSubnet проверяет, что адрес из X-Real-IP входит хотя бы в одну доверенную подсеть.
type TrustedSubnet struct {
	prefixes []netip.Prefix
}

func NewTrustedSubnet(prefixes []netip.Prefix) *TrustedSubnet {
	return &TrustedSubnet{prefixes: prefixes}
}

// Do отклоняет запросы без ровно одного корректного доверенного IP.
func (m *TrustedSubnet) Do(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		values := req.Header.Values(RealIPHeader)
		if len(values) != 1 {
			http.Error(resp, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}

		address, err := netip.ParseAddr(strings.TrimSpace(values[0]))
		if err != nil || address.Zone() != "" {
			http.Error(resp, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		address = address.Unmap()

		for _, prefix := range m.prefixes {
			if prefix.Contains(address) {
				handler.ServeHTTP(resp, req)
				return
			}
		}

		http.Error(resp, http.StatusText(http.StatusForbidden), http.StatusForbidden)
	})
}
