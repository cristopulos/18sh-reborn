#!/bin/bash

# E2E Test Runner for 18SH Frontend
# Provides convenient commands for running Playwright tests

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m'

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FRONTEND_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

cd "$FRONTEND_DIR"

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_test() {
    echo -e "${BLUE}[TEST]${NC} $1"
}

show_help() {
    echo "18SH E2E Test Runner"
    echo ""
    echo "Usage: ./run-tests.sh [command] [options]"
    echo ""
    echo "Commands:"
    echo "  run           Run all tests (headless)"
    echo "  run-headed    Run all tests with visible browser"
    echo "  run-ui        Run tests with Playwright UI mode"
    echo "  debug         Run tests in debug mode"
    echo "  report        Show test report"
    echo "  install       Install Playwright browsers"
    echo "  update        Update test snapshots"
    echo ""
    echo "Options for 'run' command:"
    echo "  --grep <pattern>   Run tests matching pattern"
    echo "  --project <name>   Run specific project (chromium)"
    echo ""
    echo "Examples:"
    echo "  ./run-tests.sh run"
    echo "  ./run-tests.sh run --grep 'Game Selector'"
    echo "  ./run-tests.sh run-headed --grep game-selector"
    echo "  ./run-tests.sh debug"
}

# Parse command
case "${1:-run}" in
    run)
        shift || true
        log_info "Running E2E tests (headless mode)..."
        npx playwright test "$@"
        ;;
    run-headed)
        shift || true
        log_info "Running E2E tests (headed mode - browser visible)..."
        npx playwright test --headed "$@"
        ;;
    run-ui)
        shift || true
        log_info "Running E2E tests with Playwright UI..."
        npx playwright test --ui "$@"
        ;;
    debug)
        shift || true
        log_info "Running E2E tests in debug mode..."
        npx playwright test --debug "$@"
        ;;
    report)
        log_info "Opening test report..."
        npx playwright show-report
        ;;
    install)
        log_info "Installing Playwright browsers..."
        npx playwright install chromium
        log_info "✓ Installation complete"
        ;;
    update)
        shift || true
        log_info "Updating test snapshots..."
        npx playwright test --update-snapshots "$@"
        ;;
    help|--help|-h)
        show_help
        ;;
    *)
        log_error "Unknown command: $1"
        show_help
        exit 1
        ;;
esac
