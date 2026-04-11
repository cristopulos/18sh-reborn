#!/bin/bash

# 18SH Test Runner
# Run all tests for the 18sh Go backend

# Get script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [ -d "$SCRIPT_DIR/backend-go" ]; then
    cd "$SCRIPT_DIR/backend-go"
else
    cd "$SCRIPT_DIR"
fi

echo ""
echo "========================================"
echo "         18SH Test Suite              "
echo "========================================"
echo ""

# Check if Go is installed
if ! command -v go &> /dev/null; then
    echo "Error: Go is not installed"
    exit 1
fi

echo "Building packages..."
if go build ./... 2>&1; then
    echo "✓ Build successful"
else
    echo "✗ Build failed"
    exit 1
fi

echo ""
echo "Running all tests..."
echo ""

# Run all tests
go test ./internal/testing/... -v

TEST_EXIT_CODE=$?

echo ""
echo "========================================"
echo "           Test Summary               "
echo "========================================"
echo ""

if [ $TEST_EXIT_CODE -eq 0 ]; then
    echo "========================================"
    echo "    All tests passed successfully!    "
    echo "========================================"
    exit 0
else
    echo "========================================"
    echo "         Some tests failed            "
    echo "========================================"
    exit 1
fi
