# 使用一个基于Ubuntu的镜像

FROM asia-east1-docker.pkg.dev/aftership-admin/ci-artifacts/golang-onbuild:golang-1.23.3
COPY go.mod go.sum ./
RUN  go mod download  -x 
COPY    . .
RUN make GOOS=linux GOARCH=amd64 build

RUN apt-get update && apt-get install -y curl \
    && curl -sSL "https://github.com/hairyhenderson/gomplate/releases/latest/download/gomplate_linux-amd64" \
       -o /usr/local/bin/gomplate \
    && chmod +x /usr/local/bin/gomplate \
    && apt-get autoremove -y \
    && rm -rf /var/lib/apt/lists/*

# 将用户设置为root将用户设置为root
USER root

COPY conf/otel-collector-config.yaml.tmpl /conf/otel-collector-config.yaml.tmpl
COPY conf/otel-collector-opamp-config.yaml.tmpl /conf/otel-collector-opamp-config.yaml.tmpl
COPY entrypoint.sh /entrypoint.sh

RUN chmod +x /entrypoint.sh
RUN mkdir -p /etc/otel && \
    touch /etc/otel/signozcol-config.yaml
# COPY .build/linux-amd64/signoz-otel-collector /signoz-otel-collector
# COPY config/default-config.yaml /conf/otel-collector-config.yaml
# COPY config/default-manager-config.yaml /conf/otel-collector-opamp-config.yaml

# 暴露OTLP端口
EXPOSE 4317 4318

# remove repo files in /deploy/*
RUN rm -rf /deploy/*

# 设置入口点和默认命令
ENTRYPOINT ["/entrypoint.sh"]