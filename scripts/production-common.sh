#!/usr/bin/env bash

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  echo "production-common.sh must be sourced" >&2
  exit 2
fi

set -euo pipefail

repo_root=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
production_env_file=${PRODUCTION_ENV_FILE:-"${repo_root}/.env.production"}
production_project_name=${COMPOSE_PROJECT_NAME:-go-learning-platform-production}

load_production_env() {
  if [[ ! -r "${production_env_file}" ]]; then
    echo "production environment file is not readable: ${production_env_file}" >&2
    return 1
  fi

  local line key value
  while IFS= read -r line || [[ -n "${line}" ]]; do
    line=${line%$'\r'}
    [[ -z "${line}" || "${line}" == \#* ]] && continue
    if [[ "${line}" != *=* ]]; then
      echo "invalid environment line in ${production_env_file}: ${line}" >&2
      return 1
    fi
    key=${line%%=*}
    value=${line#*=}
    if [[ ! "${key}" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
      echo "invalid environment key in ${production_env_file}: ${key}" >&2
      return 1
    fi
    export "${key}=${value}"
  done < "${production_env_file}"
}

require_commands() {
  local command_name
  for command_name in "$@"; do
    if ! command -v "${command_name}" >/dev/null 2>&1; then
      echo "required command is missing: ${command_name}" >&2
      return 1
    fi
  done
}

require_variables() {
  local variable_name
  for variable_name in "$@"; do
    if [[ -z "${!variable_name:-}" ]]; then
      echo "required environment variable is missing: ${variable_name}" >&2
      return 1
    fi
  done
}

production_compose() {
  local args=(
    --project-name "${production_project_name}"
    --env-file "${production_env_file}"
    --file "${repo_root}/docker-compose.yml"
    --file "${repo_root}/docker-compose.production.yml"
  )
  if [[ -n "${PRODUCTION_COMPOSE_EXTRA_FILE:-}" ]]; then
    args+=(--file "${PRODUCTION_COMPOSE_EXTRA_FILE}")
  fi
  docker compose "${args[@]}" "$@"
}

sha256_file() {
  local file=$1
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${file}" | awk '{print $1}'
  else
    shasum -a 256 "${file}" | awk '{print $1}'
  fi
}

write_tree_checksums() {
  local root=$1 output=$2 relative file hash
  : > "${output}"
  while IFS= read -r relative; do
    file="${root}/${relative}"
    hash=$(sha256_file "${file}")
    printf '%s  %s\n' "${hash}" "${relative}" >> "${output}"
  done < <(
    cd "${root}"
    find platform.dump keycloak.dump objects -type f -print | LC_ALL=C sort
  )
}

verify_tree_checksums() {
  local root=$1 checksums=$2 expected relative actual
  while IFS=' ' read -r expected relative; do
    relative=${relative# }
    [[ -n "${expected}" && -n "${relative}" ]] || continue
    case "${relative}" in
      platform.dump|keycloak.dump|objects/*) ;;
      *)
        echo "unsafe backup checksum path: ${relative}" >&2
        return 1
        ;;
    esac
    case "${relative}" in
      /*|../*|*/../*|*/..)
        echo "unsafe backup checksum path: ${relative}" >&2
        return 1
        ;;
    esac
    if [[ ! -f "${root}/${relative}" ]]; then
      echo "backup file is missing: ${relative}" >&2
      return 1
    fi
    actual=$(sha256_file "${root}/${relative}")
    if [[ "${actual}" != "${expected}" ]]; then
      echo "backup checksum mismatch: ${relative}" >&2
      return 1
    fi
  done < "${checksums}"
}
