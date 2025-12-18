package clickhousetraces

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/exporter/exporterhelper"
)

func TestNewFactory(t *testing.T) {
	factory := NewFactory()
	require.NotNil(t, factory)
	assert.Equal(t, component.MustNewType(typeStr), factory.Type())
}

func TestCreateDefaultConfig(t *testing.T) {
	cfg := createDefaultConfig()
	require.NotNil(t, cfg)

	c, ok := cfg.(*Config)
	require.True(t, ok)

	// Check default values
	assert.Equal(t, defaultDatabase, c.Database)
	assert.Equal(t, defaultTable, c.Table)
	assert.Equal(t, defaultCluster, c.Cluster)
	assert.Equal(t, int64(defaultTsBucketSeconds), c.TsBucketSeconds)
	assert.False(t, c.CreateSchema)

	// Check that helper configs are initialized
	assert.NotNil(t, c.TimeoutConfig)
	assert.NotNil(t, c.QueueConfig)
	assert.NotNil(t, c.BackOffConfig)

	// Verify defaults from exporterhelper
	defaultTimeout := exporterhelper.NewDefaultTimeoutConfig()
	assert.Equal(t, defaultTimeout.Timeout, c.TimeoutConfig.Timeout)
	defaultQueue := exporterhelper.NewDefaultQueueConfig()
	assert.Equal(t, defaultQueue.Enabled, c.QueueConfig.Enabled)
}

func TestCreateDefaultConfigValidates(t *testing.T) {
	cfg := createDefaultConfig()
	c := cfg.(*Config)

	// Add DSN to make it valid
	c.DSN = "clickhouse://default:password@localhost:9000/otlp"

	err := c.Validate()
	require.NoError(t, err)
}
