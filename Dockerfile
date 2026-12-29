FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src
COPY frontend/package.json frontend/package-lock.json frontend/.npmrc ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY frontend ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS server
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./
ARG VERSION=local
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/ ./cmd/...

# Only for compose.demo.yaml
FROM gcr.io/distroless/static-debian12:nonroot AS fakespotify
COPY --from=server /out/fakespotify /fakespotify
ENTRYPOINT ["/fakespotify"]

FROM gcr.io/distroless/static-debian12:nonroot AS app
COPY --from=server /out/server /server
COPY --from=web /src/dist /web
ENV STATIC_DIR=/web
EXPOSE 8080
HEALTHCHECK --start-period=30s --interval=30s --timeout=5s CMD ["/server", "healthcheck"]
ENTRYPOINT ["/server"]
ARG VERSION=local
LABEL org.opencontainers.image.version=$VERSION
LABEL org.opencontainers.image.source=https://github.com/ThePeat94/tutti
