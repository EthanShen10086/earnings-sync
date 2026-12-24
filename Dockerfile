# Multi-stage image for earnings-sync HTTP API.
# Build: docker build -t earnings-sync:local .
# Run:   docker run --rm -p 127.0.0.1:8090:8090 -e AUTH_MODE=bearer -e AUTH_BEARER_TOKEN=... earnings-sync:local

FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 earnings \
    && adduser -S -D -H -u 10001 -G earnings earnings
WORKDIR /app
COPY --from=build /out/server /app/server
COPY configs /app/configs
COPY migrations /app/migrations
COPY trpc_go.container.yaml /app/trpc_go.yaml
RUN chown -R earnings:earnings /app
ENV MIGRATIONS_DIR=/app/migrations
ENV STORAGE_MODE=sheets-only
ENV APP_ENV=production
EXPOSE 8090 8091
USER earnings
ENTRYPOINT ["/app/server"]
CMD ["-conf", "/app/trpc_go.yaml"]
