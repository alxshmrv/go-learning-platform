#!/usr/bin/env bash
set -euo pipefail

if [[ "${GITHUB_ACTIONS:-}" != "true" ||
      "${CI_RUNNER_ENVIRONMENT:-}" != "github-hosted" ||
      "${CI_EPHEMERAL_RUNNER:-}" != "1" ]]; then
  echo "refusing CI disk cleanup outside an explicitly marked ephemeral GitHub Actions runner" >&2
  exit 2
fi

required_free_gib=${CI_DOCKER_MIN_FREE_GIB:-25}
if ! [[ "${required_free_gib}" =~ ^[0-9]+$ ]] || (( required_free_gib < 1 )); then
  echo "CI_DOCKER_MIN_FREE_GIB must be a positive integer" >&2
  exit 2
fi

echo "disk before CI-only SDK cleanup"
df -h /

# GitHub's general-purpose Ubuntu image includes large SDKs that this Docker-only
# job never uses. The pinned Judge0 runtime is approximately 15 GiB before the
# rest of the disposable stack, so reclaim these paths only on the guarded
# ephemeral hosted runner.
sudo rm -rf -- \
  /opt/ghc \
  /usr/local/.ghcup \
  /usr/local/lib/android \
  /usr/local/share/boost \
  /usr/share/dotnet
docker system prune --all --force --volumes

available_kib=$(df --output=avail -k / | tail -n 1 | tr -d ' ')
required_kib=$((required_free_gib * 1024 * 1024))
if (( available_kib < required_kib )); then
  echo "CI Docker host has ${available_kib} KiB free; at least ${required_kib} KiB is required" >&2
  exit 1
fi

echo "disk after CI-only SDK cleanup"
df -h /
