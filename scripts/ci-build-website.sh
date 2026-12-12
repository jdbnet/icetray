#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if [ -z "${VERSION:-}" ]; then
  bash scripts/set-version.sh
  VERSION="$(tr -d '[:space:]' < VERSION)"
fi

export VERSION

echo "==> Building marketing website for v${VERSION}..."
cd website
npm ci
VITE_APP_VERSION="${VERSION}" npm run build
echo "==> Building web player from the app frontend..."
cd ../frontend
npm ci
npm run build:web
rm -rf ../website/dist/player
mkdir -p ../website/dist/player
cp -a dist/. ../website/dist/player/
echo "==> Website build complete: website/dist"
