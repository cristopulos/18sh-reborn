#!/bin/bash

# 18sh-reborn Launcher - Start the TUI, which also serves the web pages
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

# Directories
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$SCRIPT_DIR/backend-go"
FRONTEND_DIR="$SCRIPT_DIR/frontend"
LOG_DIR="$SCRIPT_DIR/logs"
DATA_DIR="$SCRIPT_DIR/data"

mkdir -p "$LOG_DIR"
mkdir -p "$DATA_DIR"

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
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
echo -e "Web pages:     ${YELLOW}http://localhost:$WS_PORT${NC}"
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

# Ensure Go dependencies are downloaded
log_info "Checking Go dependencies..."
cd "$BACKEND_DIR"
go mod download 2>/dev/null || go mod tidy

# Build Go backend (both binaries)
log_info "Building Go backend..."
go build -o bin/tui cmd/tui/main.go
go build -o bin/wsserver cmd/server/main.go
log_info "✓ Build complete"

# Check frontend dependencies
if [ ! -d "$FRONTEND_DIR/node_modules" ]; then
    log_warn "Frontend dependencies not found. Installing..."
    (cd "$FRONTEND_DIR" && npm install)
fi

# Rebuild the web pages when a source is newer than the last build
if [ -z "$(find "$FRONTEND_DIR/build/index.html" 2>/dev/null)" ] ||
   [ -n "$(find "$FRONTEND_DIR/src" "$FRONTEND_DIR/package.json" "$FRONTEND_DIR/svelte.config.js" -newer "$FRONTEND_DIR/build/index.html" -print -quit)" ]; then
    log_info "Building web pages..."
    if ! (cd "$FRONTEND_DIR" && npm run build) > "$LOG_DIR/frontend.log" 2>&1; then
        log_error "Web build failed:"
        tail -n 20 "$LOG_DIR/frontend.log"
        exit 1
    fi
fi

# Kill existing processes on ports
log_info "Checking for existing processes..."
if command -v lsof >/dev/null 2>&1; then
    if lsof -Pi :"$WS_PORT" -sTCP:LISTEN -t >/dev/null 2>&1; then
        log_warn "Port $WS_PORT in use. Stopping..."
        kill "$(lsof -Pi :"$WS_PORT" -sTCP:LISTEN -t)" 2>/dev/null || true
        sleep 1
    fi
fi

# Handle TUI mode - always run TUI
echo ""
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}     ✓ Ready                            ${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo -e "Web pages: ${CYAN}http://localhost:$WS_PORT${NC} (type qr in the TUI to join by phone)"
echo ""
echo -e "${GREEN}Logs:${NC}"
echo "  TUI:       ./logs/app.log"
echo ""

# Check if we have a terminal
if [ ! -t 0 ]; then
    log_error "TUI mode requires an interactive terminal"
    exit 1
fi

# Check for TERM
if [ -z "$TERM" ] || [ "$TERM" = "dumb" ]; then
    log_warn "Terminal type not set or unsupported (TERM=$TERM)"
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
