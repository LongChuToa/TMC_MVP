# syntax=docker/dockerfile:1

FROM golang:1.26.4-alpine AS build

WORKDIR /src
ENV CGO_ENABLED=0

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go generate ./cmd/server && \
    go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.23 AS runtime

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S -g 10001 app && \
    adduser -S -D -H -u 10001 -G app app

WORKDIR /app
COPY --from=build --chown=app:app /out/server ./server

ENV APP_PORT=5000 \
    GIN_MODE=release \
    TZ=Asia/Ho_Chi_Minh

USER app
EXPOSE 5000

HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD if [ -n "$TLS_CERT_FILE" ]; then wget --no-check-certificate -q -O /dev/null "https://127.0.0.1:${APP_PORT}/health"; else wget -q -O /dev/null "http://127.0.0.1:${APP_PORT}/health"; fi

ENTRYPOINT ["/app/server"]
