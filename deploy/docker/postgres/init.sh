#!/bin/sh
# Runs once, when the Postgres data volume is first created. Passwords come from the environment.
set -e
for svc in event booking payment notification; do
	pw=$(printenv "$(echo "$svc" | tr a-z A-Z)_DB_PASSWORD")
	[ -n "$pw" ] || { echo "missing $(echo "$svc" | tr a-z A-Z)_DB_PASSWORD" >&2; exit 1; }
	psql -v ON_ERROR_STOP=1 -v svc="$svc" -v pw="$pw" -U "$POSTGRES_USER" -d "$POSTGRES_DB" <<'SQL'
CREATE ROLE :"svc" LOGIN PASSWORD :'pw';
CREATE SCHEMA :"svc" AUTHORIZATION :"svc";
SQL
done
