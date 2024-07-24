# 使用一个基于Ubuntu的镜像

FROM us.gcr.io/aftership-admin/jenkins/golang-base:golang-1.22.1
COPY go.mod go.sum ./
RUN  go mod download
COPY    . .
RUN make GOARCH=amd64 build

# 设置工作目录
WORKDIR /go

# 将用户设置为root
USER root

RUN cp /go/.build/linux-amd64/signoz-collector /signoz-collector
COPY config/default-config.yaml /etc/otel/config.yaml

# 暴露OTLP端口
EXPOSE 4317 4318

# 设置入口点和默认命令
ENTRYPOINT ["/signoz-collector"]
CMD ["--config", "/etc/otel/config.yaml", "--manager-config", "/etc/opamp/config.yaml"]
