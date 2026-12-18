# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/core-api ./cmd/core-api
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/worker ./cmd/worker

FROM alpine:3.24 AS core-api
RUN apk add --no-cache ca-certificates && \
    adduser -D -H -u 10001 appuser
COPY --from=builder /out/core-api /usr/local/bin/core-api
USER appuser

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/core-api"]

FROM alpine:3.24 AS worker
RUN apk add --no-cache ca-certificates && \
    adduser -D -H -u 10001 appuser
COPY --from=builder /out/worker /usr/local/bin/worker
USER appuser

ENTRYPOINT ["/usr/local/bin/worker"]
