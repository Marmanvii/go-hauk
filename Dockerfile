FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go test ./... && CGO_ENABLED=0 go build -ldflags="-s -w" -o hauk .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 hauk
COPY --from=builder /app/hauk /usr/local/bin/
EXPOSE 8080
USER hauk
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD sh -c 'port="${HAUK_LISTEN_ADDR##*:}"; wget -qO- "http://127.0.0.1:${port:-8080}/healthz" >/dev/null || exit 1'
CMD ["hauk"]
