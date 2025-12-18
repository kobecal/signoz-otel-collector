package clickhousetraces

import (
	"fmt"

	"go.opentelemetry.io/collector/config/configretry"
	"go.opentelemetry.io/collector/exporter/exporterhelper"
)

// Config defines configuration for ClickHouse traces exporter
type Config struct {
	// DSN is the ClickHouse connection string
	// Format: clickhouse://username:password@host:port/database?param=value
	DSN string `mapstructure:"dsn"`

	// Database name (default: "otlp")
	Database string `mapstructure:"database"`

	// Table name (default: "otel_traces")
	Table string `mapstructure:"table"`

	// Cluster name for distributed DDL (default: "no_replica")
	Cluster string `mapstructure:"cluster"`

	exporterhelper.TimeoutConfig `mapstructure:",squash"`
	configretry.BackOffConfig    `mapstructure:"retry_on_failure"`
	exporterhelper.QueueConfig   `mapstructure:"sending_queue"`

	// CreateSchema controls whether to create database and tables on startup
	CreateSchema bool `mapstructure:"create_schema"`

	// TsBucketSeconds is the time bucket interval in seconds (default: 1800 = 30 minutes)
	TsBucketSeconds int64 `mapstructure:"ts_bucket_seconds"`
}

// Validate checks if the configuration is valid
func (cfg *Config) Validate() error {
	if cfg.DSN == "" {
		return fmt.Errorf("dsn is required")
	}

	if cfg.Database == "" {
		cfg.Database = "otlp"
	}

	if cfg.Table == "" {
		cfg.Table = "otel_traces"
	}

	if cfg.Cluster == "" {
		cfg.Cluster = "no_replica"
	}

	if cfg.TsBucketSeconds <= 0 {
		cfg.TsBucketSeconds = 1800 // 30 minutes
	}

	return nil
}
