# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/orchestrator ./cmd/orchestrator

FROM alpine:3.24
RUN apk add --no-cache ca-certificates && \
    adduser -D -H -u 10001 appuser
COPY --from=builder /out/orchestrator /usr/local/bin/orchestrator
# Без root: в Docker orchestrator ходит через docker-proxy по TCP, сокет ему не нужен.
USER appuser
# Не non-root: этому сервису нужен /var/run/docker.sock, чтобы поднимать
# песочницы (см. Sandbox), а доступ к сокету и так эквивалентен root на
# хосте — непривилегированный UID внутри контейнера здесь ничего не
# ограничивает, только мешает читать сокет.

EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/orchestrator"]
