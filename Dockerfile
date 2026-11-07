# syntax=docker/dockerfile:1

# ---- Interface ----
FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- Binaire ----
FROM golang:1.27-alpine AS bin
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
# Dossiers des volumes, créés ici car l'image finale n'a pas de shell.
RUN mkdir -p /out/data /out/downloads

# ---- Image finale : binaire seul, utilisateur non root (uid 65532) ----
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=bin /out/fret /fret
COPY --from=bin --chown=65532:65532 /out/data /data
COPY --from=bin --chown=65532:65532 /out/downloads /downloads

ENV FRET_ADDR=:8080 \
    FRET_COLLECTE_ADDR=:9666 \
    FRET_DATA_DIR=/data \
    FRET_DOWNLOAD_DIR=/downloads

EXPOSE 8080 9666
VOLUME ["/data", "/downloads"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s CMD ["/fret", "healthcheck"]
ENTRYPOINT ["/fret"]
CMD ["serve"]
