#!/bin/sh
set -eu

project_name="go-learning-platform-e2e"
repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)

compose() {
  docker compose \
    --project-name "$project_name" \
    --file "$repo_root/docker-compose.yml" \
    --file "$repo_root/docker-compose.e2e.yml" \
    "$@"
}

cleanup() {
  compose down --volumes --remove-orphans
}

finish() {
  status=$?
  trap - EXIT INT TERM
  mkdir -p "$repo_root/frontend/test-results"
  compose logs --no-color > "$repo_root/frontend/test-results/compose.log" 2>&1 || true
  cleanup
  exit "$status"
}

case "${1:-}" in
  build)
    compose build
    ;;
  up)
    cleanup
    trap finish EXIT INT TERM
    if [ "${E2E_SKIP_BUILD:-}" = "1" ]; then
      compose up --no-build
    else
      compose up --build
    fi
    ;;
  reset-content)
    compose run --rm --no-deps platform-minio-bootstrap \
      'mc alias set platform http://platform-minio:9000 "${MINIO_ROOT_USER}" "${MINIO_ROOT_PASSWORD}" >/dev/null && mc rm --recursive --force "platform/${S3_BUCKET:-platform-private}/lesson-images" >/dev/null && mc rm --recursive --force "platform/${S3_BUCKET:-platform-private}/project-snapshots" >/dev/null'
    compose run --rm --no-deps platform-content-seed
    ;;
  logs)
    compose logs --no-color
    ;;
  cleanup)
    cleanup
    ;;
  *)
    echo "usage: $0 {build|up|reset-content|logs|cleanup}" >&2
    exit 2
    ;;
esac
