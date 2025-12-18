# ClickHouse Traces Exporter

OpenTelemetry Collector exporter that sends trace data to ClickHouse.

## Features

- ✅ Binary trace/span ID storage (50% space savings)
- ✅ Time-bucketed indexing for fast time-range queries
- ✅ Split attributes by type (string/number/bool) for numeric comparisons
- ✅ Batch processing with configurable size and timeout
- ✅ Automatic retry with exponential backoff
- ✅ Sending queue with concurrent workers
- ✅ Schema auto-creation on startup (optional)
- ✅ Compatible with ClickHouse 25.x clusters
- ✅ **Distributed table support** - Automatically writes to `distributed_otel_traces` with trace-based sharding (`cityHash64(trace_id)`)
- ✅ **Optimized trace locality** - All spans of the same trace stored on the same node for fast retrieval

## Configuration

### Minimal Configuration

```yaml
exporters:
  clickhousetraces:
    dsn: "clickhouse://default:password@localhost:9000/otlp"
```

### Full Configuration

```yaml
exporters:
  clickhousetraces:
    # ClickHouse connection string (required)
    dsn: "clickhouse://username:password@host:port/database?dial_timeout=10s&max_execution_time=60"
    
    # Database name (default: "otlp")
    database: "otlp"
    
    # Table name (default: "otel_traces")
    table: "otel_traces"
    
    # Cluster name for distributed DDL (default: "no_replica")
    cluster: "no_replica"
    
    # Batch size (default: 1000)
    batch_size: 1000
    
    # Batch timeout (default: 5s)
    batch_timeout: 5s
    
    # Maximum batch size (default: 10000)
    max_batch_size: 10000
    
    # Time bucket interval in seconds (default: 1800 = 30 minutes)
    ts_bucket_seconds: 1800
    
    # Create schema on startup (default: false)
    # Set to true for first-time setup
    create_schema: false
    
    # Sending queue configuration
    sending_queue:
      enabled: true
      num_workers: 4
      queue_size: 1000
    
    # Retry configuration
    retry_on_failure:
      enabled: true
      initial_interval: 5s
      max_interval: 30s
      max_elapsed_time: 5m
```

## DSN Format

The DSN (Data Source Name) follows ClickHouse connection string format:

```
clickhouse://[username[:password]@][host][:port]/[database][?param=value[&param=value]]
```

**Common parameters:**
- `dial_timeout=10s` - Connection timeout
- `max_execution_time=60` - Query execution timeout
- `compress=true` - Enable compression
- `secure=true` - Use TLS
- `skip_verify=true` - Skip TLS certificate verification

**Example:**
```
clickhouse://default:mypassword@clickhouse.example.com:9000/otlp?dial_timeout=10s&compress=true&secure=true
```

## OpenTelemetry Collector Pipeline

Add the exporter to your collector configuration:

```yaml
receivers:
  otlp:
    protocols:
      grpc:
        endpoint: 0.0.0.0:4317
      http:
        endpoint: 0.0.0.0:4318

processors:
  batch:
    timeout: 10s
    send_batch_size: 1024

exporters:
  clickhousetraces:
    dsn: "clickhouse://default:password@localhost:9000/otlp"
    create_schema: true  # First time only
    batch_size: 1000
    batch_timeout: 5s

service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [batch]
      exporters: [clickhousetraces]
```

## Schema Creation

The exporter can automatically create the ClickHouse database, local tables, and distributed tables on startup by setting `create_schema: true`.

**What gets created:**
1. Database: `otlp`
2. Local table: `otlp.otel_traces` (storage layer on each node)
3. Distributed table: `otlp.distributed_otel_traces` (access layer for reads/writes)

**Important:** All writes go to `distributed_otel_traces`, which automatically distributes data across cluster nodes to local `otel_traces` tables.

**For manual schema creation**, run the SQL from `CLICKHOUSE_SCHEMA.md`:

```sql
-- Create database
CREATE DATABASE IF NOT EXISTS otlp ON CLUSTER no_replica;

-- Create local table (storage layer)
CREATE TABLE IF NOT EXISTS otlp.otel_traces ON CLUSTER no_replica ...

-- Create distributed table (access layer - REQUIRED)
CREATE TABLE IF NOT EXISTS otlp.distributed_otel_traces ON CLUSTER no_replica
AS otlp.otel_traces
ENGINE = Distributed(no_replica, otlp, otel_traces, cityHash64(trace_id));
```

**Sharding Strategy:** Uses `cityHash64(trace_id)` to ensure all spans belonging to the same trace are stored on the same cluster node, optimizing trace retrieval performance.

## Performance Tuning

### Batch Size
- **Small batches (100-500)**: Lower latency, more frequent writes
- **Large batches (1000-5000)**: Better throughput, higher latency
- **Recommended**: 1000 for balanced performance

### Queue Settings
- `num_workers`: Number of concurrent batch processors (default: 4)
- `queue_size`: Maximum batches in queue (default: 1000)
- Increase for high-throughput scenarios (10k+ spans/sec)

### Time Bucketing
- `ts_bucket_seconds`: Time bucket interval in seconds
- **30 minutes (1800)**: Recommended for most workloads (48 buckets/day)
- **15 minutes (900)**: Better for short time-range queries (<1 hour)
- **1 hour (3600)**: Lower cardinality, less granular filtering

## Data Model

### Binary ID Storage
- Trace IDs: 32-char hex → 16-byte binary (FixedString(16))
- Span IDs: 16-char hex → 8-byte binary (FixedString(8))
- Automatic conversion during ingestion

### Typed Attributes
- **String attributes**: `span_attributes_string` Map
- **Numeric attributes**: `span_attributes_number` Map (Float64)
- **Boolean attributes**: `span_attributes_bool` Map (Bool)

Enables queries like:
```sql
WHERE span_attributes_number['http.response_size'] > 1000000
```

### Time Bucketing
- `ts_bucket`: Bucketed timestamp for efficient indexing
- Calculated as: `timestamp - (timestamp % ts_bucket_seconds)`
- Default: 30-minute intervals (1800 seconds)

## Monitoring

The exporter exposes metrics via the OpenTelemetry Collector metrics pipeline:

- `exporter_sent_spans` - Total spans sent successfully
- `exporter_send_failed_spans` - Total spans failed to send
- `exporter_queue_size` - Current queue size
- `exporter_enqueue_failed_spans` - Spans dropped due to queue full

## Troubleshooting

### Connection Errors
```
Error: failed to ping ClickHouse: dial tcp: connection refused
```
**Solution**: Check DSN, ensure ClickHouse is running and accessible

### Schema Errors
```
Error: code: 60, message: Table otlp.distributed_otel_traces doesn't exist
```
**Solution**: Set `create_schema: true` or create schema manually (both local and distributed tables required)

### Batch Insert Failures
```
Error: failed to insert span: code: 252, message: Too many parts
```
**Solution**: Increase `batch_size` or `batch_timeout` to reduce insert frequency

### Queue Full
```
Error: dropping spans, queue is full
```
**Solution**: Increase `queue_size` or `num_workers`

## Requirements

- Go 1.21+
- ClickHouse 25.x or later
- OpenTelemetry Collector 0.96.0+

## Testing

```bash
go test -v ./...
```

**Test Coverage**: 52.9%

**Test Suite Includes**:
- Configuration validation tests
- Factory and default config tests  
- OTLP span conversion tests
- Attribute type splitting tests (string/number/bool)
- Event and link conversion tests
- Time bucketing calculation tests

## Building

```bash
cd exporter/clickhousetraces
go mod download
go build
```

## Testing

```bash
go test -v ./...
```

## License

Apache 2.0
