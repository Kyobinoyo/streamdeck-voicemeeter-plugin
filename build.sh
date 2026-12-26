#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
P=dev.kyobinoyo.flameaudio.sdPlugin

# The package contains the plugin and compiled third-party code, so it ships all licenses.
{
  cat LICENSE
  for module in github.com/gorilla/websocket golang.org/x/sys; do
    printf '\n---\n\n%s\n\n' "$module"
    cat "$(go list -m -f '{{.Dir}}' "$module")/LICENSE"
  done
  printf '\n---\n\nGo standard library\n\n'
  cat "$(go env GOROOT)/LICENSE"
} > "$P/LICENSES.txt"

GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "-H windowsgui" -o "$P/voicemeeter-deck.exe" .
npx -y @elgato/cli@1.10.8 pack "$P" --force
mv dev.kyobinoyo.flameaudio.streamDeckPlugin voicemeeter-deck.streamDeckPlugin
