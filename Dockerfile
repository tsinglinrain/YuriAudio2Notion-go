# syntax=docker/dockerfile:1.7

# ─── Build stage ────────────────────────────────────────────────────────────
# golang:<ver>-alpine 体积小, 构建期不需要 glibc——CGO=0 静态编译时无所谓.
FROM golang:1.25-alpine AS builder

WORKDIR /src

# 单独 COPY go.mod/go.sum 是为了利用 layer cache:
# 改业务代码时, 只要依赖没变, go mod download 这一层就直接复用.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# 静态编译——产物零依赖, 跑在 alpine / distroless / scratch 都行.
#   CGO_ENABLED=0      不链接 libc, 走纯 Go 的 net / os/user 等实现
#   -trimpath          剥掉源码绝对路径, 二进制不暴露构建机器目录结构
#   -ldflags "-s -w"   去掉 symbol table + DWARF 调试信息, 体积砍一半
#   -X ...appVersion   把构建期 VERSION 注入 internal/api 里的 const, 用于 /health
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux \
    go build \
        -trimpath \
        -ldflags="-s -w -X github.com/tsinglinrain/yuriaudio2notion-go/internal/api.appVersion=${VERSION}" \
        -o /out/server \
        ./cmd/server

# ─── Runtime stage ──────────────────────────────────────────────────────────
# 选 alpine 而非 distroless: 自带 busybox wget 给 HEALTHCHECK 用; 自带 tzdata + ca-certs.
# 镜像最终 ~15MB.
FROM alpine:3.20

# ca-certificates: HTTPS 调 Notion / Fanjiao 必需
# tzdata:          Notion 的 created_time 等字段如果以后做时区处理用得上
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S app && adduser -S -G app app

# /app/data: cover_cache.json 落在这, 配合 compose 的 volume 持久化.
# main.go 里 NewCoverCache 用相对路径 "cover_cache.json", 所以把 WORKDIR 设到这里.
WORKDIR /app/data

COPY --from=builder /out/server /app/server

RUN chown -R app:app /app
USER app

EXPOSE 5050

# busybox wget: -q 静默, -O- 输出到 stdout (丢到 /dev/null 不写盘)
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O- http://localhost:5050/health > /dev/null || exit 1

ENTRYPOINT ["/app/server"]
