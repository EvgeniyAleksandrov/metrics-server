package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/repository/values"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestStorageSaverCloseSavesLatestMetrics(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "metrics.json")
	storage := NewStorageSaver(context.Background(), NewMemStorage(), filePath, zap.NewNop(), 3600)

	require.NoError(t, storage.SetGauge(t.Context(), values.Gauge{Name: "Alloc", Value: 12.5}))
	require.NoError(t, storage.Close())

	data, err := os.ReadFile(filePath)
	require.NoError(t, err)
	require.JSONEq(t, `[{"id":"Alloc","type":"gauge","value":12.5}]`, string(data))
}
