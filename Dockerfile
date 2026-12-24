# Multi-stage image for earnings-sync HTTP API.
# Build: docker build -t earnings-sync:local .
# Run:   docker run --rm -p 8090:8090 -e AUTH_MODE=bearer -e AUTH_BEARER_TOKEN=... earnings-sync:local
# Local process default is 127.0.0.1:8090 (trpc_go.yaml). This image uses trpc_go.container.yaml (0.0.0.0).

FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.21@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
RUN apk add --no-cache ca-certificates tzdata \
	&& adduser -D -H -u 65532 earnings
WORKDIR /app
COPY --from=build /out/server /app/server
COPY configs /app/configs
COPY migrations /app/migrations
COPY trpc_go.container.yaml /app/trpc_go.yaml
ENV MIGRATIONS_DIR=/app/migrations
ENV STORAGE_MODE=sheets-only
EXPOSE 8090 8091
USER 65532:65532
ENTRYPOINT ["/app/server"]
CMD ["-conf", "/app/trpc_go.yaml"]
