package main

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOutboundIP(t *testing.T) {
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, listener.Close()) })

	address, err := outboundIP(t.Context(), listener.LocalAddr().String())

	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", address.String())
}

func TestOutboundIPError(t *testing.T) {
	_, err := outboundIP(t.Context(), "invalid-address")

	require.Error(t, err)
	require.ErrorContains(t, err, "dial server")
}
