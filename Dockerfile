# ============================================================
# GuliangIAM Multi-Stage Dockerfile
#
# Stages:
#   frontend-builder — Vite build (Node 24 + pnpm 12)
#   backend-builder  — Go static binaries (server + migrate + all cmd/*)
#   production       — minimal runtime (alpine 3.22 + tini + ca-certificates + bash)
#   debug            — Debian all-in-one for incident triage (bash + lsof + postgresql-client)
#
# Image hardening (production stage):
#   * tini as PID 1 for proper signal handling / zombie reaping
#   * Non-root runtime user (uid 1000, no sudo)
#   * Single RUN layer for apk installs + user creation
#   * read_only rootfs in compose production profile (tmpfs for /tmp)
#
# One-click flow (docker compose --profile dev up -d):
#   1. PostgreSQL starts and passes healthcheck
#   2. app entrypoint waits for DB, runs /app/migrate up [--seed] when enabled
#   3. Then execs /app/server
#   4. Service ready on :8000
#
# Manual migration (production) — bypass the shell entrypoint and invoke the
# migrate binary directly. The binary CLI is `up [--seed]` (never `migrate up`):
#   docker compose run --rm --no-deps --entrypoint /app/migrate app up --seed
# The entrypoint also accepts the compatibility form `app migrate up ...` and
# peels the leading word via shift, but the direct --entrypoint form is the
# recommended deterministic path (no DB-wait / auto-migrate side effects).
# ============================================================

# ---------- Stage 1: Build Frontend ----------
FROM --platform=$BUILDPLATFORM node:24-alpine AS frontend-builder
WORKDIR /web

# Pin pnpm version for reproducible builds
RUN corepack enable && corepack prepare pnpm@12.18.0 --activate

# Dependency manifests first for maximum layer cache hit
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

# Source code
COPY web/ ./
RUN NODE_OPTIONS="--max-old-space-size=4096" pnpm run build

# ---------- Stage 2: Build Backend ----------
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS backend-builder
WORKDIR /src

# Go module caching
COPY go.mod go.sum ./
RUN go mod download

# Source
COPY . .

# Frontend dist is consumed at build time by the Go embed directive
COPY --from=frontend-builder /web/dist ./web/dist

# Build info baked into the binary via LDFLAGS
ARG TARGETARCH=amd64
ARG TARGETOS=linux
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
ARG LDFLAGS="-trimpath -s -w \
  -X main.Version=${VERSION} \
  -X main.Commit=${COMMIT} \
  -X main.BuildTime=${BUILD_TIME} \
  -X main.BuildArch=${TARGETARCH} \
  -X main.BuildOS=${TARGETOS}"

# Build all Go binaries (static, CGO disabled)
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="${LDFLAGS}" -o bin/server ./ && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="${LDFLAGS}" -o bin/migrate ./cmd/migrate

# ---------- Stage 3: Production Runtime ----------
FROM alpine:3.22 AS production
LABEL org.opencontainers.image.title="GuliangIAM" \
      org.opencontainers.image.description="Unified multi-tenant Identity & Access Management" \
      org.opencontainers.image.source="https://github.com/guliangiam/guliangiam" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.vendor="GuliangTech"

# Runtime dependencies — single RUN layer keeps image small
# bash: entrypoint script; tini: PID 1; ca-certificates: TLS; tzdata: TZ; curl: healthcheck
RUN apk add --no-cache bash tini ca-certificates tzdata curl \
    && update-ca-certificates \
    && adduser -D -u 1000 -h /app -s /sbin/nologin guliangiam \
    && mkdir -p /app/logs /app/conf /app/uploads \
    && chown -R guliangiam:guliangiam /app \
    && rm -rf /tmp/* /var/cache/apk/*

WORKDIR /app
USER guliangiam

# Copy binaries
COPY --from=backend-builder --chown=guliangiam:guliangiam /src/bin/server /app/server
COPY --from=backend-builder --chown=guliangiam:guliangiam /src/bin/migrate /app/migrate

# Copy entrypoint script
COPY --chown=guliangiam:guliangiam docker-entrypoint.sh /app/entrypoint.sh

# Make binaries and entrypoint executable
USER root
RUN chmod +x /app/server /app/migrate /app/entrypoint.sh
USER guliangiam

EXPOSE 8000

# tini as PID 1 — forwards SIGTERM/SIGINT and reaps zombies
ENTRYPOINT ["/sbin/tini", "--", "/app/entrypoint.sh"]
HEALTHCHECK --interval=20s --timeout=3s --start-period=20s --start-interval=5s --retries=3 \
    CMD curl -fsSL http://127.0.0.1:8000/healthz || exit 1

# ---------- Stage 4: Debug (all-in-one, Debian) ----------
FROM debian:12-slim AS debug
LABEL org.opencontainers.image.title="GuliangIAM (debug)" \
      org.opencontainers.image.description="Debian-based image for incident triage" \
      org.opencontainers.image.source="https://github.com/guliangiam/guliangiam"

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tini lsof procps postgresql-client redis-tools netcat-openbsd \
    && update-ca-certificates \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && adduser --disabled-password --gecos "" guliangiam -u 1000 \
    && mkdir -p /app/logs /app/conf /app/uploads \
    && chown -R guliangiam:guliangiam /app

WORKDIR /app
USER guliangiam

COPY --from=backend-builder --chown=1000:1000 /src/bin/server /app/server
COPY --from=backend-builder --chown=1000:1000 /src/bin/migrate /app/migrate
COPY --chown=1000:1000 docker-entrypoint.sh /app/entrypoint.sh

EXPOSE 8000
ENTRYPOINT ["/usr/bin/tini", "--", "/app/entrypoint.sh"]
HEALTHCHECK --interval=20s --timeout=3s --start-period=20s --start-interval=5s --retries=3 \
    CMD curl -fsSL http://127.0.0.1:8000/healthz || exit 1
