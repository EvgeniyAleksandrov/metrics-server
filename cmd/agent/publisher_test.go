package main

import (
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	grpcagent "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/agent"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/fake"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestBuildMetricPublisherHTTP(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	publisher, closer, err := buildMetricPublisher(
		&config.Agent{Address: "localhost:8080"},
		nil,
		fake.NewNopeRetrier(),
		zap.New(core),
	)

	require.NoError(t, err)
	require.IsType(t, &metric.Publisher{}, publisher)
	require.Nil(t, closer)
	require.Zero(t, logs.FilterMessage("gRPC transport selected; HTTP address is ignored").Len())
}

func TestBuildMetricPublisherGRPC(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	publisher, closer, err := buildMetricPublisher(
		&config.Agent{Address: "localhost:8080", GRPCAddress: "localhost:9090"},
		nil,
		fake.NewNopeRetrier(),
		zap.New(core),
	)

	require.NoError(t, err)
	require.IsType(t, &grpcagent.Publisher{}, publisher)
	require.NotNil(t, closer)
	entries := logs.FilterMessage("gRPC transport selected; HTTP address is ignored").All()
	require.Len(t, entries, 1)
	require.Equal(t, "localhost:9090", entries[0].ContextMap()["grpcAddress"])
	require.Equal(t, "localhost:8080", entries[0].ContextMap()["ignoredHTTPAddress"])
	require.Equal(t, 1, logs.FilterMessage("gRPC TLS server verification is disabled without CA; traffic is vulnerable to MITM").Len())
	require.NoError(t, closer.Close())
}

func TestBuildMetricPublisherGRPCRejectsInvalidCA(t *testing.T) {
	publisher, closer, err := buildMetricPublisher(
		&config.Agent{GRPCAddress: "localhost:9090", GRPCTLSCA: t.TempDir() + "/missing.pem"},
		nil,
		fake.NewNopeRetrier(),
		zap.NewNop(),
	)

	require.Error(t, err)
	require.Nil(t, publisher)
	require.Nil(t, closer)
}
