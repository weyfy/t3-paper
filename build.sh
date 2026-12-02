#!/bin/bash
# Builds the AppLoad app folder: dist/t3paper (arm64, for the tablet) and, with `pc`, dist/pc/t3paper
# (amd64 backend, for the AppLoad PC emulator). Needs only Docker.
# APP_ID and APP_NAME build a second app beside the first (README, A second app), e.g.
# APP_ID=t3work APP_NAME="T3 Work" ./build.sh -> dist/t3work
set -euo pipefail
cd "$(dirname "$0")"
if [ "${1:-}" = test ]; then
  mkdir -p ~/.cache/t3paper-go
  docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -e GOPATH=/cache/gopath -e GOCACHE=/cache/build \
    -e CGO_ENABLED=0 -v ~/.cache/t3paper-go:/cache -v "$PWD/backend:/src" -w /src \
    golang:1.25 sh -c 'go vet ./... && go test ./...'
  exit
fi
if [ "${1:-}" = demo ]; then  # the stand-in T3 server with invented chats (backend/demo), for tools/emulate.sh demo
  mkdir -p ~/.cache/t3paper-go dist/demo
  docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -e GOPATH=/cache/gopath -e GOCACHE=/cache/build \
    -e CGO_ENABLED=0 -v ~/.cache/t3paper-go:/cache -v "$PWD/backend:/src" -v "$PWD/dist/demo:/out" -w /src \
    golang:1.25 go build -trimpath -ldflags "-s -w" -o /out/t3paper-demo ./demo
  echo "built dist/demo/t3paper-demo"
  exit
fi
id=${APP_ID:-t3paper} name=${APP_NAME:-T3 Code}
arch=arm64 out=dist/$id
if [ "${1:-}" = pc ]; then arch=amd64 out=dist/pc/$id; fi
docker image inspect t3paper-tools >/dev/null 2>&1 || docker build -q -t t3paper-tools tools >/dev/null
mkdir -p ~/.cache/t3paper-go
rm -rf "$out" && mkdir -p "$out/backend"
cp icon.png "$out/"
sed -e "s/\"t3paper\"/\"$id\"/" -e "s/\"T3 Code\"/\"$name\"/" manifest.json > "$out/manifest.json"
stage=$(mktemp -d dist/.stage.XXXXXX); trap 'rm -rf "$stage"' EXIT
cp -r application.qrc ui "$stage/"  # the app id and title are compiled into the QML
sed -i "s/applicationID: \"t3paper\"/applicationID: \"$id\"/" "$stage/ui/main.qml"
sed -i "s/title: \"T3 Code\"/title: \"$name\"/" "$stage/ui/ChatsPage.qml"
docker run --rm -e LANG=C.UTF-8 -u "$(id -u):$(id -g)" -v "$PWD:/src" -w "/src/$stage" t3paper-tools \
  rcc --binary -o "/src/$out/resources.rcc" application.qrc
docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -e GOPATH=/cache/gopath -e GOCACHE=/cache/build \
  -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH="$arch" -v ~/.cache/t3paper-go:/cache -v "$PWD/backend:/src" -v "$PWD/$out:/out" -w /src \
  golang:1.25 go build -trimpath -ldflags "-s -w" -o /out/backend/entry .
echo "built $out ($arch): $(du -sh "$out" | cut -f1)"
