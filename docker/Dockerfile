# Tools for building and testing OpenPST. Nothing needs to be installed on Windows.
FROM node:26-trixie-slim AS node
FROM oven/bun:1.4.5 AS bun
FROM golang:1.26.12-trixie

COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN ln -s bun /usr/local/bin/bunx \
    && apt-get update \
    && apt-get install -y --no-install-recommends nsis \
    && rm -rf /var/lib/apt/lists/* \
    && CGO_ENABLED=0 go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0

ARG LOCAL_UID=1000
ARG LOCAL_GID=1000
RUN groupadd --gid "${LOCAL_GID}" developer \
    && useradd --uid "${LOCAL_UID}" --gid "${LOCAL_GID}" --create-home developer \
    && install -d -o developer -g developer /home/developer/go /home/developer/go/pkg \
        /home/developer/go/pkg/mod /home/developer/.cache /home/developer/.cache/go-build \
        /home/developer/.cache/bun /work /work/frontend /work/frontend/node_modules

ENV GOPATH=/home/developer/go \
    GOCACHE=/home/developer/.cache/go-build \
    BUN_INSTALL_CACHE_DIR=/home/developer/.cache/bun \
    CGO_ENABLED=0
USER developer
WORKDIR /work
