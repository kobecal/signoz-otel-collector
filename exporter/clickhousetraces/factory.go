package clickhousetraces

import (
	"context"
	"time"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/config/configretry"
	"go.opentelemetry.io/collector/exporter"
	"go.opentelemetry.io/collector/exporter/exporterhelper"
)

const (
	// typeStr is the type of the exporter
	typeStr = "clickhouseotlptraces"

	// defaultDatabase is the default ClickHouse database name
	defaultDatabase = "otlp"

	// defaultTable is the default ClickHouse table name
	defaultTable = "otel_traces"

	// defaultCluster is the default ClickHouse cluster name
	defaultCluster = "no_replica"

	// defaultTsBucketSeconds is the default time bucket interval (30 minutes)
	defaultTsBucketSeconds = 1800

	// defaultTimeout is the default timeout for exporter operations
	defaultTimeout = 30 * time.Second
)

// NewFactory creates a new ClickHouse traces exporter factory
func NewFactory() exporter.Factory {
	return exporter.NewFactory(
		component.MustNewType(typeStr),
		createDefaultConfig,
		exporter.WithTraces(createTracesExporter, component.StabilityLevelAlpha),
	)
}

// createDefaultConfig creates the default configuration for the exporter
func createDefaultConfig() component.Config {
	return &Config{
		Database:        defaultDatabase,
		Table:           defaultTable,
		Cluster:         defaultCluster,
		TsBucketSeconds: defaultTsBucketSeconds,
		TimeoutConfig:   exporterhelper.NewDefaultTimeoutConfig(),
		QueueConfig:     exporterhelper.NewDefaultQueueConfig(),
		BackOffConfig:   configretry.NewDefaultBackOffConfig(),
		CreateSchema:    false,
	}
}

// createTracesExporter creates a new traces exporter
func createTracesExporter(
	ctx context.Context,
	set exporter.Settings,
	cfg component.Config,
) (exporter.Traces, error) {
	c := cfg.(*Config)

	if err := c.Validate(); err != nil {
		return nil, err
	}

	exp, err := newTracesExporter(set.Logger, c)
	if err != nil {
		return nil, err
	}

	return exporterhelper.NewTracesExporter(
		ctx,
		set,
		cfg,
		exp.pushTraces,
		exporterhelper.WithStart(exp.start),
		exporterhelper.WithShutdown(exp.shutdown),
		exporterhelper.WithTimeout(c.TimeoutConfig),
		exporterhelper.WithRetry(c.BackOffConfig),
		exporterhelper.WithQueue(c.QueueConfig),
	)
}
