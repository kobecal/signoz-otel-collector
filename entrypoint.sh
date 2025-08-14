#!/bin/bash
set -euo pipefail

/config-center-adapter

if [[ -f "/tmp/env_vars" ]]; then
	echo "Loading environment variables from configcenter"
	export $(grep -v '^#' /tmp/env_vars | xargs)
	rm -f /tmp/env_vars  # 清理临时文件
fi

# gomplate -f /conf/otel-collector-config.yaml.tmpl -o /conf/otel-collector-config.yaml
# gomplate -f /conf/otel-collector-opamp-config.yaml.tmpl -o /conf/otel-collector-opamp-config.yaml

echo "=== Starting SigNoz Collector ==="
exec /signoz-otel-collector  --config /conf/otel-collector-config.yaml --manager-config /conf/otel-collector-opamp-config.yaml