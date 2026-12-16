package subnet_test

import (
	"net/netip"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/subnet"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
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
			prefixes, err := subnet.Parse(test.value)

			require.NoError(t, err)
			require.Equal(t, test.want, prefixes)
		})
	}
}

func TestParseErrors(t *testing.T) {
	for _, value := range []string{
		"invalid",
		"192.168.1.0/24,invalid",
		"192.168.1.0/24,,10.0.0.0/8",
		",192.168.1.0/24",
		"192.168.1.0/24,",
	} {
		t.Run(value, func(t *testing.T) {
			_, err := subnet.Parse(value)

			require.Error(t, err)
		})
	}
}
