#!/usr/bin/env bash

# 18sh-reborn dev environment — headless backend + frontend on one machine.
#
# Usage:
#   ./dev-setup.sh              build/install if needed, start both servers,
#                               health-check them, keep running (Ctrl+C stops)
#   ./dev-setup.sh --stop       stop both servers
#   ./dev-setup.sh --status     show whether the ports are in use
#
# Backend:  ws://localhost:8080/ws?game=<name>   (logs: logs/backend.log)
# Frontend: http://localhost:5173/?game=<name>&port=8080  (logs: logs/frontend.log)
#
# After both are up, run ./sample-scenario.sh to load a playable demo game.

set -u

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$SCRIPT_DIR/backend-go"
FRONTEND_DIR="$SCRIPT_DIR/frontend"
LOG_DIR="$SCRIPT_DIR/logs"

WS_PORT=8080
FE_PORT=5173

WS_LOG="$LOG_DIR/backend.log"
FE_LOG="$LOG_DIR/frontend.log"

WS_PID=""
FE_PID=""

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; CYAN='\033[0;36m'; NC='\033[0m'
log_info()  { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

kill_port() {
    local port=$1 label=$2
    local pids
    pids=$(lsof -ti :"$port" 2>/dev/null || true)
    if [ -n "$pids" ]; then
        log_warn "Port $port in use ($label). Stopping PID(s): $pids"
        kill $pids 2>/dev/null || true
        sleep 1
        # Escalate only if something survived the polite kill.
        pids=$(lsof -ti :"$port" 2>/dev/null || true)
        [ -n "$pids" ] && kill -9 $pids 2>/dev/null || true
    fi
}

wait_for_port() {
    local port=$1 label=$2 timeout=${3:-30}
    local count=0
    while [ "$count" -lt "$timeout" ]; do
        if curl -s -o /dev/null "http://localhost:$port/" 2>/dev/null; then
            return 0
        fi
        sleep 1
        count=$((count + 1))
        printf '.'
    done
    echo ""
    return 1
}

status() {
    local ws fe
    ws=$(lsof -ti :"$WS_PORT" 2>/dev/null || true)
    fe=$(lsof -ti :"$FE_PORT" 2>/dev/null || true)
    if [ -n "$ws" ]; then echo -e "Backend  (:$WS_PORT): ${GREEN}RUNNING${NC} (PID $ws)"; else echo -e "Backend  (:$WS_PORT): ${RED}stopped${NC}"; fi
    if [ -n "$fe" ]; then echo -e "Frontend (:$FE_PORT): ${GREEN}RUNNING${NC} (PID $fe)"; else echo -e "Frontend (:$FE_PORT): ${RED}stopped${NC}"; fi
}

stop() {
    log_info "Stopping backend and frontend..."
    kill_port "$WS_PORT" "backend"
    kill_port "$FE_PORT" "frontend"
    log_info "Done."
}

cleanup() {
    if [ -n "$WS_PID" ] || [ -n "$FE_PID" ]; then
        echo ""
        log_info "Shutting down (Ctrl+C)..."
        [ -n "$FE_PID" ] && kill "$FE_PID" 2>/dev/null || true
        [ -n "$WS_PID" ] && kill "$WS_PID" 2>/dev/null || true
        wait "$FE_PID" 2>/dev/null; wait "$WS_PID" 2>/dev/null
        log_info "All services stopped."
    fi
    exit 0
}

start() {
    mkdir -p "$LOG_DIR"

    [ -d "$BACKEND_DIR" ]  || { log_error "Backend dir not found:  $BACKEND_DIR";  exit 1; }
    [ -d "$FRONTEND_DIR" ] || { log_error "Frontend dir not found: $FRONTEND_DIR"; exit 1; }

    # --- Build backend ---
    log_info "Building Go backend (wsserver)..."
    if ! (cd "$BACKEND_DIR" && go build -o bin/wsserver cmd/server/main.go); then
        log_error "Backend build failed"
        exit 1
    fi

    # --- Frontend dependencies ---
    if [ ! -d "$FRONTEND_DIR/node_modules" ]; then
        log_warn "node_modules missing — installing frontend dependencies (this can take a while)..."
        (cd "$FRONTEND_DIR" && npm install) || { log_error "npm install failed"; exit 1; }
    fi

    # --- Free the ports ---
    kill_port "$WS_PORT" "backend"
    kill_port "$FE_PORT" "frontend"

    # --- Start backend (headless WebSocket server) ---
    log_info "Starting backend on :$WS_PORT (log: $WS_LOG)..."
    (cd "$BACKEND_DIR" && ./bin/wsserver -p "$WS_PORT" -data-dir ./data) > "$WS_LOG" 2>&1 &
    WS_PID=$!

    if ! wait_for_port "$WS_PORT" "backend"; then
        log_error "Backend failed to start — last log lines:"
        tail -n 20 "$WS_LOG"
        exit 1
    fi
    log_info "✓ Backend ready (PID $WS_PID)"

    # --- Start frontend (SvelteKit dev server) ---
    log_info "Starting frontend on :$FE_PORT (log: $FE_LOG)..."
    (cd "$FRONTEND_DIR" && npm run dev -- --port "$FE_PORT") > "$FE_LOG" 2>&1 &
    FE_PID=$!

    if ! wait_for_port "$FE_PORT" "frontend"; then
        log_error "Frontend failed to start — last log lines:"
        tail -n 20 "$FE_LOG"
        exit 1
    fi
    log_info "✓ Frontend ready (PID $FE_PID)"

    echo ""
    echo -e "${GREEN}========================================${NC}"
    echo -e "${GREEN}  ✓ Dev environment is up               ${NC}"
    echo -e "${GREEN}========================================${NC}"
    echo ""
    echo -e "  WebSocket : ${CYAN}ws://localhost:$WS_PORT/ws?game=<name>${NC}"
    echo -e "  Frontend  : ${BLUE}http://localhost:$FE_PORT/?game=<name>&port=$WS_PORT${NC}"
    echo -e "  Logs      : $WS_LOG / $FE_LOG"
    echo ""
    echo -e "  Next step: ${YELLOW}./sample-scenario.sh${NC} — loads a playable demo game."
    echo -e "  Stop with Ctrl+C (or './dev-setup.sh --stop' from another shell)."
    echo ""

    trap cleanup INT TERM
    wait
}

case "${1:-}" in
    --stop)  stop ;;
    --status) status ;;
    ""|up)   start ;;
    *)       echo "Usage: $0 [--stop|--status]"; exit 1 ;;
esac
