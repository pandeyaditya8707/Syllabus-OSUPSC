FROM golang:1.27-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S appgroup && \
    adduser -S -G appgroup appuser

WORKDIR /app

COPY --from=builder /app/server /app/server

RUN mkdir -p /tmp/uploads /tmp/backups && \
    chown -R appuser:appgroup /app /tmp/uploads /tmp/backups

# Leave DATABASE_DRIVER unset so DATABASE_URL auto-detects postgres (or set sqlite explicitly).
ENV APP_ENV=production \
    HOST=0.0.0.0 \
    PORT=10000 \
    UPLOAD_DIR=/tmp/uploads \
    BACKUP_DIR=/tmp/backups \
    SEED_ON_STARTUP=false \
    SCHEDULER_ENABLED=false \
    AI_ENABLED=true

USER appuser

EXPOSE 10000

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT}/health" >/dev/null || exit 1

CMD ["/app/server"]
