# workerkit + workerd, built from this repo (the build context is the repo root: workers/ in dply-base).
#   docker build -f selfhost/Dockerfile -t workerkit:local .
# workerd is the Apache-2.0 binary from npm's @cloudflare/workerd-linux-<arch>, fetched at build time
# (override WORKERD_VERSION to pin another release). It is not bundled in this repo.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/workerkit ./cmd/workerkit

FROM node:22-bookworm-slim AS workerd
ARG TARGETARCH
ARG WORKERD_VERSION=1.20261127.1
RUN set -e; case "$TARGETARCH" in amd64) p=workerd-linux-64 ;; arm64) p=workerd-linux-arm64 ;; *) echo "unsupported arch $TARGETARCH" >&2; exit 1 ;; esac; \
    mkdir /w && cd /w && npm pack "@cloudflare/$p@$WORKERD_VERSION" --silent >/dev/null && tar xzf cloudflare-*.tgz && \
    install -m 755 package/bin/workerd /workerd

# glibc base: workerd needs it, and it loads the system CA store at startup (exits without one).
FROM node:22-bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=workerd /workerd /usr/local/bin/workerd
COPY --from=build /out/workerkit /usr/local/bin/workerkit
# The app to serve: one project directory (wrangler.toml + its bundled main), baked into the image so it
# runs anywhere. --build-arg APP_DIR=path/in/build/context, or layer your own: FROM workerkit, COPY . /apps/<name>.
ARG APP_DIR=examples/actors-chat
COPY --from=build /src/${APP_DIR} /apps/app
RUN useradd --uid 10001 --no-create-home --shell /usr/sbin/nologin workerkit && mkdir /data && chown workerkit /data
USER 10001
ENV WORKERD_BIN=/usr/local/bin/workerd WORKERKIT_STATE=/data
VOLUME /data
EXPOSE 8787
ENTRYPOINT ["workerkit"]
CMD ["serve", "/apps", "--listen", "0.0.0.0:8787"]
