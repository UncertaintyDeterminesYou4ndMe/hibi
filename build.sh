#!/bin/sh
set -eu

cd "$(dirname "$0")"
APP_NAME="Hibi"

echo "==> Running Go tests"
go test ./...

# bash build.sh windows: the Windows installers, built on any system. The
# installers need NSIS (brew install makensis on macOS). Most Windows PCs
# take the amd64 installer; those with an ARM processor (Snapdragon) take
# the arm64 one.
if [ "${1:-}" = "windows" ]; then
  echo "==> Checking the Windows code"
  GOOS=windows GOARCH=amd64 go vet ./...
  echo "==> Building the Windows installers with MyGo"
  go tool mygo build -platform windows/amd64,windows/arm64
  echo "==> Done: build/windows-amd64/hibi-setup-*-amd64.exe and build/windows-arm64/hibi-setup-*-arm64.exe"
  exit 0
fi

echo "==> Building standalone ${APP_NAME}"
go build -o "${APP_NAME}" .
"./${APP_NAME}" --selftest

echo "==> Building and signing with MyGo"
go tool mygo build -skip-dmg

if [ "$(go env GOOS)" = "darwin" ]; then
  BUILT="build/darwin-$(go env GOARCH)/${APP_NAME}.app"
  # Installed in /Applications, where Spotlight and Launchpad find it, and
  # where the login item (scripts/install-launchagent.sh) opens it.
  INSTALLED="/Applications/${APP_NAME}.app"
  echo "==> Installing ${INSTALLED}"
  killall "${APP_NAME}" 2>/dev/null || true
  # open fails (error -600) while the old Hibi is still quitting.
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    pgrep -x "${APP_NAME}" >/dev/null || break
    sleep 0.5
  done
  rm -rf "${INSTALLED}"
  ditto "${BUILT}" "${INSTALLED}"
  # Spotlight would list the build's copy as a second Hibi.
  rm -rf "${BUILT}"
  open "${INSTALLED}"
  echo "==> Done: ./${APP_NAME} and ${INSTALLED}"
else
  echo "==> Done. MyGo artifacts are in build/"
fi
