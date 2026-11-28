#!/usr/bin/env bash

# Sample game scenario — semi-native end-to-end test.
#
# Runs the real game engine (parser + GameService + JSON persistence) through
# a scripted game, saves it into the backend's data dir, and prints the URL
# where the frontend displays it. Run ./dev-setup.sh first (the backend must
# be serving for the browser view).
#
# The scenario REFUSES to overwrite an existing game save — rerunning the demo
# after playing the game by hand requires -force (passed through to the tool):
#
#   ./sample-scenario.sh -force             reseed the demo, overwriting it
#
# Usage:
#   ./sample-scenario.sh                    built-in demo commands
#   ./sample-scenario.sh -game myname       custom save/game name
#   ./sample-scenario.sh -file cmds.txt     your own command list (# = comment)
#   ./sample-scenario.sh -variant 1846      different rules variant

set -eu

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_DIR="$SCRIPT_DIR/backend-go"

cd "$BACKEND_DIR"
exec go run ./tools/scenario -data-dir ./data "$@"
