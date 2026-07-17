#!/usr/bin/env bash
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
test_root=$(mktemp -d "${TMPDIR:-/tmp}/platform-e2e-stack-test.XXXXXX")
test_root=$(CDPATH='' cd -- "${test_root}" && pwd)
calls_file="${test_root}/docker-calls"

cleanup() {
  rm -rf "${test_root}"
}
trap cleanup EXIT INT TERM

mkdir -p "${test_root}/bin" "${test_root}/frontend" "${test_root}/scripts"
cp "${script_dir}/e2e-stack.sh" "${test_root}/scripts/e2e-stack.sh"
touch "${test_root}/docker-compose.yml" "${test_root}/docker-compose.e2e.yml"

cat > "${test_root}/bin/docker" <<'EOF'
#!/bin/sh
set -eu
printf '%s\n' "$*" >> "${E2E_STACK_CALLS}"
EOF
chmod 0755 "${test_root}/bin/docker"

compose_prefix="compose --project-name go-learning-platform-e2e --file ${test_root}/docker-compose.yml --file ${test_root}/docker-compose.e2e.yml"

run_stack() {
  mode=$1
  skip_build=$2
  : > "${calls_file}"
  env \
    PATH="${test_root}/bin:${PATH}" \
    E2E_STACK_CALLS="${calls_file}" \
    E2E_SKIP_BUILD="${skip_build}" \
    "${test_root}/scripts/e2e-stack.sh" "${mode}"
}

assert_call() {
  expected=$1
  if ! grep -Fxq -- "${expected}" "${calls_file}"; then
    echo "missing docker call: ${expected}" >&2
    sed 's/^/actual: /' "${calls_file}" >&2
    exit 1
  fi
}

assert_no_call() {
  unexpected=$1
  if grep -Fxq -- "${unexpected}" "${calls_file}"; then
    echo "unexpected docker call: ${unexpected}" >&2
    exit 1
  fi
}

run_stack build ""
assert_call "${compose_prefix} build"

run_stack up "1"
assert_call "${compose_prefix} up --no-build"
assert_no_call "${compose_prefix} up --build"

run_stack up ""
assert_call "${compose_prefix} up --build"
assert_no_call "${compose_prefix} up --no-build"

echo "e2e stack lifecycle contract passed"
