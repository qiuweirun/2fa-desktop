#!/usr/bin/env bash
#
# Build the Windows executable.
#
# The steps are the same ones the Wails build task runs, but without the
# module tidy in between, which makes the build fast enough to use while
# working.

set -euo pipefail

cd "$(dirname "$0")/.."

# The icons are artwork, not something the build draws:
#
#   build/appicon.png  the application icon, shown in the title bar, on the
#                      task bar and in the file manager. It is also the
#                      source for the Windows icon file below.
#   trayicon.png       the icon of the notification area, embedded by the
#                      program itself.
#
# To use a new icon, replace the image file and build again. Nothing here
# overwrites them.

echo "==> writing the Windows icon file"
# The mac icon is skipped: it needs a macOS host to be built, and the
# failure of the default path would stop the build on Windows.
(cd build && wails3 generate icons -input appicon.png \
  -windowsfilename windows/icon.ico -macfilename "")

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
