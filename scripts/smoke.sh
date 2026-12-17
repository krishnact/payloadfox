#!/usr/bin/env bash
# End-to-end smoke test against a running PayloadFox stack.
# Usage: API=http://localhost:8080 WEB=http://localhost:3000 scripts/smoke.sh
# Requires: curl, jq. Exit 0 = everything green.
set -euo pipefail

API="${API:-http://localhost:8080}"
WEB="${WEB:-http://localhost:3000}"
JAR="$(mktemp)"
SUF="$(date +%s)$$"
PASS=0
fail() { echo "FAIL: $1"; exit 1; }
ok()   { echo "ok: $1"; PASS=$((PASS+1)); }

wait_up() {
  for i in $(seq 1 60); do
    if curl -fsS "$API/healthz" >/dev/null 2>&1; then return 0; fi
    sleep 2
  done
  fail "api not healthy at $API after 120s"
}
wait_up; ok "api up"

curl -fsS "$API/readyz" >/dev/null || fail "api not ready (db?)"
ok "readyz"

# the node server may still be booting; give it a moment like the api
for i in $(seq 1 30); do
  curl -fsS "$WEB/" >/dev/null 2>&1 && break
  sleep 2
done
curl -fsS "$WEB/" >/dev/null || fail "dashboard not serving at $WEB"
ok "dashboard http"

# signup bootstraps org + default project + production environment
SIGNUP=$(curl -fsS -c "$JAR" -X POST "$API/v1/auth/signup" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"Smoke User\",\"email\":\"smoke-$SUF@example.com\",\"password\":\"smoketest-pass-1\",\"org_name\":\"Smoke $SUF\"}")
ENV_ID=$(echo "$SIGNUP" | jq -er .environment_id)
ok "signup (env $ENV_ID)"

curl -fsS -b "$JAR" "$API/v1/auth/me" >/dev/null || fail "session cookie rejected"
ok "authenticated session"

SRC=$(curl -fsS -b "$JAR" -X POST "$API/v1/sources" \
  -H 'Content-Type: application/json' -H "X-PayloadFox-Environment: $ENV_ID" \
  -d "{\"name\":\"smoke-source\",\"source_type\":\"webhook\"}")
KEY=$(echo "$SRC" | jq -er .endpoint_key)
ok "source created ($KEY)"

EV=$(curl -fsS -X POST "$API/v1/sources/$KEY/events" \
  -H 'Content-Type: application/json' \
  -H 'X-PayloadFox-Event-Type: smoke.event' \
  -H "Idempotency-Key: smoke-$SUF" \
  -d '{"hello":"payloadfox"}')
EVENT_ID=$(echo "$EV" | jq -er .event_id)
[ "$(echo "$EV" | jq -r .status)" = "accepted" ] || fail "unexpected ingest status"
ok "event ingested ($EVENT_ID)"

DUP=$(curl -fsS -X POST "$API/v1/sources/$KEY/events" \
  -H 'Content-Type: application/json' \
  -H 'X-PayloadFox-Event-Type: smoke.event' \
  -H "Idempotency-Key: smoke-$SUF" \
  -d '{"hello":"payloadfox"}')
[ "$(echo "$DUP" | jq -er .event_id)" = "$EVENT_ID" ] || fail "idempotency replay returned a different event"
ok "idempotent duplicate"

sleep 2
curl -fsS -b "$JAR" "$API/v1/events" | grep -q "$EVENT_ID" || fail "event not listed"
ok "event visible in explorer"

# Full delivery pipeline: route source → redis destination, executed by the worker.
SRC_PUB=$(echo "$SRC" | jq -er .public_key)
DEST=$(curl -fsS -b "$JAR" -X POST "$API/v1/destinations" \
  -H 'Content-Type: application/json' -H "X-PayloadFox-Environment: $ENV_ID" \
  -d "{\"name\":\"smoke-redis\",\"destination_type\":\"redis\",\"target_config\":{\"addr\":\"redis:6379\",\"stream\":\"pf-smoke\"}}")
DPUB=$(echo "$DEST" | jq -er .public_key)
ROUTE=$(curl -fsS -b "$JAR" -X POST "$API/v1/routes" \
  -H 'Content-Type: application/json' -H "X-PayloadFox-Environment: $ENV_ID" \
  -d "{\"name\":\"smoke-route\",\"source\":\"$SRC_PUB\",\"destinations\":[\"$DPUB\"],\"destination_mode\":\"parallel\"}")
[ -n "$(echo "$ROUTE" | jq -er .id)" ] || fail "route creation failed"
ok "destination + route created"

EV2=$(curl -fsS -X POST "$API/v1/sources/$KEY/events" \
  -H 'Content-Type: application/json' -H "Idempotency-Key: delivery-$SUF" -d '{"deliver":"me"}')
EVID2=$(echo "$EV2" | jq -er .event_id)
STATUS=""
for i in $(seq 1 20); do
  sleep 2
  STATUS=$(curl -fsS -b "$JAR" "$API/v1/events/$EVID2/deliveries" | jq -r '.data[0].status // empty')
  [ "$STATUS" = "succeeded" ] && break
done
[ "$STATUS" = "succeeded" ] || fail "delivery did not succeed (status: ${STATUS:-none})"
ok "event routed and delivered (outbox → worker → redis connector)"

# unlimited by default: 60 events must not trip any quota on the OSS edition
for i in $(seq 1 60); do
  curl -fsS -o /dev/null -X POST "$API/v1/sources/$KEY/events" \
    -H 'Content-Type: application/json' \
    -H "Idempotency-Key: burst-$SUF-$i" -d '{"i":'"$i"'}'
done
ok "60-event burst without 429 (no quotas in oss edition)"

KEYRESP=$(curl -fsS -b "$JAR" -X POST "$API/v1/api-keys" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"smoke-key\",\"scopes\":[\"events:read\"]}")
SECRET=$(echo "$KEYRESP" | jq -er .secret)
curl -fsS -H "Authorization: Bearer $SECRET" "$API/v1/events" >/dev/null || fail "bearer key rejected"
ok "api key bearer auth"

SUB=$(curl -fsS -b "$JAR" "$API/v1/billing/subscription")
[ "$(echo "$SUB" | jq -r .quota_events_per_month)" = "null" ] || fail "oss edition must report no quota"
ok "billing: unlimited in oss edition"

echo "PASS — smoke test green ($PASS checks)"
