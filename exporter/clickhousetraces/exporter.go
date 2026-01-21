package clickhousetraces

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"
)

// tracesExporter is the ClickHouse traces exporter
type tracesExporter struct {
	logger *zap.Logger
	config *Config
	db     *sql.DB
	conn   clickhouse.Conn // Native connection for batch inserts
}

// newTracesExporter creates a new ClickHouse traces exporter
func newTracesExporter(logger *zap.Logger, config *Config) (*tracesExporter, error) {
	return &tracesExporter{
		logger: logger,
		config: config,
	}, nil
}

// start initializes the exporter
func (e *tracesExporter) start(ctx context.Context, host component.Host) error {
	// Parse DSN and create native connection for batch inserts
	opts, err := clickhouse.ParseDSN(e.config.DSN)
	if err != nil {
		return fmt.Errorf("failed to parse ClickHouse DSN: %w", err)
	}

	conn, err := clickhouse.Open(opts)
	if err != nil {
		return fmt.Errorf("failed to open ClickHouse connection: %w", err)
	}

	e.conn = conn

	// Test connection
	if err := e.conn.Ping(ctx); err != nil {
		return fmt.Errorf("failed to ping ClickHouse: %w", err)
	}

	e.logger.Info("Connected to ClickHouse",
		zap.String("database", e.config.Database),
		zap.String("table", e.config.Table),
	)

	// Also create sql.DB for schema operations
	db, err := sql.Open("clickhouse", e.config.DSN)
	if err != nil {
		return fmt.Errorf("failed to open ClickHouse sql connection: %w", err)
	}
	e.db = db

	// Create schema if requested
	if e.config.CreateSchema {
		if err := e.createSchema(ctx); err != nil {
			return fmt.Errorf("failed to create schema: %w", err)
		}
	}

	return nil
}

// shutdown stops the exporter
func (e *tracesExporter) shutdown(ctx context.Context) error {
	if e.conn != nil {
		e.conn.Close()
	}
	if e.db != nil {
		return e.db.Close()
	}
	return nil
}

// pushTraces exports traces to ClickHouse
func (e *tracesExporter) pushTraces(ctx context.Context, td ptrace.Traces) error {
	spans := make([]*spanData, 0, td.SpanCount())

	// Convert OTLP traces to span data
	resourceSpans := td.ResourceSpans()
	for i := 0; i < resourceSpans.Len(); i++ {
		rs := resourceSpans.At(i)
		resource := rs.Resource()
		scopeSpans := rs.ScopeSpans()

		for j := 0; j < scopeSpans.Len(); j++ {
			ss := scopeSpans.At(j)
			scope := ss.Scope()
			spansSlice := ss.Spans()

			for k := 0; k < spansSlice.Len(); k++ {
				span := spansSlice.At(k)
				sd := e.convertSpan(span, resource, scope)
				spans = append(spans, sd)
			}
		}
	}

	if len(spans) == 0 {
		return nil
	}

	// Insert spans in batches
	return e.insertSpans(ctx, spans)
}

// convertSpan converts an OTLP span to internal span data
func (e *tracesExporter) convertSpan(
	span ptrace.Span,
	resource pcommon.Resource,
	scope pcommon.InstrumentationScope,
) *spanData {
	traceID := span.TraceID()
	spanID := span.SpanID()
	parentSpanID := span.ParentSpanID()

	timestamp := time.Unix(0, int64(span.StartTimestamp()))
	duration := uint64(span.EndTimestamp() - span.StartTimestamp())

	// Calculate ts_bucket
	tsBucket := uint64(timestamp.Unix() - (timestamp.Unix() % e.config.TsBucketSeconds))

	// Extract service name from resource
	serviceName := "unknown"
	if val, ok := resource.Attributes().Get("service.name"); ok {
		serviceName = val.Str()
	}

	// Extract attributes by type
	attrsString := make(map[string]string)
	attrsNumber := make(map[string]float64)
	attrsBool := make(map[string]bool)

	// Extract custom_id_type and custom_id_value from span attributes
	var customIDType, customIDValue string

	span.Attributes().Range(func(k string, v pcommon.Value) bool {
		switch v.Type() {
		case pcommon.ValueTypeStr:
			attrsString[k] = v.Str()
			// Extract custom ID fields
			if k == "custom_id_name" {
				customIDType = v.Str()
			} else if k == "custom_id_value" {
				customIDValue = v.Str()
			}
		case pcommon.ValueTypeInt:
			attrsNumber[k] = float64(v.Int())
		case pcommon.ValueTypeDouble:
			attrsNumber[k] = v.Double()
		case pcommon.ValueTypeBool:
			attrsBool[k] = v.Bool()
		}
		return true
	})

	// Extract resource attributes (always strings)
	resourceAttrs := make(map[string]string)
	resource.Attributes().Range(func(k string, v pcommon.Value) bool {
		resourceAttrs[k] = v.AsString()
		return true
	})

	// Convert events to tuple-compatible format: [](timestamp, name, attrs_string, attrs_number, attrs_bool)
	events := make([][]interface{}, 0, span.Events().Len())
	for i := 0; i < span.Events().Len(); i++ {
		event := span.Events().At(i)
		eventAttrsString := make(map[string]string)
		eventAttrsNumber := make(map[string]float64)
		eventAttrsBool := make(map[string]bool)

		event.Attributes().Range(func(k string, v pcommon.Value) bool {
			switch v.Type() {
			case pcommon.ValueTypeStr:
				eventAttrsString[k] = v.Str()
			case pcommon.ValueTypeInt:
				eventAttrsNumber[k] = float64(v.Int())
			case pcommon.ValueTypeDouble:
				eventAttrsNumber[k] = v.Double()
			case pcommon.ValueTypeBool:
				eventAttrsBool[k] = v.Bool()
			}
			return true
		})

		// Create tuple as slice: (timestamp, name, attrs_string, attrs_number, attrs_bool)
		events = append(events, []interface{}{
			time.Unix(0, int64(event.Timestamp())),
			event.Name(),
			eventAttrsString,
			eventAttrsNumber,
			eventAttrsBool,
		})
	}

	// Convert links to tuple-compatible format: [](trace_id, span_id, trace_state, attributes)
	links := make([][]interface{}, 0, span.Links().Len())
	for i := 0; i < span.Links().Len(); i++ {
		link := span.Links().At(i)
		linkAttrs := make(map[string]string)
		link.Attributes().Range(func(k string, v pcommon.Value) bool {
			linkAttrs[k] = v.AsString()
			return true
		})

		linkTraceID := link.TraceID()
		linkSpanID := link.SpanID()

		// Create tuple as slice: (trace_id, span_id, trace_state, attributes)
		links = append(links, []interface{}{
			linkTraceID[:], // FixedString(16)
			linkSpanID[:],  // FixedString(8)
			link.TraceState().AsRaw(),
			linkAttrs,
		})
	}

	return &spanData{
		TsBucket:            tsBucket,
		TraceID:             traceID[:],
		SpanID:              spanID[:],
		ParentSpanID:        parentSpanID[:],
		Timestamp:           timestamp,
		Duration:            duration,
		ServiceName:         serviceName,
		Name:                span.Name(),
		CustomIDType:        customIDType,
		CustomIDValue:       customIDValue,
		SpanKind:            span.Kind().String(),
		StatusCode:          span.Status().Code().String(),
		StatusMessage:       span.Status().Message(),
		ResourceAttrsString: resourceAttrs,
		SpanAttrsString:     attrsString,
		SpanAttrsNumber:     attrsNumber,
		SpanAttrsBool:       attrsBool,
		Events:              events,
		Links:               links,
		ScopeName:           scope.Name(),
		ScopeVersion:        scope.Version(),
		TraceState:          span.TraceState().AsRaw(),
		Flags:               uint32(span.Flags()),
	}
}

// insertSpans inserts spans into ClickHouse distributed table using native batch
func (e *tracesExporter) insertSpans(ctx context.Context, spans []*spanData) error {
	// Use distributed table for writes
	tableName := fmt.Sprintf("%s.distributed_%s", e.config.Database, e.config.Table)

	// Create native batch for efficient inserts
	batch, err := e.conn.PrepareBatch(ctx, fmt.Sprintf(`
		INSERT INTO %s (
			ts_bucket, trace_id, span_id, parent_span_id,
			timestamp, duration, service_name, name,
			custom_id_type, custom_id_value,
			span_kind, status_code, status_message,
			resource_attributes_string,
			span_attributes_string, span_attributes_number, span_attributes_bool,
			events, links,
			scope_name, scope_version, trace_state, flags
		)`, tableName))
	if err != nil {
		return fmt.Errorf("failed to prepare batch: %w", err)
	}

	// Append spans to batch
	for _, span := range spans {
		err := batch.Append(
			span.TsBucket,
			span.TraceID,
			span.SpanID,
			span.ParentSpanID,
			span.Timestamp,
			span.Duration,
			span.ServiceName,
			span.Name,
			span.CustomIDType,
			span.CustomIDValue,
			span.SpanKind,
			span.StatusCode,
			span.StatusMessage,
			span.ResourceAttrsString,
			span.SpanAttrsString,
			span.SpanAttrsNumber,
			span.SpanAttrsBool,
			span.Events,
			span.Links,
			span.ScopeName,
			span.ScopeVersion,
			span.TraceState,
			span.Flags,
		)
		if err != nil {
			e.logger.Error("Failed to append span to batch",
				zap.String("trace_id", hex.EncodeToString(span.TraceID)),
				zap.String("span_id", hex.EncodeToString(span.SpanID)),
				zap.Error(err),
			)
			return fmt.Errorf("failed to append span: %w", err)
		}
	}

	// Send the batch
	if err := batch.Send(); err != nil {
		return fmt.Errorf("failed to send batch: %w", err)
	}

	e.logger.Debug("Inserted spans", zap.Int("count", len(spans)))
	return nil
}

// spanData represents a span to be inserted into ClickHouse
type spanData struct {
	TsBucket            uint64
	TraceID             []byte
	SpanID              []byte
	ParentSpanID        []byte
	Timestamp           time.Time
	Duration            uint64
	ServiceName         string
	Name                string
	CustomIDType        string
	CustomIDValue       string
	SpanKind            string
	StatusCode          string
	StatusMessage       string
	ResourceAttrsString map[string]string
	SpanAttrsString     map[string]string
	SpanAttrsNumber     map[string]float64
	SpanAttrsBool       map[string]bool
	// Events as tuple-compatible slice: [](timestamp, name, attrs_string, attrs_number, attrs_bool)
	Events [][]interface{}
	// Links as tuple-compatible slice: [](trace_id, span_id, trace_state, attributes)
	Links        [][]interface{}
	ScopeName    string
	ScopeVersion string
	TraceState   string
	Flags        uint32
}

// createSchema creates the database and table if they don't exist
func (e *tracesExporter) createSchema(ctx context.Context) error {
	// Create database
	_, err := e.db.ExecContext(ctx, fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS %s ON CLUSTER %s",
		e.config.Database,
		e.config.Cluster,
	))
	if err != nil {
		return fmt.Errorf("failed to create database: %w", err)
	}

	e.logger.Info("Database created or already exists", zap.String("database", e.config.Database))

	// Create table (using the schema from CLICKHOUSE_SCHEMA.md)
	tableName := fmt.Sprintf("%s.%s", e.config.Database, e.config.Table)
	createTableSQL := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s ON CLUSTER %s
		(
			ts_bucket           UInt64 CODEC(Delta(8), LZ4),
			trace_id            FixedString(16) CODEC(LZ4),
			span_id             FixedString(8) CODEC(LZ4),
			parent_span_id      FixedString(8) CODEC(LZ4),
			timestamp           DateTime64(9, 'UTC') CODEC(Delta(8), LZ4),
			duration            UInt64 CODEC(Delta(8), LZ4),
			service_name        LowCardinality(String) CODEC(ZSTD(1)),
			name                String CODEC(ZSTD(1)),
			custom_id_type      LowCardinality(String) CODEC(ZSTD(1)),
			custom_id_value     String CODEC(ZSTD(1)),
			span_kind           LowCardinality(String) CODEC(ZSTD(1)),
			status_code         LowCardinality(String) CODEC(ZSTD(1)),
			status_message      String CODEC(ZSTD(1)),
			resource_attributes_string Map(LowCardinality(String), String) CODEC(ZSTD(1)),
			span_attributes_string Map(LowCardinality(String), String) CODEC(ZSTD(1)),
			span_attributes_number Map(LowCardinality(String), Float64) CODEC(ZSTD(1)),
			span_attributes_bool   Map(LowCardinality(String), Bool) CODEC(ZSTD(1)),
			events              Array(Tuple(
				timestamp       DateTime64(9, 'UTC'),
				name            String,
				attributes_string Map(String, String),
				attributes_number Map(String, Float64),
				attributes_bool   Map(String, Bool)
			)) CODEC(ZSTD(1)),
			links               Array(Tuple(
				trace_id        FixedString(16),
				span_id         FixedString(8),
				trace_state     String,
				attributes      Map(String, String)
			)) CODEC(ZSTD(1)),
			scope_name          String CODEC(ZSTD(1)),
			scope_version       String CODEC(ZSTD(1)),
			trace_state         String CODEC(ZSTD(1)),
			flags               UInt32 CODEC(ZSTD(1)),
			ingested_at         DateTime DEFAULT now(),
			INDEX idx_trace_id trace_id TYPE bloom_filter(0.001) GRANULARITY 1,
			INDEX idx_custom_id_value custom_id_value TYPE bloom_filter(0.001) GRANULARITY 1,
			INDEX idx_duration duration TYPE minmax GRANULARITY 1,
			INDEX idx_status_code status_code TYPE set(0) GRANULARITY 4,
			INDEX idx_span_attr_str_key mapKeys(span_attributes_string) TYPE bloom_filter(0.01) GRANULARITY 1,
			INDEX idx_span_attr_str_val mapValues(span_attributes_string) TYPE bloom_filter(0.01) GRANULARITY 1,
			INDEX idx_span_attr_num_key mapKeys(span_attributes_number) TYPE bloom_filter(0.01) GRANULARITY 1,
			INDEX idx_res_attr_key mapKeys(resource_attributes_string) TYPE bloom_filter(0.01) GRANULARITY 1,
			INDEX idx_res_attr_val mapValues(resource_attributes_string) TYPE bloom_filter(0.01) GRANULARITY 1,
			INDEX idx_name name TYPE tokenbf_v1(4096, 3, 0) GRANULARITY 4
		)
		ENGINE = MergeTree()
		PARTITION BY toDate(timestamp)
		ORDER BY (ts_bucket, service_name, name, toUnixTimestamp64Nano(timestamp))
		TTL toDate(timestamp) + INTERVAL 15 DAY
		SETTINGS 
			index_granularity = 8192,
			ttl_only_drop_parts = 1
	`, tableName, e.config.Cluster)

	_, err = e.db.ExecContext(ctx, createTableSQL)
	if err != nil {
		return fmt.Errorf("failed to create table: %w", err)
	}

	e.logger.Info("Table created or already exists", zap.String("table", tableName))

	// Create distributed table for read/write operations
	distributedTableName := fmt.Sprintf("%s.distributed_%s", e.config.Database, e.config.Table)
	createDistributedTableSQL := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s ON CLUSTER %s
		AS %s
		ENGINE = Distributed(%s, %s, %s, cityHash64(trace_id))
	`, distributedTableName, e.config.Cluster, tableName, e.config.Cluster, e.config.Database, e.config.Table)

	_, err = e.db.ExecContext(ctx, createDistributedTableSQL)
	if err != nil {
		return fmt.Errorf("failed to create distributed table: %w", err)
	}

	e.logger.Info("Distributed table created or already exists", zap.String("table", distributedTableName))
	return nil
}
