FROM golang:1.27-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata sqlite
WORKDIR /app

COPY --from=builder /app/server /app/server

RUN mkdir -p /var/data /app/uploads /app/backups

ENV APP_ENV=production \
    HOST=0.0.0.0 \
    PORT=10000 \
    DATABASE_DRIVER=sqlite \
    DATABASE_PATH=/var/data/syllabusos.db \
    UPLOAD_DIR=/var/data/uploads \
    BACKUP_DIR=/var/data/backups \
    AI_ENABLED=true \
    OLLAMA_BASE_URL=https://ollama.com \
    OLLAMA_MODEL=gpt-oss:20b \
    OLLAMA_TIMEOUT_SECONDS=60 \
    OLLAMA_MAX_RETRIES=2 \
    AI_EVAL_INTERVAL_MINUTES=10

EXPOSE 10000

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT}/health" || exit 1

CMD ["/app/server"]
