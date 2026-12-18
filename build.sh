#!/usr/bin/env bash
# Teste puis compile GameLauncher.exe pour Windows, entièrement dans un conteneur
# Docker jetable : rien n'est installé ni sur Linux ni sur Windows.
#
#   ./build.sh          tests + compilation  -> dist/GameLauncher.exe
#   go run tools/mkicon/main.go   (dans le conteneur) refait les icônes après un changement de logo.jpeg
#   ./build.sh test     tests seulement
set -euo pipefail

cd "$(dirname "$0")"
IMAGE="golang:1.26-bookworm"

# Le cache Go reste dans le projet (.cache/) pour ne pas tout retélécharger à
# chaque compilation, et le conteneur tourne avec ton utilisateur pour que les
# fichiers créés t'appartiennent.
run() {
  docker run --rm \
    -u "$(id -u):$(id -g)" \
    -v "$PWD":/src -w /src \
    -e HOME=/tmp \
    -e GOCACHE=/src/.cache/go-build \
    -e GOMODCACHE=/src/.cache/gomod \
    -e GOFLAGS=-modcacherw \
    "$@"
}

run "$IMAGE" sh -c 'go mod tidy && go test ./...'
run -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 "$IMAGE" go vet ./...

[ "${1:-}" = "test" ] && exit 0

# Icône (winres/icon-*.png, tirées de logo.jpeg par tools/mkicon) et version de l'exe,
# lue dans version.go : go-winres les assemble en ressource Windows, que go build
# intègre tout seul (rsrc_windows_amd64.syso).
VERSION=$(sed -n 's/^const appVersion = "\(.*\)"$/\1/p' version.go)
run "$IMAGE" go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc \
  --arch amd64 --product-version "$VERSION" --file-version "$VERSION"

run -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 "$IMAGE" \
  go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/GameLauncher.exe .

ls -lh dist/GameLauncher.exe
