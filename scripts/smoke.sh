#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

echo "==> Running smoke tests in $ROOT_DIR"
echo "==> Step 1/5: backend tests"
task test:backend

echo "==> Step 2/5: frontend unit tests"
task test:frontend:unit

echo "==> Step 3/5: build"
task build

echo "==> Step 4/5: release artifacts"
task release:all

echo "==> Step 5/5: verify artifacts"
task release:verify

echo "==> Smoke tests complete"
