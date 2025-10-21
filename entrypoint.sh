#!/bin/bash
set -euo pipefail

/config-center-adapter

if [[ -f "/tmp/env_vars" ]]; then
	echo "Loading environment variables from configcenter"
	export $(grep -v '^#' /tmp/env_vars | xargs)
	rm -f /tmp/env_vars  # 清理临时文件
fi

# if APP_NAME contains "otel-consumer", use otel-consumer-config.yaml.tmpl
if [[ "$APP_NAME" == *"otel-consumer"* ]]; then
	gomplate -f /conf/otel-consumer-config.yaml.tmpl -o /conf/otel-collector-config.yaml
else
	gomplate -f /conf/otel-collector-config.yaml.tmpl -o /conf/otel-collector-config.yaml
fi
gomplate -f /conf/otel-collector-opamp-config.yaml.tmpl -o /conf/otel-collector-opamp-config.yaml

echo "=== Starting SigNoz Collector ==="
exec /signoz-otel-collector  --config /conf/otel-collector-config.yaml --manager-config /conf/otel-collector-opamp-config.yaml