# syntax=docker/dockerfile:1
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
COPY docs ./docs
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/reelmark ./cmd/reelmark

FROM alpine:3.20
# Full image includes ffmpeg for optional on-demand transcoding (M4).
# Build with --build-arg INSTALL_FFMPEG=false for a tiny direct-play-only image.
ARG INSTALL_FFMPEG=true
RUN apk add --no-cache ca-certificates tzdata \
    && if [ "$INSTALL_FFMPEG" = "true" ]; then \
        apk add --no-cache ffmpeg libva; \
        if [ "$(uname -m)" = "x86_64" ]; then apk add --no-cache intel-media-driver libva-intel-driver; fi; \
    fi \
    && mkdir -p /config /data /cache \
    && chown -R 65532:65532 /config /data /cache
COPY --from=build /out/reelmark /usr/local/bin/reelmark
LABEL org.opencontainers.image.title="reelmark" \
      org.opencontainers.image.description="Local video review, 5-star rating and organise web app" \
      org.opencontainers.image.source="https://github.com/1368129224/reelmark" \
      org.opencontainers.image.licenses="LicenseRef-MITNC-1.1"
ENV REELMARK_CONFIG=/config/config.toml \
    REELMARK_DATA=/data \
    REELMARK_CACHE=/cache \
    GOMEMLIMIT=128MiB
USER 65532:65532
EXPOSE 8099
VOLUME ["/config", "/data", "/cache"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 CMD ["/usr/local/bin/reelmark", "-health"]
ENTRYPOINT ["/usr/local/bin/reelmark"]
