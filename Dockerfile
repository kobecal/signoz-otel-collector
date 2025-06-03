# 使用一个基于Ubuntu的镜像

FROM asia-east1-docker.pkg.dev/aftership-admin/ci-artifacts/golang-onbuild:golang-1.23.3
COPY go.mod go.sum ./
RUN  go mod download  -x 
COPY    . .
RUN make GOOS=linux GOARCH=amd64 build

# 将用户设置为root将用户设置为root
USER root

# COPY .build/linux-amd64/signoz-otel-collector /signoz-otel-collector
# COPY config/default-config.yaml /conf/otel-collector-config.yaml
# COPY config/default-manager-config.yaml /conf/otel-collector-opamp-config.yaml

# 暴露OTLP端口
EXPOSE 4317 4318

# remove repo files in /deploy/*
RUN rm -rf /deploy/*

# 设置入口点和默认命令
ENTRYPOINT ["/signoz-collector"]
CMD ["--config", "/conf/otel-collector-config.yaml", "--manager-config", "/conf/otel-collector-opamp-config.yaml"]