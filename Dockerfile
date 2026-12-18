# syntax=docker/dockerfile:1
#
# spotui in a container.
#
# Soloist binaries may not be redistributed, so this image does NOT contain
# Soloist. Either mount a Linux Soloist build at /opt/soloist/soloist, or
# attach to a Soloist running on the host (`--attach host:port`), or try the
# offline demo (`--demo`).
#
#   docker build -t spotui .
#   docker run --rm -it spotui --demo
#
#   docker run --rm -it --network host \
#     -e SOLOIST_API_KEY \
#     -v "$PWD/soloist:/opt/soloist/soloist:ro" \
#     -v spotui-config:/config -v spotui-data:/data \
#     -v "$XDG_RUNTIME_DIR/pulse/native:/run/pulse/native" \
#     -e PULSE_SERVER=unix:/run/pulse/native \
#     spotui
#
# --network host is needed for Spotify Connect discovery (pairing from the
# Spotify app) and for the `spotui login` callback on 127.0.0.1:8898.

ARG GO_VERSION=1.24

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH
ARG TARGETVARIANT
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}" \
      -o /out/spotui ./cmd/spotui

FROM debian:bookworm-slim
# Soloist plays through PipeWire or PulseAudio; ship the client libraries so
# a mounted Soloist build can reach the host's sound server.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tzdata libpulse0 libpipewire-0.3-0 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --create-home --uid 1000 spotui \
 && mkdir -p /config /data /cache /opt/soloist \
 && chown spotui:spotui /config /data /cache
COPY --from=build /out/spotui /usr/local/bin/spotui
ENV XDG_CONFIG_HOME=/config \
    XDG_DATA_HOME=/data \
    XDG_CACHE_HOME=/cache \
    PATH=/opt/soloist:$PATH \
    TERM=xterm-256color \
    COLORTERM=truecolor
USER spotui
WORKDIR /home/spotui
VOLUME ["/config", "/data", "/cache"]
LABEL org.opencontainers.image.title="spotui" \
      org.opencontainers.image.description="A Spotify TUI powered by Spotify Soloist" \
      org.opencontainers.image.source="https://github.com/anlakii/spotui" \
      org.opencontainers.image.licenses="MIT"
ENTRYPOINT ["spotui"]
