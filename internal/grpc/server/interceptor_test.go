package server

import (
	"context"
	"net/netip"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/keys"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestTrustedSubnetInterceptor(t *testing.T) {
	for _, test := range []struct {
		name     string
		prefixes []string
		values   []string
		setMD    bool
		want     codes.Code
	}{
		{name: "disabled without metadata", want: codes.OK},
		{name: "trusted IPv4", prefixes: []string{"192.0.2.0/24"}, values: []string{"192.0.2.10"}, setMD: true, want: codes.OK},
		{name: "trusted IPv6", prefixes: []string{"2001:db8::/32"}, values: []string{"2001:db8::1"}, setMD: true, want: codes.OK},
		{name: "mapped IPv4", prefixes: []string{"192.0.2.0/24"}, values: []string{"::ffff:192.0.2.10"}, setMD: true, want: codes.OK},
		{name: "subsequent subnet", prefixes: []string{"198.51.100.0/24", "192.0.2.0/24"}, values: []string{"192.0.2.10"}, setMD: true, want: codes.OK},
		{name: "metadata missing", prefixes: []string{"192.0.2.0/24"}, want: codes.PermissionDenied},
		{name: "value missing", prefixes: []string{"192.0.2.0/24"}, setMD: true, want: codes.PermissionDenied},
		{name: "multiple values", prefixes: []string{"192.0.2.0/24"}, values: []string{"192.0.2.10", "192.0.2.11"}, setMD: true, want: codes.PermissionDenied},
		{name: "malformed", prefixes: []string{"192.0.2.0/24"}, values: []string{"invalid"}, setMD: true, want: codes.PermissionDenied},
		{name: "with port", prefixes: []string{"192.0.2.0/24"}, values: []string{"192.0.2.10:1234"}, setMD: true, want: codes.PermissionDenied},
		{name: "with zone", prefixes: []string{"2001:db8::/32"}, values: []string{"fe80::1%eth0"}, setMD: true, want: codes.PermissionDenied},
		{name: "outside", prefixes: []string{"192.0.2.0/24"}, values: []string{"198.51.100.1"}, setMD: true, want: codes.PermissionDenied},
	} {
		t.Run(test.name, func(t *testing.T) {
			prefixes := make([]netip.Prefix, len(test.prefixes))
			for i, value := range test.prefixes {
				prefixes[i] = netip.MustParsePrefix(value)
			}
			ctx := context.Background()
			if test.setMD {
				ctx = metadata.NewIncomingContext(ctx, metadata.MD{keys.RealIP: test.values})
			}
			calls := 0
			handler := func(context.Context, any) (any, error) {
				calls++
				return "ok", nil
			}

			response, err := TrustedSubnetInterceptor(prefixes)(ctx, nil, &grpc.UnaryServerInfo{}, handler)

			require.Equal(t, test.want, status.Code(err))
			if test.want == codes.OK {
				require.NoError(t, err)
				require.Equal(t, "ok", response)
				require.Equal(t, 1, calls)
			} else {
				require.Nil(t, response)
				require.Zero(t, calls)
			}
		})
	}
}
