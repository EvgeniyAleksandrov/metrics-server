package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware"
	"github.com/stretchr/testify/require"
)

func TestParseTrustedSubnets(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []netip.Prefix
	}{
		{name: "empty", value: ""},
		{name: "whitespace", value: "  \t "},
		{
			name:  "single CIDR is masked",
			value: "192.168.1.15/24",
			want:  []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")},
		},
		{
			name:  "multiple CIDRs with spaces",
			value: "192.168.1.0/24, 10.0.0.0/8,2001:db8::1/32",
			want: []netip.Prefix{
				netip.MustParsePrefix("192.168.1.0/24"),
				netip.MustParsePrefix("10.0.0.0/8"),
				netip.MustParsePrefix("2001:db8::/32"),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			prefixes, err := middleware.ParseTrustedSubnets(test.value)

			require.NoError(t, err)
			require.Equal(t, test.want, prefixes)
		})
	}
}

func TestParseTrustedSubnetsErrors(t *testing.T) {
	for _, value := range []string{
		"invalid",
		"192.168.1.0/24,invalid",
		"192.168.1.0/24,,10.0.0.0/8",
		",192.168.1.0/24",
		"192.168.1.0/24,",
	} {
		t.Run(value, func(t *testing.T) {
			_, err := middleware.ParseTrustedSubnets(value)

			require.Error(t, err)
		})
	}
}

func TestTrustedSubnet(t *testing.T) {
	prefixes, err := middleware.ParseTrustedSubnets("192.168.1.0/24,10.0.0.0/8,2001:db8::/32")
	require.NoError(t, err)

	tests := []struct {
		name       string
		values     []string
		wantStatus int
		wantCalled bool
	}{
		{name: "first subnet", values: []string{"192.168.1.42"}, wantStatus: http.StatusNoContent, wantCalled: true},
		{name: "second subnet", values: []string{"10.1.2.3"}, wantStatus: http.StatusNoContent, wantCalled: true},
		{name: "IPv6 subnet", values: []string{"2001:db8::42"}, wantStatus: http.StatusNoContent, wantCalled: true},
		{name: "mapped IPv4", values: []string{"::ffff:192.168.1.42"}, wantStatus: http.StatusNoContent, wantCalled: true},
		{name: "surrounding spaces", values: []string{" 192.168.1.42 "}, wantStatus: http.StatusNoContent, wantCalled: true},
		{name: "missing header", wantStatus: http.StatusForbidden},
		{name: "empty header", values: []string{""}, wantStatus: http.StatusForbidden},
		{name: "malformed IP", values: []string{"invalid"}, wantStatus: http.StatusForbidden},
		{name: "IP with port", values: []string{"192.168.1.42:1234"}, wantStatus: http.StatusForbidden},
		{name: "address list", values: []string{"192.168.1.42,10.1.2.3"}, wantStatus: http.StatusForbidden},
		{name: "multiple headers", values: []string{"192.168.1.42", "10.1.2.3"}, wantStatus: http.StatusForbidden},
		{name: "IPv6 zone", values: []string{"2001:db8::42%eth0"}, wantStatus: http.StatusForbidden},
		{name: "outside subnets", values: []string{"198.51.100.1"}, wantStatus: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			called := false
			handler := middleware.NewTrustedSubnet(prefixes).Do(http.HandlerFunc(func(resp http.ResponseWriter, _ *http.Request) {
				called = true
				resp.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/update/", nil)
			if test.values != nil {
				req.Header[http.CanonicalHeaderKey(middleware.RealIPHeader)] = test.values
			}
			resp := httptest.NewRecorder()

			handler.ServeHTTP(resp, req)

			require.Equal(t, test.wantStatus, resp.Code)
			require.Equal(t, test.wantCalled, called)
		})
	}
}
