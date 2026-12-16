package middleware

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
)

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
		values := req.Header.Values(headers.KeyRealIP)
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
