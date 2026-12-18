# Test-only: drives the Vaultwarden web vault. Build context is the repo root, for the lockfile.
# The base tag must match the playwright version in package.json, which pins its browsers.
FROM mcr.microsoft.com/playwright:v1.66.0-noble
ARG PNPM_VERSION=12.9.0
RUN npm install -g pnpm@${PNPM_VERSION}
WORKDIR /src
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY packages/e2e/images/vaultwarden-client/package.json packages/e2e/images/vaultwarden-client/
RUN pnpm install --frozen-lockfile --prod --filter vaultwarden-client
COPY packages/e2e/images/vaultwarden-client/src packages/e2e/images/vaultwarden-client/src
RUN mkdir /out \
    && printf '#!/bin/sh\nexec node /src/packages/e2e/images/vaultwarden-client/src/main.ts "$@"\n' > /usr/local/bin/vaultwarden-client \
    && chmod +x /usr/local/bin/vaultwarden-client
ENTRYPOINT ["vaultwarden-client"]
