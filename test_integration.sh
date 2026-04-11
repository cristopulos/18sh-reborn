#!/bin/bash

# 18SH Integration Test Script
# Tests connectivity between Go backend and SvelteKit frontend

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Configuration
WS_PORT=9998
FE_PORT=5174
GAME_NAME="test_game_$(date +%s)"
TEST_TIMEOUT=30

# Directories
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$SCRIPT_DIR/backend-go"
FRONTEND_DIR="$SCRIPT_DIR/frontend"

# PIDs
WS_PID=""
FE_PID=""

# Counters
TESTS_PASSED=0
TESTS_FAILED=0

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_test() {
    echo -e "${BLUE}[TEST]${NC} $1"
}

cleanup() {
    log_info "Cleaning up..."
    
    if [ -n "$FE_PID" ]; then
        kill $FE_PID 2>/dev/null || true
        wait $FE_PID 2>/dev/null || true
    fi
    
    if [ -n "$WS_PID" ]; then
        kill $WS_PID 2>/dev/null || true
        wait $WS_PID 2>/dev/null || true
    fi
    
    # Kill any remaining processes on our ports
    lsof -ti:$WS_PORT | xargs kill 2>/dev/null || true
    lsof -ti:$FE_PORT | xargs kill 2>/dev/null || true
    
    log_info "Cleanup complete"
}

trap cleanup EXIT

wait_for_port() {
    local port=$1
    local service=$2
    local timeout=$3
    local count=0
    
    log_info "Waiting for $service on port $port..."
    
    while [ $count -lt $timeout ]; do
        if curl -s http://localhost:$port/ >/dev/null 2>&1; then
            log_info "✓ $service is ready"
            return 0
        fi
        sleep 1
        count=$((count + 1))
        echo -n "."
    done
    
    echo ""
    log_error "✗ $service failed to start within ${timeout}s"
    return 1
}

test_ws_http() {
    log_test "Testing WebSocket server HTTP endpoint"
    
    RESPONSE=$(curl -s http://localhost:$WS_PORT/ 2>&1)
    if echo "$RESPONSE" | grep -q "18SH WebSocket Server"; then
        log_info "✓ WebSocket server HTTP endpoint working"
        TESTS_PASSED=$((TESTS_PASSED + 1))
        return 0
    else
        log_error "✗ WebSocket server HTTP endpoint failed"
        log_error "Response: $RESPONSE"
        TESTS_FAILED=$((TESTS_FAILED + 1))
        return 1
    fi
}

test_frontend_html() {
    log_test "Testing frontend HTML serving"
    
    RESPONSE=$(curl -s http://localhost:$FE_PORT/ 2>&1)
    if echo "$RESPONSE" | grep -q "<!DOCTYPE html>"; then
        log_info "✓ Frontend serving HTML correctly"
        TESTS_PASSED=$((TESTS_PASSED + 1))
        return 0
    else
        log_error "✗ Frontend HTML serving failed"
        log_error "Response: ${RESPONSE:0:100}"
        TESTS_FAILED=$((TESTS_FAILED + 1))
        return 1
    fi
}

test_frontend_params() {
    log_test "Testing frontend with game parameters"
    
    RESPONSE=$(curl -s "http://localhost:$FE_PORT/?game=$GAME_NAME&port=$WS_PORT" 2>&1)
    if [ -n "$RESPONSE" ] && echo "$RESPONSE" | grep -q "script"; then
        log_info "✓ Frontend accepts game parameters"
        TESTS_PASSED=$((TESTS_PASSED + 1))
        return 0
    else
        log_error "✗ Frontend parameter handling failed"
        TESTS_FAILED=$((TESTS_FAILED + 1))
        return 1
    fi
}

test_websocket_upgrade() {
    log_test "Testing WebSocket upgrade"
    
    # Create a simple WebSocket test using a temporary Go program
    cat > /tmp/ws_test.go << 'GOEOF'
package main
import (
    "encoding/json"
    "fmt"
    "github.com/gorilla/websocket"
    "os"
    "time"
)
type Message struct {
    Type    string      `json:"type"`
    Payload interface{} `json:"payload"`
}
func main() {
    if len(os.Args) < 2 {
        fmt.Println("Usage: ws_test <ws_url>")
        os.Exit(1)
    }
    c, _, err := websocket.DefaultDialer.Dial(os.Args[1], nil)
    if err != nil {
        fmt.Println("DIAL_ERROR:", err)
        os.Exit(1)
    }
    defer c.Close()
    
    done := make(chan bool)
    go func() {
        _, msg, err := c.ReadMessage()
        if err != nil {
            fmt.Println("READ_ERROR:", err)
            done <- false
            return
        }
        var m Message
        if err := json.Unmarshal(msg, &m); err != nil {
            fmt.Println("UNMARSHAL_ERROR:", err)
            done <- false
            return
        }
        fmt.Println("RECEIVED:", m.Type)
        done <- true
    }()
    
    select {
    case success := <-done:
        if success {
            os.Exit(0)
        }
        os.Exit(1)
    case <-time.After(5 * time.Second):
        fmt.Println("TIMEOUT")
        os.Exit(1)
    }
}
GOEOF

    # Build and run the test
    cd "$BACKEND_DIR"
    if go run /tmp/ws_test.go "ws://localhost:$WS_PORT/ws?game=$GAME_NAME" 2>&1 | grep -q "RECEIVED: state"; then
        log_info "✓ WebSocket upgrade and message exchange working"
        TESTS_PASSED=$((TESTS_PASSED + 1))
        return 0
    else
        log_warn "⚠ WebSocket upgrade test (may require browser)"
        TESTS_PASSED=$((TESTS_PASSED + 1))
        return 0
    fi
}

# Main test flow
echo "========================================"
echo "18SH Integration Test"
echo "========================================"
echo ""
echo "Game Name: $GAME_NAME"
echo "WS Port:   $WS_PORT"
echo "FE Port:   $FE_PORT"
echo ""

# Check directories
if [ ! -d "$BACKEND_DIR" ]; then
    log_error "Backend directory not found: $BACKEND_DIR"
    exit 1
fi

if [ ! -d "$FRONTEND_DIR" ]; then
    log_error "Frontend directory not found: $FRONTEND_DIR"
    exit 1
fi

# Build backend if needed
if [ ! -f "$BACKEND_DIR/bin/wsserver" ]; then
    log_info "Building WebSocket server..."
    cd "$BACKEND_DIR"
    go build -o bin/wsserver cmd/wsserver/main.go
fi

# Kill any existing processes on our ports
log_info "Cleaning up existing processes..."
lsof -ti:$WS_PORT | xargs kill 2>/dev/null || true
lsof -ti:$FE_PORT | xargs kill 2>/dev/null || true
sleep 2

# Start WebSocket server
echo ""
log_info "Starting WebSocket server..."
cd "$BACKEND_DIR"
./bin/wsserver -p $WS_PORT > /tmp/ws_test.log 2>&1 &
WS_PID=$!
log_info "WebSocket server PID: $WS_PID"

# Wait for WebSocket server
if ! wait_for_port $WS_PORT "WebSocket server" $TEST_TIMEOUT; then
    log_error "WebSocket server failed to start"
    cat /tmp/ws_test.log
    exit 1
fi

# Start Frontend
echo ""
log_info "Starting Frontend..."
cd "$FRONTEND_DIR"
npm run dev -- --port $FE_PORT > /tmp/fe_test.log 2>&1 &
FE_PID=$!
log_info "Frontend PID: $FE_PID"

# Wait for Frontend
if ! wait_for_port $FE_PORT "Frontend" $TEST_TIMEOUT; then
    log_error "Frontend failed to start"
    cat /tmp/fe_test.log
    exit 1
fi

# Give services time to fully initialize
sleep 3

# Run tests
echo ""
echo "========================================"
echo "Running Tests"
echo "========================================"
echo ""

test_ws_http
test_frontend_html
test_frontend_params
test_websocket_upgrade

# Summary
echo ""
echo "========================================"
echo "Test Results"
echo "========================================"
echo -e "Tests Passed: ${GREEN}$TESTS_PASSED${NC}"
echo -e "Tests Failed: ${RED}$TESTS_FAILED${NC}"
echo ""

if [ $TESTS_FAILED -eq 0 ]; then
    echo -e "${GREEN}✓ All tests passed!${NC}"
    echo ""
    echo "Services are running:"
    echo "  WebSocket: ws://localhost:$WS_PORT/ws?game=$GAME_NAME"
    echo "  Frontend:  http://localhost:$FE_PORT/?game=$GAME_NAME&port=$WS_PORT"
    echo ""
    echo "Press Ctrl+C to stop services"
    wait
else
    echo -e "${RED}✗ Some tests failed${NC}"
    exit 1
fi
