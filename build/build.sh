#!/usr/bin/env bash
#
# Build the Windows executable.
#
# The steps are the same ones the Wails build task runs, but without the
# module tidy in between, which makes the build fast enough to use while
# working.

set -euo pipefail

cd "$(dirname "$0")/.."

echo "==> drawing the icon"
python build/make_icon.py

echo "==> writing the Windows icon file"
(cd build && wails3 generate icons -input appicon.png -windowsfilename windows/icon.ico)

echo "==> putting the icon into the executable"
(cd build && wails3 generate syso -arch amd64 \
  -icon windows/icon.ico \
  -manifest windows/wails.exe.manifest \
  -info windows/info.json \
  -out ../wails_windows_amd64.syso)

echo "==> building the frontend"
(cd frontend && npm ci && npm run build)

echo "==> building the program"
go build -tags production -trimpath -buildvcs=false \
  -ldflags="-w -s -H windowsgui" -o bin/2fa-desktop.exe .

rm -f wails_windows_amd64.syso

echo "==> done: bin/2fa-desktop.exe"
