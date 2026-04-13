package prometheusmetricsexporter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/gogo/protobuf/proto"
	"github.com/golang/snappy"
	"github.com/prometheus/prometheus/prompb"
	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/exporter"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.uber.org/zap"

	"github.com/open-telemetry/opentelemetry-collector-contrib/pkg/translator/prometheusremotewrite"
)

type prometheusMetricsExporter struct {
	cfg               *Config
	client            *http.Client
	logger            *zap.Logger
	telemetrySettings component.TelemetrySettings
	wg                sync.WaitGroup
	shutdownCh        chan struct{}
	exportSettings    prometheusremotewrite.Settings
}

func newPrometheusMetricsExporter(cfg *Config, set exporter.Settings) (*prometheusMetricsExporter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &prometheusMetricsExporter{
		cfg:               cfg,
		logger:            set.Logger,
		telemetrySettings: set.TelemetrySettings,
		shutdownCh:        make(chan struct{}),
		exportSettings: prometheusremotewrite.Settings{
			AddMetricSuffixes: false,
			DisableTargetInfo: true,
		},
	}, nil
}

func (e *prometheusMetricsExporter) start(ctx context.Context, host component.Host) error {
	client, err := e.cfg.ClientConfig.ToClient(ctx, host, e.telemetrySettings)
	if err != nil {
		return fmt.Errorf("failed to create HTTP client: %w", err)
	}
	e.client = client
	return nil
}

func (e *prometheusMetricsExporter) shutdown(_ context.Context) error {
	select {
	case <-e.shutdownCh:
	default:
		close(e.shutdownCh)
	}
	e.wg.Wait()
	return nil
}

func (e *prometheusMetricsExporter) pushMetrics(ctx context.Context, md pmetric.Metrics) error {
	e.wg.Add(1)
	defer e.wg.Done()

	select {
	case <-e.shutdownCh:
		return errors.New("exporter is shutting down")
	default:
	}

	tsMap, err := prometheusremotewrite.FromMetrics(md, e.exportSettings)
	if err != nil {
		e.logger.Debug("partial error translating metrics to Prometheus remote write format",
			zap.Error(err), zap.Int("translated", len(tsMap)))
	}

	if len(tsMap) == 0 {
		return nil
	}

	timeSeries := make([]prompb.TimeSeries, 0, len(tsMap))
	for _, ts := range tsMap {
		timeSeries = append(timeSeries, *ts)
	}

	writeReq := &prompb.WriteRequest{Timeseries: timeSeries}
	return e.send(ctx, writeReq)
}

func (e *prometheusMetricsExporter) send(ctx context.Context, req *prompb.WriteRequest) error {
	data, err := proto.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal WriteRequest: %w", err)
	}

	compressed := snappy.Encode(nil, data)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, e.cfg.ClientConfig.Endpoint, bytes.NewReader(compressed))
	if err != nil {
		return fmt.Errorf("failed to create HTTP request: %w", err)
	}

	httpReq.Header.Set("Content-Encoding", "snappy")
	httpReq.Header.Set("Content-Type", "application/x-protobuf")
	httpReq.Header.Set("X-Prometheus-Remote-Write-Version", "0.1.0")

	resp, err := e.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("remote write request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("remote write returned HTTP %s: %s", resp.Status, body)
}
