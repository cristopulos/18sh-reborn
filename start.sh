#!/bin/bash

# 18sh-reborn Launcher - Start TUI with built-in WebSocket server and SvelteKit frontend
# Usage: ./start.sh [game-name]
#   ./start.sh           - Start with game selector
#   ./start.sh MyGame    - Start with specific game

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m'

# Configuration
GAME_NAME="${1:-}"
WS_PORT=8080
FE_PORT=5173

# Directories
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$SCRIPT_DIR/backend-go"
FRONTEND_DIR="$SCRIPT_DIR/frontend"
LOG_DIR="$SCRIPT_DIR/logs"
DATA_DIR="$SCRIPT_DIR/data"

# Log files
mkdir -p "$LOG_DIR"
mkdir -p "$DATA_DIR"
FE_LOG="$LOG_DIR/frontend.log"

# PIDs
FE_PID=""

cleanup() {
    echo ""
    echo -e "${YELLOW}Shutting down services...${NC}"
    
    if [ -n "$FE_PID" ] && kill -0 "$FE_PID" 2>/dev/null; then
        echo -e "${BLUE}Stopping frontend (PID: $FE_PID)...${NC}"
        kill "$FE_PID" 2>/dev/null || true
        wait "$FE_PID" 2>/dev/null || true
    fi
    
    echo -e "${GREEN}✓ All services stopped${NC}"
    exit 0
}

trap cleanup INT TERM EXIT

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_fe() {
    echo -e "${BLUE}[FRONTEND]${NC} $1"
}

log_tui() {
    echo -e "${CYAN}[TUI]${NC} $1"
}

wait_for_port() {
    local port=$1
    local service=$2
    local timeout=30
    local count=0
    
    while [ $count -lt $timeout ]; do
        if curl -s http://localhost:$port/ >/dev/null 2>&1; then
            return 0
        fi
        sleep 0.5
        count=$((count + 1))
    done
    return 1
}

# Header
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}      18sh-reborn - Go Backend Launcher       ${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
if [ -z "$GAME_NAME" ]; then
    echo -e "Game Name:     ${YELLOW}(Game Selector)${NC}"
else
    echo -e "Game Name:     ${YELLOW}$GAME_NAME${NC}"
fi
echo -e "WebSocket:     ${YELLOW}ws://localhost:$WS_PORT/ws?game=<game-name>${NC} (via TUI)"
echo -e "Frontend:      ${YELLOW}http://localhost:$FE_PORT/?game=<game-name>&port=$WS_PORT${NC}"
echo -e "TUI Mode:      ${YELLOW}Enabled${NC}"
echo ""
echo -e "${GREEN}----------------------------------------${NC}"

# Check directories
if [ ! -d "$BACKEND_DIR" ]; then
    log_error "Backend directory not found: $BACKEND_DIR"
    exit 1
fi

if [ ! -d "$FRONTEND_DIR" ]; then
    log_error "Frontend directory not found: $FRONTEND_DIR"
    exit 1
fi

# Check/install Go dependencies
if [ ! -f "$BACKEND_DIR/go.mod" ]; then
    log_warn "Go dependencies not initialized. Running go mod tidy..."
    cd "$BACKEND_DIR"
    go mod tidy
fi

# Build Go backend if needed
if [ ! -f "$BACKEND_DIR/bin/tui" ]; then
    log_info "Building TUI..."
    cd "$BACKEND_DIR"
    go build -o bin/tui cmd/tui/main.go
    log_info "✓ Build complete"
fi

# Check frontend dependencies
if [ ! -d "$FRONTEND_DIR/node_modules" ]; then
    log_warn "Frontend dependencies not found. Installing..."
    (cd "$FRONTEND_DIR" && npm install)
fi

# Kill existing processes on ports
log_info "Checking for existing processes..."
if command -v lsof >/dev/null 2>&1; then
    if lsof -Pi :"$WS_PORT" -sTCP:LISTEN -t >/dev/null 2>&1; then
        log_warn "Port $WS_PORT in use. Stopping..."
        kill "$(lsof -Pi :"$WS_PORT" -sTCP:LISTEN -t)" 2>/dev/null || true
        sleep 1
    fi
    if lsof -Pi :"$FE_PORT" -sTCP:LISTEN -t >/dev/null 2>&1; then
        log_warn "Port $FE_PORT in use. Stopping..."
        kill "$(lsof -Pi :"$FE_PORT" -sTCP:LISTEN -t)" 2>/dev/null || true
        sleep 1
    fi
fi

# Start Frontend first (so it's ready when user opens browser)
echo ""
log_info "Starting frontend..."
log_fe "Port: $FE_PORT"
log_fe "Log:  $FE_LOG"

cd "$FRONTEND_DIR"
npm run dev -- --port "$FE_PORT" > "$FE_LOG" 2>&1 &
FE_PID=$!

log_info "Waiting for frontend..."
if ! wait_for_port $FE_PORT "Frontend"; then
    log_error "Frontend failed to start"
    cat "$FE_LOG"
    exit 1
fi
log_fe "✓ Ready (PID: $FE_PID)"

# Handle TUI mode - always run TUI
echo ""
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}     ✓ All services started!            ${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo -e "WebSocket: ${CYAN}ws://localhost:$WS_PORT/ws?game=<game-name>${NC} (via TUI)"
echo -e "Frontend:  ${BLUE}http://localhost:$FE_PORT/?game=<game-name>&port=$WS_PORT${NC}"
echo ""
echo -e "${GREEN}Logs:${NC}"
echo "  TUI:       ./logs/app.log"
echo "  Frontend:  $FE_LOG"
echo ""

# Check if we have a terminal
if [ ! -t 0 ]; then
    log_error "TUI mode requires an interactive terminal"
    log_info "Waiting for Ctrl+C to stop..."
    wait
    exit 1
fi

# Check for TERM
if [ -z "$TERM" ] || [ "$TERM" = "dumb" ]; then
    log_warn "Terminal type not set or unsupported (TERM=$TERM)"
    log_info "Waiting for Ctrl+C to stop..."
    wait
    exit 1
fi

# Start TUI
echo -e "${YELLOW}Starting TUI...${NC}"
echo ""
echo "Note: Type 'quit' or press Ctrl+C to exit TUI"
echo ""
sleep 1

cd "$BACKEND_DIR"
# Use exec to replace shell with TUI - this properly hands over terminal control
if [ -n "$GAME_NAME" ]; then
    exec ./bin/tui -game "$GAME_NAME" -ws "$WS_PORT"
else
    exec ./bin/tui -ws "$WS_PORT"
fi
