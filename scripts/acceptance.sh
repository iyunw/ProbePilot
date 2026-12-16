#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
docker compose -f deploy/acceptance/compose.yaml up -d --wait
export ACCEPTANCE_PG='postgres://postgres:test-only-password@127.0.0.1:15432/postgres?sslmode=disable'
export ACCEPTANCE_REDIS='redis://127.0.0.1:16379/0'
export ACCEPTANCE_MYSQL='monitor:test-only-password@tcp(127.0.0.1:13306)/probe?timeout=10s'
export ACCEPTANCE_CLICKHOUSE='http://monitor:test-only-password@127.0.0.1:18123/?database=probe'
export ACCEPTANCE_MONGODB='mongodb://monitor:test-only-password@127.0.0.1:17017/probe?authSource=admin&directConnection=true'
go test -buildvcs=false -run TestDatabaseServices -v .
echo "Fixtures remain running for inspection. Stop using docker compose -f deploy/acceptance/compose.yaml down"
