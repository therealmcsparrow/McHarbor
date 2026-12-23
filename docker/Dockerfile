# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.

# Stage 1: the Go backend. Plugins are built and published separately.
ARG GO_BASE=golang:1.27.5-bookworm
FROM ${GO_BASE} AS backend
RUN apt-get update \
    && apt-get install -y --no-install-recommends git gcc libc6-dev \
    && apt-get clean && find /var/lib/apt/lists -mindepth 1 -delete
COPY src/backend /sdk/src/backend
RUN --mount=type=cache,target=/go/pkg/mod \
    cd /sdk/src/backend && go mod download
COPY src/plugins/ThemePacks/theme-pack-classic /sdk/src/plugins/ThemePacks/theme-pack-classic
COPY src/frontend/public/themes /sdk/src/frontend/public/themes
COPY src/plugins/theme-catalog /sdk/src/plugins/theme-catalog
# Plugins are no longer built here. They ship from the catalog at
# https://raw.githubusercontent.com/therealmcsparrow/McHarbor-Catalog/main/Plugins and are compiled by
# docker/Dockerfile.plugin-packager, which stages plugin source inside the
# host module tree. Because this stage now builds the host alone, with no
# go.work workspace, both sides resolve core/plugin through the same plain
# module graph and their per-package ABI hashes match - which is what
# plugin.Open checks. Reintroducing go.work here would break that.
#
# Only the theme pack is still packaged in-image: it ships no .so, so it is
# ABI-independent and costs a few KB.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd /sdk/src/backend && \
      CGO_ENABLED=1 go build -trimpath -ldflags=-w -o /mcharbor ./ && \
      mkdir -p /themes-catalog && \
      cp /sdk/src/plugins/theme-catalog/*.json /themes-catalog/ && \
      for plugin in theme-pack-classic; do \
        version=$(awk '/^version:[[:space:]]*/{print $2; exit}' /sdk/src/plugins/ThemePacks/$plugin/plugin.yaml | tr -d '"') && \
        rm -rf /tmp/theme-plugin-payload && \
        mkdir -p /tmp/theme-plugin-payload/themes && \
        cp /sdk/src/plugins/ThemePacks/$plugin/plugin.yaml /tmp/theme-plugin-payload/ && \
        cp /sdk/src/frontend/public/themes/*.css /tmp/theme-plugin-payload/themes/ && \
        tar -C /tmp/theme-plugin-payload -czf /themes-catalog/$plugin-$version.tar.gz .; \
      done && \
      ls -la /mcharbor

# Stage 2: React frontend
# Stage 1b: the remote agent, so McHarbor can serve the binary it was built
# with instead of whatever happens to be the latest GitHub release.
#
# The agent needs CGO against musl — libcontainer/nsenter carries a C
# constructor that runs before the Go runtime starts — which is why this is a
# separate stage from the pure-Go backend above rather than another line in it.
FROM golang:1.27.5-alpine AS agentbin
RUN apk add --no-cache gcc musl-dev libseccomp-dev libseccomp-static pkgconfig
WORKDIR /src/agent
COPY src/agent/ .
COPY src/cli /src/cli
COPY BUILD /BUILD
RUN MCHARBOR_BUILD="$(tr -d '[:space:]' < /BUILD)" && \
    go mod tidy && \
    CGO_ENABLED=1 \
    go build \
      -tags "seccomp urfave_cli_no_docs" \
      -ldflags "-s -w -extldflags=-static -X main.agentBuild=$MCHARBOR_BUILD" \
      -o /mcharbor-agent-linux-amd64 .

# An export-only stage holding nothing but the binary, so
# `--output type=local` writes one file. Exporting `agentbin` itself would
# try to recreate the whole Alpine filesystem, and its busybox symlinks need
# a privilege Windows does not grant an unelevated client.
FROM scratch AS agentexport
COPY --from=agentbin /mcharbor-agent-linux-amd64 /mcharbor-agent-linux-amd64

FROM --platform=$BUILDPLATFORM alpine:3.25 AS busybox-src
ARG BUSYBOX_VERSION=1.38.0
ARG BUSYBOX_SHA256=34f9ea6ff8636f2c9241153b9114eefa9e65674a45318ae1ef95bb5f31c53bb2
ARG BUSYBOX_PGP_FINGERPRINT=C9E9416F76E610DBD09D040F47B70C55ACC9965B
RUN apk add --no-cache curl gnupg bzip2
COPY signing/busybox-vda.linux.asc /tmp/busybox-signing.asc
RUN cd /tmp && \
    curl -fsSLo busybox.tar.bz2 "https://busybox.net/downloads/busybox-${BUSYBOX_VERSION}.tar.bz2" && \
    curl -fsSLo busybox.tar.bz2.sig "https://busybox.net/downloads/busybox-${BUSYBOX_VERSION}.tar.bz2.sig" && \
    echo "${BUSYBOX_SHA256}  busybox.tar.bz2" | sha256sum -c - && \
    export GNUPGHOME="$(mktemp -d)" && \
    gpg --batch --quiet --import /tmp/busybox-signing.asc && \
    gpg --batch --status-fd 1 --verify busybox.tar.bz2.sig busybox.tar.bz2 > verify.status && \
    grep -q "^\[GNUPG:\] VALIDSIG ${BUSYBOX_PGP_FINGERPRINT} " verify.status && \
    mkdir -p /src && tar -xjf busybox.tar.bz2 -C /src && \
    mv "/src/busybox-${BUSYBOX_VERSION}" /src/busybox && \
    rm -rf "$GNUPGHOME" busybox.tar.bz2 busybox.tar.bz2.sig verify.status

FROM --platform=linux/amd64 alpine:3.25 AS busybox-amd64
RUN apk add --no-cache build-base linux-headers perl
COPY --from=busybox-src /src/busybox /src/busybox
COPY docker/build-busybox.sh /usr/local/bin/build-busybox
ENV SOURCE_DATE_EPOCH=1778638914 KCONFIG_NOTIMESTAMP=1
RUN sh /usr/local/bin/build-busybox amd64

FROM --platform=linux/arm64 alpine:3.25 AS busybox-arm64
RUN apk add --no-cache build-base linux-headers perl
COPY --from=busybox-src /src/busybox /src/busybox
COPY docker/build-busybox.sh /usr/local/bin/build-busybox
ENV SOURCE_DATE_EPOCH=1778638914 KCONFIG_NOTIMESTAMP=1
RUN sh /usr/local/bin/build-busybox arm64

FROM scratch AS busyboxexport
COPY --from=busybox-amd64 /out/ /
COPY --from=busybox-arm64 /out/ /

FROM golang:1.27.5-bookworm AS cli
COPY src/cli /src/cli
COPY VERSION BUILD /src/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd /src/cli && \
      PKG=github.com/therealmcsparrow/mcharbor-cli/internal/cli && \
      CGO_ENABLED=0 GOWORK=off go build -trimpath \
        -ldflags "-s -w -X $PKG.Version=$(tr -d '[:space:]' < /src/VERSION) -X $PKG.Build=$(tr -d '[:space:]' < /src/BUILD)" \
        -o /mcharbor-cli .
COPY src/cli /repo/src/cli
COPY VERSION BUILD /repo/
COPY scripts/development/build-cli.sh /repo/scripts/development/build-cli.sh
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    apt-get update && apt-get install -y --no-install-recommends zip && rm -rf /var/lib/apt/lists/* && \
    bash /repo/scripts/development/build-cli.sh --out /cli-archives

FROM --platform=$BUILDPLATFORM node:26-bookworm-slim AS frontend
WORKDIR /app
COPY src/frontend/package.json src/frontend/package-lock.json* ./
# --legacy-peer-deps lets the ESLint plugins Oxlint loads as jsPlugins
# (i18next, better-tailwindcss) install without the eslint peer they
# declare; Oxlint runs them without ESLint.
RUN npm install --legacy-peer-deps
COPY src/frontend/ .
COPY nodes/ /nodes/
COPY widgets/ /widgets/
RUN mkdir -p /src && ln -s /app /src/frontend
# app.css declares `@source "../plugins/Plugins/*/frontend/src/**"`, which
# from /app/app.css resolves to /plugins/Plugins/... . Without this copy the
# glob matches nothing and Tailwind silently drops every utility used only
# by a plugin frontend (e.g. the reporting scorecard's fill-* bars). Plugin
# frontend node_modules is excluded by .dockerignore.
COPY src/plugins/Plugins/ /plugins/Plugins/
COPY scripts/sanity/missing-api/plugin-routes.mjs scripts/sanity/missing-api/plugin-routes.d.mts /scripts/sanity/missing-api/
RUN node --disable-optimizing-compilers ./node_modules/typescript/bin/tsc -b \
    && node --disable-optimizing-compilers ./node_modules/vite-plus/bin/vp build

FROM scratch AS payload
COPY --from=backend /mcharbor /mcharbor
COPY --from=backend /themes-catalog /themes-catalog
COPY --from=frontend /app/dist /static
COPY --from=agentbin /mcharbor-agent-linux-amd64 /agent-bin/mcharbor-agent-linux-amd64
COPY --from=busybox-amd64 /out/busybox-amd64 /debug/busybox-amd64
COPY --from=busybox-arm64 /out/busybox-arm64 /debug/busybox-arm64
COPY signing/plugin-signing.pub /trust/plugin-signing.pub
COPY VERSION /VERSION
COPY BUILD /BUILD

FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS scanners
ARG TARGETARCH
ARG TRIVY_VERSION=0.77.0
ARG TRIVY_SUM=h1:B3EW+sy125g++U1Qp6L4WUd1Yw4JKMM1KI7hQxH+oIA=
ARG GRYPE_VERSION=0.124.0
ARG GRYPE_SUM=h1:YhLWTy5qM3aFcgVmu7/80Wh84Z/aG9yjMRUvuow+L+E=
ARG SCANNER_XNET_VERSION=v0.65.0
ENV CGO_ENABLED=0 GOOS=linux GOFLAGS=-mod=mod GOTOOLCHAIN=local
RUN set -eu; \
    export GOARCH="${TARGETARCH:-amd64}"; \
    mkdir -p /out /licenses; \
    build() { \
      name="$1"; module="$2"; version="$3"; want="$4"; ldflags="$5"; \
      go mod download -json "$module@v$version" > /tmp/mod.json; \
      got="$(sed -n 's/.*"Sum": "\(.*\)".*/\1/p' /tmp/mod.json)"; \
      [ "$got" = "$want" ] || { echo "$name $version: checksum $got, want $want" >&2; exit 1; }; \
      cp -r "$(sed -n 's/.*"Dir": "\(.*\)".*/\1/p' /tmp/mod.json)" "/src-$name"; \
      chmod -R u+w "/src-$name"; \
      cd "/src-$name"; \
      go get "golang.org/x/net@$SCANNER_XNET_VERSION"; \
      go build -trimpath -ldflags "-s -w $ldflags" -o "/out/$name" "./cmd/$name"; \
      mkdir -p "/licenses/$name"; \
      cp LICENSE "/licenses/$name/LICENSE"; \
      printf '%s\n' "$name $version, built by McHarbor from the unmodified source of $module" \
        "with golang.org/x/net $SCANNER_XNET_VERSION in place of the version in its go.mod." > "/licenses/$name/BUILD-NOTE"; \
      cd /; \
    }; \
    build trivy github.com/aquasecurity/trivy "$TRIVY_VERSION" "$TRIVY_SUM" "-X github.com/aquasecurity/trivy/pkg/version/app.ver=$TRIVY_VERSION"; \
    build grype github.com/anchore/grype "$GRYPE_VERSION" "$GRYPE_SUM" "-X main.version=$GRYPE_VERSION"

FROM scratch AS scannersexport
COPY --from=scanners /out/ /bin/
COPY --from=scanners /licenses/ /licenses/

# Stage 3: Production
FROM debian:bookworm-slim AS production
ARG DOCKER_APT_KEY_FINGERPRINT=9DC858229FC7DD38854AE2D88D81803C0EBFCD88
RUN apt-get update \
    && apt-get upgrade -y --no-install-recommends \
    && apt-get install -y --no-install-recommends \
        tini sqlite3 curl bash ca-certificates tzdata gnupg \
    && install -m 0755 -d /etc/apt/keyrings \
    && curl -fsSL https://download.docker.com/linux/debian/gpg -o /etc/apt/keyrings/docker.asc \
    && actual="$(gpg --show-keys --with-colons /etc/apt/keyrings/docker.asc | awk -F: '/^fpr:/ {print $10; exit}')" \
    && [ "$actual" = "$DOCKER_APT_KEY_FINGERPRINT" ] \
    || { echo "Docker apt key fingerprint mismatch: got '$actual', want '$DOCKER_APT_KEY_FINGERPRINT'" >&2; exit 1; } \
    && chmod a+r /etc/apt/keyrings/docker.asc \
    && echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/debian bookworm stable" > /etc/apt/sources.list.d/docker.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends docker-ce-cli docker-compose-plugin docker-buildx-plugin \
    && apt-get clean && find /var/lib/apt/lists -mindepth 1 -delete

COPY --from=scanners /out/trivy /out/grype /usr/local/bin/

WORKDIR /app

COPY --from=backend /mcharbor ./mcharbor

# The public half of the plugin signing key, and the env var that makes
# the host read it. It lives here rather than under $DATA_DIR because
# $DATA_DIR is a volume: a key written there would be shadowed the first
# time the image ran against an existing one.
COPY signing/plugin-signing.pub /app/trust/plugin-signing.pub
ENV MCHARBOR_PLUGIN_TRUST_KEYS=/app/trust/plugin-signing.pub
COPY --from=backend /themes-catalog /mnt/themes-catalog
COPY --from=frontend /app/dist ./static
COPY VERSION ./VERSION
COPY BUILD demo_mod[e] ./
# Served by GET /api/agent/binary/{os}/{arch}, so a deploy or a self-update
# installs this build rather than a GitHub release that may not exist.
COPY --from=agentbin /mcharbor-agent-linux-amd64 ./agent-bin/mcharbor-agent-linux-amd64
COPY --from=busybox-amd64 /out/busybox-amd64 ./debug/busybox-amd64
COPY --from=busybox-arm64 /out/busybox-arm64 ./debug/busybox-arm64
COPY --from=cli /mcharbor-cli /usr/local/bin/mcharbor
COPY --from=cli /cli-archives ./cli-bin
COPY docker/docker-entrypoint.sh /docker-entrypoint.sh

RUN chmod +x /docker-entrypoint.sh && mkdir -p /app/data

ENV PORT=8705 GODEBUG=cpu.avx512f=off,cpu.avx512vl=off
LABEL com.mcharbor.role=app
EXPOSE 8705

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD curl -f -k https://localhost:8705/api/health || curl -f http://localhost:8705/api/health || exit 1

ENTRYPOINT ["tini", "--", "/docker-entrypoint.sh"]
CMD ["./mcharbor"]
