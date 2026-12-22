# ---- Builder Stage ----
FROM golang:1.27-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

# Cache: 先 COPY go.mod/go.sum 让 docker 层命中 cache，依赖变动才重新 download
COPY go.mod go.sum ./
RUN go mod download

# 再 COPY 源码
COPY . .

ARG BUILD_VERSION=dev
ARG BUILD_COMMIT=none
ARG BUILD_TIME=unknown

# 版本信息注入 cmd/service 包（package main，符号前缀必须是 main.）
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w -X 'main.Version=${BUILD_VERSION}' -X 'main.Commit=${BUILD_COMMIT}' -X 'main.BuildTime=${BUILD_TIME}'" \
    -o /dms-server-api ./cmd/service

# ---- Runtime Stage ----
FROM gcr.io/distroless/static:nonroot AS runtime

WORKDIR /

# 二进制 + CA certs + timezone data（用于 Zap time / OTel stdout timezone）
COPY --from=builder /dms-server-api /dms-server-api
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/dms-server-api"]
CMD ["serve"]
