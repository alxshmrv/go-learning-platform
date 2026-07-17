#!/usr/bin/env bash
set -euo pipefail

script_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
test_root=$(mktemp -d "${TMPDIR:-/tmp}/platform-ci-disk-test.XXXXXX")
calls_file="${test_root}/calls"

cleanup() {
  rm -rf "${test_root}"
}
trap cleanup EXIT INT TERM

mkdir -p "${test_root}/bin"

cat > "${test_root}/bin/sudo" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'sudo %s\n' "$*" >> "${CI_DISK_CALLS}"
EOF

cat > "${test_root}/bin/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
printf 'docker %s\n' "$*" >> "${CI_DISK_CALLS}"
EOF

cat > "${test_root}/bin/df" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "--output=avail" ]]; then
  printf 'Avail\n%s\n' "${FAKE_AVAILABLE_KIB:-31457280}"
  exit 0
fi
printf 'Filesystem Size Used Avail Use%% Mounted on\n'
printf '/dev/fake 64G 20G 44G 32%% /\n'
EOF

chmod 0755 "${test_root}/bin/sudo" "${test_root}/bin/docker" "${test_root}/bin/df"

run_script() {
  : > "${calls_file}"
  set +e
  output=$(env \
    PATH="${test_root}/bin:${PATH}" \
    CI_DISK_CALLS="${calls_file}" \
    "$@" \
    "${script_dir}/prepare-ci-docker-host.sh" 2>&1)
  status=$?
  set -e
}

assert_status() {
  expected=$1
  if [[ "${status}" -ne "${expected}" ]]; then
    echo "expected exit ${expected}, got ${status}" >&2
    printf '%s\n' "${output}" >&2
    exit 1
  fi
}

assert_no_calls() {
  if [[ -s "${calls_file}" ]]; then
    echo "cleanup commands unexpectedly ran" >&2
    sed 's/^/actual: /' "${calls_file}" >&2
    exit 1
  fi
}

assert_call() {
  expected=$1
  if ! grep -Fxq -- "${expected}" "${calls_file}"; then
    echo "missing cleanup call: ${expected}" >&2
    sed 's/^/actual: /' "${calls_file}" >&2
    exit 1
  fi
}

run_script
assert_status 2
assert_no_calls

run_script GITHUB_ACTIONS=true CI_RUNNER_ENVIRONMENT=self-hosted CI_EPHEMERAL_RUNNER=1
assert_status 2
assert_no_calls

run_script GITHUB_ACTIONS=true CI_RUNNER_ENVIRONMENT=github-hosted CI_EPHEMERAL_RUNNER=1 CI_DOCKER_MIN_FREE_GIB=invalid
assert_status 2
assert_no_calls

run_script GITHUB_ACTIONS=true CI_RUNNER_ENVIRONMENT=github-hosted CI_EPHEMERAL_RUNNER=1
assert_status 0
assert_call "sudo rm -rf -- /opt/ghc /usr/local/.ghcup /usr/local/lib/android /usr/local/share/boost /usr/share/dotnet"
assert_call "docker system prune --all --force --volumes"

run_script GITHUB_ACTIONS=true CI_RUNNER_ENVIRONMENT=github-hosted CI_EPHEMERAL_RUNNER=1 FAKE_AVAILABLE_KIB=1048576
assert_status 1
assert_call "docker system prune --all --force --volumes"

echo "CI Docker host cleanup contract passed"
