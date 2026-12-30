#!/bin/sh
# Checks the local OpenSearch container (ticket 24). Needs `make up`.
cd "$(dirname "$0")/../.." || exit 1

url=${OPENSEARCH_URL:-http://localhost:9200}
json='Content-Type: application/json'
fails=0
ok() { echo "ok   $1"; }
fail() { echo "FAIL $1"; fails=$((fails + 1)); }
check() { # description, command...
	desc=$1
	shift
	if "$@" >/dev/null 2>&1; then ok "$desc"; else fail "$desc"; fi
}

cid=$(docker compose ps -q opensearch)
[ -n "$cid" ] || { echo "FAIL opensearch container not found, run make up"; exit 1; }

check "container is healthy" test "$(docker inspect -f '{{.State.Health.Status}}' "$cid")" = healthy
check "memory limit is set" test "$(docker inspect -f '{{.HostConfig.Memory}}' "$cid")" -gt 0
check "port 9200 is bound to loopback only" sh -c "docker inspect -f '{{json .NetworkSettings.Ports}}' $cid | grep -q '\"HostIp\":\"127.0.0.1\",\"HostPort\":\"9200\"'"
check "curl / returns OpenSearch cluster info" sh -c "curl -sf $url | grep -Eq '\"distribution\"[[:space:]]*:[[:space:]]*\"opensearch\"'"
check "cluster health is green or yellow" sh -c "curl -sf $url/_cluster/health | grep -Eq '\"status\":\"(green|yellow)\"'"

curl -s -X DELETE "$url/verify-tmp" >/dev/null
check "can index a document" curl -sf -X PUT "$url/verify-tmp/_doc/1?refresh=true" -H "$json" -d '{"name":"Coldplay"}'
check "can search it back" sh -c "curl -sf '$url/verify-tmp/_search?q=name:coldplay' | grep -q '\"value\":1'"
check "can delete the index" curl -sf -X DELETE "$url/verify-tmp"

[ "$fails" -eq 0 ] && echo "all checks passed" || { echo "$fails check(s) failed"; exit 1; }