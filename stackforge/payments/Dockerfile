FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go test ./... && CGO_ENABLED=0 go build -o /app ./cmd/app
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
RUN mkdir /receipts && chown 65532:65532 /receipts
ENV RECEIPTS_DIR=/receipts
COPY --from=build /app /app
USER 65532:65532
ENTRYPOINT ["/app"]
