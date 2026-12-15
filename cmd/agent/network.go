package main

import (
	"context"
	"fmt"
	"net"
	"net/netip"
)

func outboundIP(ctx context.Context, server string) (netip.Addr, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", server)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("dial server: %w", err)
	}
	defer func() { _ = conn.Close() }()

	localAddress, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return netip.Addr{}, fmt.Errorf("unexpected local address type %T", conn.LocalAddr())
	}

	address, ok := netip.AddrFromSlice(localAddress.IP)
	if !ok {
		return netip.Addr{}, fmt.Errorf("parse local IP %q", localAddress.IP)
	}

	return address.Unmap(), nil
}
