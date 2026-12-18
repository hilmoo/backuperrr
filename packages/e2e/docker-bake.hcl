# Run from the repo root: docker buildx bake -f packages/e2e/docker-bake.hcl --load
variable "E2E_IMAGE_TAG" {
  default = "e2e"
}

group "default" {
  targets = ["controller", "worker", "agent", "agent-postgres", "sqlite-writer", "vaultwarden-client"]
}

target "_repo" {
  context    = "."
  dockerfile = "Dockerfile"
}

target "controller" {
  inherits = ["_repo"]
  target   = "controller"
  tags     = ["backuperrr-controller:${E2E_IMAGE_TAG}"]
}

target "worker" {
  inherits = ["_repo"]
  target   = "worker"
  tags     = ["backuperrr-worker:${E2E_IMAGE_TAG}"]
}

target "agent" {
  inherits = ["_repo"]
  target   = "agent"
  tags     = ["backuperrr-agent:${E2E_IMAGE_TAG}"]
}

target "agent-postgres" {
  inherits = ["_repo"]
  target   = "agent-postgres"
  tags     = ["backuperrr-agent-postgres:${E2E_IMAGE_TAG}"]
}

target "sqlite-writer" {
  context = "packages/e2e/images/sqlite-writer"
  tags    = ["backuperrr-sqlite-writer:${E2E_IMAGE_TAG}"]
}

target "vaultwarden-client" {
  context    = "."
  dockerfile = "packages/e2e/images/vaultwarden-client/Dockerfile"
  tags       = ["backuperrr-vaultwarden-client:${E2E_IMAGE_TAG}"]
}
