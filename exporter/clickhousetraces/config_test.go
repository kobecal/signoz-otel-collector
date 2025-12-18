package clickhousetraces

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		config  *Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: &Config{
				DSN:             "clickhouse://default:password@localhost:9000/otlp",
				Database:        "otlp",
				Table:           "otel_traces",
				Cluster:         "no_replica",
				TsBucketSeconds: 1800,
			},
			wantErr: false,
		},
		{
			name: "missing DSN",
			config: &Config{
				Database: "otlp",
			},
			wantErr: true,
			errMsg:  "dsn is required",
		},
		{
			name: "applies defaults",
			config: &Config{
				DSN: "clickhouse://default:password@localhost:9000/otlp",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if tt.wantErr {
				require.Error(t, err)
				if tt.errMsg != "" {
					assert.Contains(t, err.Error(), tt.errMsg)
				}
			} else {
				require.NoError(t, err)
				// Check defaults are applied
				if tt.name == "applies defaults" {
					assert.Equal(t, "otlp", tt.config.Database)
					assert.Equal(t, "otel_traces", tt.config.Table)
					assert.Equal(t, "no_replica", tt.config.Cluster)
					assert.Equal(t, int64(1800), tt.config.TsBucketSeconds)
				}
			}
		})
	}
}
