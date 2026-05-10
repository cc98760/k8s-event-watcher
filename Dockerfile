# 多阶段构建
# 阶段1: 构建
FROM golang:1.21-alpine AS builder

WORKDIR /build

# 安装依赖
RUN apk add --no-cache git

# 复制 go.mod 并下载依赖
COPY go.mod go.sum ./
RUN go mod download

# 复制源码
COPY . .

# 构建二进制文件
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o k8s-event-watcher ./cmd

# 阶段2: 运行
FROM alpine:3.19

WORKDIR /app

# 安装 ca-certificates (用于 HTTPS 连接)
RUN apk add --no-cache ca-certificates tzdata

# 从构建阶段复制二进制文件
COPY --from=builder /build/k8s-event-watcher .
COPY --from=builder /build/config.yaml .

# 创建数据目录
RUN mkdir -p /app/data/events

# 设置环境变量
ENV TZ=Asia/Shanghai

# 健康检查
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

# 暴露端口
EXPOSE 8080

# 运行
ENTRYPOINT ["./k8s-event-watcher"]
CMD ["--config", "config.yaml"]
