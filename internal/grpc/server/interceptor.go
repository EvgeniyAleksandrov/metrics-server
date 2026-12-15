package server

import (
	"context"
	"net/netip"
	"strings"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/keys"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// TrustedSubnetInterceptor отклоняет запросы без одного корректного IP из доверенной подсети.
func TrustedSubnetInterceptor(prefixes []netip.Prefix) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		_ *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		if len(prefixes) > 0 {
			if err := checkRealIP(ctx, prefixes); err != nil {
				return nil, err
			}
		}
		return handler(ctx, req)
	}
}

func checkRealIP(ctx context.Context, prefixes []netip.Prefix) error {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.PermissionDenied, "request metadata is missing")
	}

	values := md.Get(keys.RealIP)
	if len(values) != 1 {
		return status.Error(codes.PermissionDenied, "exactly one x-real-ip value is required")
	}

	address, err := netip.ParseAddr(strings.TrimSpace(values[0]))
	if err != nil || address.Zone() != "" {
		return status.Error(codes.PermissionDenied, "x-real-ip is invalid")
	}
	address = address.Unmap()

	for _, prefix := range prefixes {
		if prefix.Contains(address) {
			return nil
		}
	}
	return status.Error(codes.PermissionDenied, "x-real-ip is outside trusted subnets")
}
