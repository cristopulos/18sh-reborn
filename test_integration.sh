#!/bin/bash

# Smoke test: starts the real server on a spare port with a temporary data
# directory, then checks the web pages and the WebSocket.
# Usage: ./test_integration.sh [port]

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PORT="${1:-9997}"
URL="http://localhost:$PORT"
WORK="$(mktemp -d)"
SERVER_PID=""

cleanup() {
    [ -z "$SERVER_PID" ] || kill "$SERVER_PID" 2>/dev/null || true
    rm -rf "$WORK"
}
trap cleanup EXIT

fail() {
    echo "✗ $1"
    [ ! -f "$WORK/server.log" ] || tail -20 "$WORK/server.log"
    exit 1
}

if curl -s -o /dev/null "$URL/"; then
    fail "Port $PORT is in use. Pass another one: ./test_integration.sh 9996"
fi

echo "Building..."
(cd "$ROOT/backend-go" && go build -o "$WORK/server" ./cmd/server)
if [ ! -f "$ROOT/frontend/build/index.html" ]; then
    (cd "$ROOT/frontend" && npm run build >/dev/null)
fi

mkdir "$WORK/data"
echo '{"gameName":"smoke","gameVariant":"1830","round":"SR","roundNumber":1}' > "$WORK/data/smoke.json"

cd "$WORK"
./server -p "$PORT" -data-dir "$WORK/data" -web "$ROOT/frontend/build" >"$WORK/server.log" 2>&1 &
SERVER_PID=$!
for _ in $(seq 50); do
    curl -s -o /dev/null "$URL/" && break
    kill -0 "$SERVER_PID" 2>/dev/null || fail "The server stopped"
    sleep 0.1
done

for path in "/" "/?game=smoke" "/map?game=smoke"; do
    page="$(curl -s "$URL$path")"
    grep -qi "<!doctype html>" <<<"$page" || fail "$path does not serve the web page"
    echo "✓ $path"
done

# The connection stays open, so curl always ends with a timeout here.
reply="$(curl -s -i -N -m 2 --http1.1 \
    -H "Connection: Upgrade" -H "Upgrade: websocket" \
    -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: MDEyMzQ1Njc4OWFiY2RlZg==" \
    "$URL/ws?game=smoke" | tr -d '\0' || true)"
grep -q "101 Switching Protocols" <<<"$reply" || fail "/ws does not accept WebSocket connections"
grep -q '"type":"state"' <<<"$reply" || fail "/ws did not send the game state"
grep -q '"gameName":"smoke"' <<<"$reply" || fail "/ws sent the wrong game"
echo "✓ /ws?game=smoke"

echo "All checks passed."
