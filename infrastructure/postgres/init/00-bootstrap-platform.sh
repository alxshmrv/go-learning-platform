#!/usr/bin/env bash
set -euo pipefail

bootstrap_user="platform_bootstrap"
bootstrap_database="postgres"

psql_args=(--set=ON_ERROR_STOP=1)
if [[ -n "${PGHOST:-}" ]]; then
  psql_args+=(--host "${PGHOST}")
fi

can_connect() {
  local user="$1"
  local password="$2"
  local database="$3"

  PGPASSWORD="${password}" psql "${psql_args[@]}" \
    --username "${user}" \
    --dbname "${database}" \
    --tuples-only \
    --command "SELECT 1" >/dev/null 2>&1
}

if ! can_connect "${bootstrap_user}" "${POSTGRES_BOOTSTRAP_PASSWORD}" "${bootstrap_database}"; then
  if [[ -z "${LEGACY_PLATFORM_PASSWORD:-}" ]] || ! can_connect platform "${LEGACY_PLATFORM_PASSWORD}" platform; then
    echo "cannot connect with the bootstrap role or the legacy platform role" >&2
    exit 1
  fi

  PGPASSWORD="${LEGACY_PLATFORM_PASSWORD}" psql "${psql_args[@]}" \
    --username platform \
    --dbname platform \
    --set=bootstrap_password="${POSTGRES_BOOTSTRAP_PASSWORD}" <<'SQL'
SELECT format(
    'CREATE ROLE platform_bootstrap WITH LOGIN SUPERUSER CREATEDB CREATEROLE PASSWORD %L',
    :'bootstrap_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'platform_bootstrap')
\gexec
SQL
fi

PGPASSWORD="${POSTGRES_BOOTSTRAP_PASSWORD}" psql "${psql_args[@]}" \
  --username "${bootstrap_user}" \
  --dbname "${bootstrap_database}" \
  --set=bootstrap_password="${POSTGRES_BOOTSTRAP_PASSWORD}" \
  --set=migrator_password="${POSTGRES_MIGRATOR_PASSWORD}" \
  --set=app_password="${POSTGRES_APP_PASSWORD}" \
  --set=keycloak_password="${KEYCLOAK_DB_PASSWORD}" <<'SQL'
SELECT format(
    'CREATE ROLE platform_migrator WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L',
    :'migrator_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'platform_migrator')
\gexec

SELECT format(
    'CREATE ROLE platform_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L',
    :'app_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'platform_app')
\gexec

SELECT format(
    'CREATE ROLE keycloak WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L',
    :'keycloak_password'
)
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'keycloak')
\gexec

SELECT format('ALTER ROLE platform_bootstrap WITH LOGIN SUPERUSER CREATEDB CREATEROLE PASSWORD %L', :'bootstrap_password')
\gexec
SELECT format('ALTER ROLE platform_migrator WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L', :'migrator_password')
\gexec
SELECT format('ALTER ROLE platform_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L', :'app_password')
\gexec
SELECT format('ALTER ROLE keycloak WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L', :'keycloak_password')
\gexec

SELECT 'CREATE DATABASE platform OWNER platform_migrator'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'platform')
\gexec
SELECT 'CREATE DATABASE keycloak OWNER keycloak'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'keycloak')
\gexec

ALTER DATABASE postgres OWNER TO platform_bootstrap;
ALTER DATABASE template0 OWNER TO platform_bootstrap;
ALTER DATABASE template1 OWNER TO platform_bootstrap;
ALTER DATABASE platform OWNER TO platform_migrator;
ALTER DATABASE keycloak OWNER TO keycloak;

REVOKE ALL ON DATABASE postgres FROM PUBLIC;
REVOKE ALL ON DATABASE template1 FROM PUBLIC;
REVOKE ALL ON DATABASE platform FROM PUBLIC;
REVOKE ALL ON DATABASE keycloak FROM PUBLIC;
GRANT CONNECT ON DATABASE postgres TO platform_bootstrap;
GRANT CONNECT ON DATABASE platform TO platform_bootstrap, platform_migrator, platform_app;
GRANT CONNECT ON DATABASE keycloak TO platform_bootstrap, keycloak;
SQL

PGPASSWORD="${POSTGRES_BOOTSTRAP_PASSWORD}" psql "${psql_args[@]}" \
  --username "${bootstrap_user}" \
  --dbname platform <<'SQL'
SELECT format(
    'ALTER %s %I.%I OWNER TO platform_migrator',
    CASE class.relkind
        WHEN 'r' THEN 'TABLE'
        WHEN 'p' THEN 'TABLE'
        WHEN 'S' THEN 'SEQUENCE'
        WHEN 'v' THEN 'VIEW'
        WHEN 'm' THEN 'MATERIALIZED VIEW'
        WHEN 'f' THEN 'FOREIGN TABLE'
    END,
    namespace.nspname,
    class.relname
)
FROM pg_class AS class
JOIN pg_namespace AS namespace ON namespace.oid = class.relnamespace
JOIN pg_roles AS owner ON owner.oid = class.relowner
WHERE owner.rolname = 'platform'
  AND namespace.nspname NOT IN ('pg_catalog', 'information_schema')
  AND class.relkind IN ('r', 'p', 'S', 'v', 'm', 'f')
  AND NOT (
      class.relkind = 'S'
      AND EXISTS (
          SELECT 1
          FROM pg_depend AS dependency
          WHERE dependency.classid = 'pg_class'::regclass
            AND dependency.objid = class.oid
            AND dependency.deptype IN ('a', 'i')
      )
  )
\gexec

ALTER SCHEMA public OWNER TO platform_migrator;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE, CREATE ON SCHEMA public TO platform_migrator;
GRANT USAGE ON SCHEMA public TO platform_app;

SELECT 'GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE user_profiles TO platform_app'
WHERE to_regclass('public.user_profiles') IS NOT NULL
\gexec
SQL

PGPASSWORD="${POSTGRES_BOOTSTRAP_PASSWORD}" psql "${psql_args[@]}" \
  --username "${bootstrap_user}" \
  --dbname "${bootstrap_database}" <<'SQL'
SELECT 'ALTER ROLE platform WITH NOLOGIN PASSWORD NULL'
WHERE EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'platform')
\gexec
SQL
