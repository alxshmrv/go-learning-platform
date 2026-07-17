#!/bin/sh
set -eu

case "${S3_BUCKET}" in
  [a-z0-9][a-z0-9.-]*[a-z0-9]) ;;
  *)
    echo "S3_BUCKET must be a lowercase DNS-style bucket name" >&2
    exit 1
    ;;
esac

if [ "${S3_ACCESS_KEY}" = "${MINIO_ROOT_USER}" ]; then
  echo "S3_ACCESS_KEY must not reuse MINIO_ROOT_USER" >&2
  exit 1
fi
if [ "${S3_SECRET_KEY}" = "${MINIO_ROOT_PASSWORD}" ]; then
  echo "S3_SECRET_KEY must not reuse MINIO_ROOT_PASSWORD" >&2
  exit 1
fi

mc alias set platform http://platform-minio:9000 "${MINIO_ROOT_USER}" "${MINIO_ROOT_PASSWORD}"
mc mb --ignore-existing "platform/${S3_BUCKET}"
mc anonymous set none "platform/${S3_BUCKET}"

while IFS= read -r line || [ -n "${line}" ]; do
  prefix=${line%%__S3_BUCKET__*}
  if [ "${prefix}" != "${line}" ]; then
    suffix=${line#*__S3_BUCKET__}
    printf '%s%s%s\n' "${prefix}" "${S3_BUCKET}" "${suffix}"
  else
    printf '%s\n' "${line}"
  fi
done < /bootstrap/app-policy.json > /tmp/platform-app-policy.json
mc admin policy create platform platform-app /tmp/platform-app-policy.json
mc admin user add platform "${S3_ACCESS_KEY}" "${S3_SECRET_KEY}"
mc admin policy attach platform platform-app --user "${S3_ACCESS_KEY}"

mc ready platform
