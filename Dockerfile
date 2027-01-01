# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
#
# Targets: controller, worker, agent, agent-postgres. `docker build --target <name> --build-arg VERSION=... .`

ARG NODE_VERSION=24
ARG GO_VERSION=1.27
ARG PNPM_VERSION=12.9.0
ARG RESTIC_VERSION=0.19.1
ARG RCLONE_VERSION=1.75.1
ARG POSTGRES_CLIENT=postgresql19-client
ARG POSTGRES_CLIENT_REPO=https://dl-cdn.alpinelinux.org/alpine/v3.25/main

FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-slim@sha256:57701ab7c5e907b8a28c043c4ae5dad66156fc2016bc05602f07d688cf2c0202 AS frontend
ARG PNPM_VERSION
ENV PNPM_HOME=/pnpm PATH=/pnpm:$PATH
RUN corepack enable && corepack prepare pnpm@${PNPM_VERSION} --activate
WORKDIR /src

COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY packages/frontend/package.json packages/frontend/
COPY packages/migration/package.json packages/migration/
COPY packages/openapi/package.json packages/openapi/
COPY packages/proto/gen/typescript/package.json packages/proto/gen/typescript/
RUN --mount=type=cache,id=pnpm,target=/pnpm/store \
    pnpm install --frozen-lockfile --filter frontend...

COPY packages/proto/gen/typescript packages/proto/gen/typescript
COPY packages/frontend packages/frontend
RUN pnpm --filter proto build && pnpm --filter frontend build

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}@sha256:4e7a11d248b16260caa034237b6215aeafa85cb8014fd8617b09f3456fd332ad AS go-src
WORKDIR /src
COPY go.work go.work.sum ./
RUN go work edit -dropuse=./tools -dropuse=./packages/e2e
COPY packages/pkg/go.mod packages/pkg/
COPY packages/controller/go.mod packages/controller/go.sum packages/controller/
COPY packages/agent/go.mod packages/agent/go.sum packages/agent/
COPY packages/worker/go.mod packages/worker/go.sum packages/worker/
COPY packages/backupctl/go.mod packages/backupctl/go.sum packages/backupctl/
COPY packages/proto/gen/go packages/proto/gen/go
RUN --mount=type=cache,target=/go/pkg/mod go mod download all
COPY packages/pkg packages/pkg
COPY packages/controller packages/controller
COPY packages/agent packages/agent
COPY packages/worker packages/worker
COPY packages/backupctl packages/backupctl

FROM go-src AS controller-build
ARG VERSION=dev
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
# The committed placeholder dist must not shadow the real build for go:embed.
RUN rm -rf packages/controller/internal/app/dist
COPY --from=frontend /src/packages/frontend/dist packages/controller/internal/app/dist
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath \
      -ldflags="-s -w -X backuperrr/controller/internal/buildinfo.Version=${VERSION}" \
      -o /out/controller ./packages/controller/cmd && \
    mkdir -p /out/data

FROM go-src AS go-build
ARG VERSION=dev
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/agent ./packages/agent/cmd && \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/worker ./packages/worker/cmd && \
    go build -trimpath -ldflags="-s -w" -o /out/backupctl ./packages/backupctl/cmd

FROM rclone/rclone:${RCLONE_VERSION}@sha256:45401ad7410db1d67ffdb58e19059ad20b0d8e0285a60e38bbec55cc1019c7a5 AS rclone
FROM restic/restic:${RESTIC_VERSION}@sha256:136600b6ff6843d61d355f7f71f460a166429f35de6fd11b568fece3c9a4d510 AS restic

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS controller
COPY --from=controller-build /out/controller /app/main
COPY --from=controller-build --chown=65532:65532 /out/data /data
ENV LISTEN_ADDR=0.0.0.0:8080 \
    APP_ENV=production \
    MIGRATE_ON_START=true \
    DATABASE_URL=file:/data/controller.db
EXPOSE 8080
VOLUME /data
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/app/main", "healthcheck"]
ENTRYPOINT ["/app/main"]
CMD ["serve"]

FROM restic AS worker
COPY --from=rclone /usr/local/bin/rclone /usr/local/bin/rclone
COPY --from=go-build /out/worker /usr/local/bin/backup-worker
COPY --from=go-build /out/backupctl /usr/local/bin/backupctl
RUN mkdir -p /state /gateway-auth && chown 1000:1000 /state /gateway-auth
USER 1000:1000
ENV WORKER_SCRATCH_DIR=/state/scratch \
    RESTIC_CACHE_DIR=/state/restic-cache
ENTRYPOINT ["/usr/local/bin/backup-worker"]
CMD ["run"]

FROM restic AS agent
COPY --from=rclone /usr/local/bin/rclone /usr/local/bin/rclone
COPY --from=go-build /out/agent /usr/local/bin/backup-agent
RUN mkdir -p /state /staging /restore && chown 1000:1000 /state /staging /restore && chmod 0700 /state
USER 1000:1000
VOLUME ["/state", "/staging"]
ENTRYPOINT ["/usr/local/bin/backup-agent"]
CMD ["run"]

# pg_dump refuses servers newer than itself, so this takes the newest client from the Alpine
# release that has it, which can be newer than the restic base image.
FROM agent AS agent-postgres
ARG POSTGRES_CLIENT
ARG POSTGRES_CLIENT_REPO
USER root
RUN apk add --no-cache --repository=${POSTGRES_CLIENT_REPO} ${POSTGRES_CLIENT}
USER 1000:1000
