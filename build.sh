#!/bin/sh
# Compile the ant farm clock for the browser and refresh the matching loader.
set -eu
cd "$(dirname "$0")"
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o main.wasm .
cp "$(go env GOROOT)/misc/wasm/wasm_exec.js" wasm_exec.js
