FROM --platform=$BUILDPLATFORM node:26-slim AS web
WORKDIR /src
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN npm install --global "$(node -p 'require("./package.json").packageManager')"
COPY apps/web/package.json apps/web/
RUN pnpm install --frozen-lockfile
COPY apps/web apps/web
RUN pnpm --filter web exec vite build

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS go-build
ARG VERSION=dev
ARG RELEASE_PUBKEY=""
ARG RELEASE_MLDSA_PUBKEY=""
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum apps/api/
RUN cd apps/api && go mod download
COPY apps/api apps/api
COPY --from=web /src/apps/api/internal/webui/dist apps/api/internal/webui/dist
RUN cd apps/api && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags "-s -w -X github.com/hrayki/arza/apps/api/internal/httpapi.Version=${VERSION}" -o /out/arza ./cmd/arza
RUN cd apps/api && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags "-s -w -X main.ReleasePublicKeyBase64=${RELEASE_PUBKEY} -X main.ReleaseMLDSAPublicKeyBase64=${RELEASE_MLDSA_PUBKEY}" -o /out/arza-launcher ./cmd/arza-launcher

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates ffmpeg poppler-utils libheif-examples tzdata \
    && rm -rf /var/lib/apt/lists/*
COPY --from=go-build /out/arza /usr/local/bin/arza
COPY --from=go-build /out/arza-launcher /usr/local/bin/arza-launcher
ENV ARZA_ADDR=0.0.0.0:8080 ARZA_DATA_DIR=/data
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/arza-launcher"]
CMD ["serve"]
