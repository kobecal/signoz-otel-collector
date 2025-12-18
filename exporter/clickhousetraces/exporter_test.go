package clickhousetraces

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"
)

func TestNewTracesExporter(t *testing.T) {
	logger := zap.NewNop()
	config := &Config{
		DSN:             "clickhouse://default:password@localhost:9000/otlp",
		Database:        "otlp",
		Table:           "otel_traces",
		Cluster:         "no_replica",
		TsBucketSeconds: 1800,
	}

	exp, err := newTracesExporter(logger, config)
	require.NoError(t, err)
	require.NotNil(t, exp)
	assert.Equal(t, config, exp.config)
	assert.Equal(t, logger, exp.logger)
}

func TestConvertSpan(t *testing.T) {
	logger := zap.NewNop()
	config := &Config{
		TsBucketSeconds: 1800,
	}
	exp := &tracesExporter{
		logger: logger,
		config: config,
	}

	// Create test span
	span := ptrace.NewSpan()
	span.SetTraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	span.SetSpanID([8]byte{1, 2, 3, 4, 5, 6, 7, 8})
	span.SetParentSpanID([8]byte{0, 0, 0, 0, 0, 0, 0, 0})
	span.SetName("test-span")
	span.SetKind(ptrace.SpanKindServer)
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Now()))
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Now().Add(100 * time.Millisecond)))
	span.Status().SetCode(ptrace.StatusCodeOk)
	span.Status().SetMessage("success")

	// Add attributes
	span.Attributes().PutStr("http.method", "GET")
	span.Attributes().PutInt("http.status_code", 200)
	span.Attributes().PutBool("http.https", true)
	span.Attributes().PutDouble("http.response_size", 1024.5)

	// Create resource
	resource := pcommon.NewResource()
	resource.Attributes().PutStr("service.name", "test-service")
	resource.Attributes().PutStr("host.name", "test-host")

	// Create scope
	scope := pcommon.NewInstrumentationScope()
	scope.SetName("test-scope")
	scope.SetVersion("1.0.0")

	// Convert span
	spanData := exp.convertSpan(span, resource, scope)

	// Verify conversion
	require.NotNil(t, spanData)
	assert.Equal(t, "test-service", spanData.ServiceName)
	assert.Equal(t, "test-span", spanData.Name)
	assert.Equal(t, "Server", spanData.SpanKind)
	assert.Equal(t, "Ok", spanData.StatusCode)
	assert.Equal(t, "success", spanData.StatusMessage)

	// Verify trace/span IDs
	assert.Len(t, spanData.TraceID, 16)
	assert.Len(t, spanData.SpanID, 8)
	assert.Len(t, spanData.ParentSpanID, 8)

	// Verify attributes are split by type
	assert.Contains(t, spanData.SpanAttrsString, "http.method")
	assert.Equal(t, "GET", spanData.SpanAttrsString["http.method"])

	assert.Contains(t, spanData.SpanAttrsNumber, "http.status_code")
	assert.Equal(t, float64(200), spanData.SpanAttrsNumber["http.status_code"])

	assert.Contains(t, spanData.SpanAttrsBool, "http.https")
	assert.Equal(t, true, spanData.SpanAttrsBool["http.https"])

	assert.Contains(t, spanData.SpanAttrsNumber, "http.response_size")
	assert.Equal(t, 1024.5, spanData.SpanAttrsNumber["http.response_size"])

	// Verify resource attributes
	assert.Contains(t, spanData.ResourceAttrsString, "service.name")
	assert.Equal(t, "test-service", spanData.ResourceAttrsString["service.name"])
	assert.Contains(t, spanData.ResourceAttrsString, "host.name")
	assert.Equal(t, "test-host", spanData.ResourceAttrsString["host.name"])

	// Verify scope
	assert.Equal(t, "test-scope", spanData.ScopeName)
	assert.Equal(t, "1.0.0", spanData.ScopeVersion)

	// Verify ts_bucket calculation
	expectedBucket := uint64(spanData.Timestamp.Unix() - (spanData.Timestamp.Unix() % config.TsBucketSeconds))
	assert.Equal(t, expectedBucket, spanData.TsBucket)
}

func TestConvertSpanWithEvents(t *testing.T) {
	logger := zap.NewNop()
	config := &Config{
		TsBucketSeconds: 1800,
	}
	exp := &tracesExporter{
		logger: logger,
		config: config,
	}

	// Create test span with events
	span := ptrace.NewSpan()
	span.SetTraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	span.SetSpanID([8]byte{1, 2, 3, 4, 5, 6, 7, 8})
	span.SetName("test-span")
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Now()))
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Now().Add(100 * time.Millisecond)))

	// Add event
	event := span.Events().AppendEmpty()
	event.SetName("exception")
	event.SetTimestamp(pcommon.NewTimestampFromTime(time.Now()))
	event.Attributes().PutStr("exception.type", "RuntimeError")
	event.Attributes().PutStr("exception.message", "Something went wrong")
	event.Attributes().PutInt("exception.code", 500)
	event.Attributes().PutBool("exception.escaped", false)

	resource := pcommon.NewResource()
	resource.Attributes().PutStr("service.name", "test-service")
	scope := pcommon.NewInstrumentationScope()

	spanData := exp.convertSpan(span, resource, scope)

	require.NotNil(t, spanData)
	require.Len(t, spanData.Events, 1)

	// Events are now tuples: [](timestamp, name, attrs_string, attrs_number, attrs_bool)
	eventTuple := spanData.Events[0]
	eventName := eventTuple[1].(string)
	eventAttrsString := eventTuple[2].(map[string]string)
	eventAttrsNumber := eventTuple[3].(map[string]float64)
	eventAttrsBool := eventTuple[4].(map[string]bool)

	assert.Equal(t, "exception", eventName)
	assert.Contains(t, eventAttrsString, "exception.type")
	assert.Equal(t, "RuntimeError", eventAttrsString["exception.type"])
	assert.Contains(t, eventAttrsNumber, "exception.code")
	assert.Equal(t, float64(500), eventAttrsNumber["exception.code"])
	assert.Contains(t, eventAttrsBool, "exception.escaped")
	assert.Equal(t, false, eventAttrsBool["exception.escaped"])
}

func TestConvertSpanWithLinks(t *testing.T) {
	logger := zap.NewNop()
	config := &Config{
		TsBucketSeconds: 1800,
	}
	exp := &tracesExporter{
		logger: logger,
		config: config,
	}

	// Create test span with links
	span := ptrace.NewSpan()
	span.SetTraceID([16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	span.SetSpanID([8]byte{1, 2, 3, 4, 5, 6, 7, 8})
	span.SetName("test-span")
	span.SetStartTimestamp(pcommon.NewTimestampFromTime(time.Now()))
	span.SetEndTimestamp(pcommon.NewTimestampFromTime(time.Now().Add(100 * time.Millisecond)))

	// Add link
	link := span.Links().AppendEmpty()
	link.SetTraceID([16]byte{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17})
	link.SetSpanID([8]byte{2, 3, 4, 5, 6, 7, 8, 9})
	link.TraceState().FromRaw("key=value")
	link.Attributes().PutStr("link.type", "follows_from")

	resource := pcommon.NewResource()
	resource.Attributes().PutStr("service.name", "test-service")
	scope := pcommon.NewInstrumentationScope()

	spanData := exp.convertSpan(span, resource, scope)

	require.NotNil(t, spanData)
	require.Len(t, spanData.Links, 1)

	// Links are now tuples: [](trace_id, span_id, trace_state, attributes)
	linkTuple := spanData.Links[0]
	linkTraceID := linkTuple[0].([]byte)
	linkSpanID := linkTuple[1].([]byte)
	linkTraceState := linkTuple[2].(string)
	linkAttrs := linkTuple[3].(map[string]string)

	assert.Equal(t, []byte{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17}, linkTraceID)
	assert.Equal(t, []byte{2, 3, 4, 5, 6, 7, 8, 9}, linkSpanID)
	assert.Equal(t, "key=value", linkTraceState)
	assert.Contains(t, linkAttrs, "link.type")
	assert.Equal(t, "follows_from", linkAttrs["link.type"])
}

func TestPushTracesEmptyBatch(t *testing.T) {
	logger := zap.NewNop()
	config := &Config{
		TsBucketSeconds: 1800,
	}
	exp := &tracesExporter{
		logger: logger,
		config: config,
	}

	ctx := context.Background()
	traces := ptrace.NewTraces()

	err := exp.pushTraces(ctx, traces)
	assert.NoError(t, err)
}

func TestTsBucketCalculation(t *testing.T) {
	tests := []struct {
		name           string
		timestamp      time.Time
		bucketSeconds  int64
		expectedBucket uint64
	}{
		{
			name:           "30 minute bucket",
			timestamp:      time.Unix(1700000000, 0), // 2023-11-14 22:13:20
			bucketSeconds:  1800,
			expectedBucket: 1699999200, // 1700000000 - (1700000000 % 1800)
		},
		{
			name:           "15 minute bucket",
			timestamp:      time.Unix(1700000000, 0),
			bucketSeconds:  900,
			expectedBucket: 1699999200, // 1700000000 - (1700000000 % 900)
		},
		{
			name:           "1 hour bucket",
			timestamp:      time.Unix(1700000000, 0),
			bucketSeconds:  3600,
			expectedBucket: 1699999200, // 1700000000 - (1700000000 % 3600)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bucket := uint64(tt.timestamp.Unix() - (tt.timestamp.Unix() % tt.bucketSeconds))
			assert.Equal(t, tt.expectedBucket, bucket)
		})
	}
}
