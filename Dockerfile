# syntax=docker/dockerfile:1

# ---- Interface ----
# The interface and the compilation run on the build platform (fast), Go cross-compiles for the target.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/.npmrc ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build

# ---- Binary ----
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS bin
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/build web/build
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/fret ./cmd/fret
# Volume folders, created here because the final image has no shell.
RUN mkdir -p /out/data /out/downloads

# ---- Final image: binary only, non-root user (uid 65532) ----
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=bin /out/fret /fret
COPY --from=bin --chown=65532:65532 /out/data /data
COPY --from=bin --chown=65532:65532 /out/downloads /downloads

ENV FRET_ADDR=:8080 \
    FRET_COLLECT_ADDR=:9666 \
    FRET_DATA_DIR=/data \
    FRET_DOWNLOAD_DIR=/downloads

EXPOSE 8080 9666
VOLUME ["/data", "/downloads"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/fret", "healthcheck"]
ENTRYPOINT ["/fret"]
CMD ["serve"]
