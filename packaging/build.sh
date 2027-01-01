#!/usr/bin/env bash
# Builds every file of a release into dist/. The same commit and version give the same bytes on every system.
set -euo pipefail
shopt -s nullglob
cd "$(dirname "$0")/.."

version=${1:?usage: packaging/build.sh <version>}
if [[ ! $version =~ ^[0-9A-Za-z][0-9A-Za-z.+-]*$ ]]; then
  echo "$version is not a usable version" >&2
  exit 1
fi

GOTOOLCHAIN=$(awk '$1 == "go" { v = "go" $2 } $1 == "toolchain" { v = $2 } END { print v }' go.mod)
export GOTOOLCHAIN CGO_ENABLED=0 GOAMD64=v1 GOARM64=v8.0 GOEXPERIMENT='' GOFLAGS=-mod=readonly LC_ALL=C

(cd bridge && ./gradlew --no-daemon :host:jar)
cp bridge/host/build/libs/gopher-host.jar cmd/gopher/

# ARM can work out x*y+z in one step, which rounds only once. Things would move a little differently there than on other machines
# and in the game, so the compiler must not use that (qn: quietly never).
rounding=-gcflags=all=-d=fmahash=qn

most=50000000 # bytes of a program; raise it only when what makes it larger is worth the download

rm -rf dist
mkdir dist
for target in linux/amd64 linux/arm64 windows/amd64 darwin/arm64; do
  os=${target%/*} arch=${target#*/} suffix=
  if [ "$os" = windows ]; then suffix=.exe; fi
  echo "gopher-$os-$arch$suffix"
  GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -tags release "$rounding" \
    -ldflags "-s -w -X github.com/sirin-interact/gopher/internal/platform/buildinfo.Version=$version" \
    -o "dist/gopher-$os-$arch$suffix" ./cmd/gopher
  size=$(wc -c <"dist/gopher-$os-$arch$suffix")
  if ((size > most)); then
    echo "gopher-$os-$arch$suffix has $size bytes, more than $most" >&2
    exit 1
  fi
done

notice() {
  printf '\n==== %s ====\n\n' "$1"
  cat "${@:2}"
}
{
  echo "Gopher contains the following software."
  notice Gopher LICENSE
  notice "$(go env GOVERSION)" "$(go env GOROOT)/LICENSE"
  GOOS=linux go list -deps -tags release -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{"\t"}}{{.Dir}}{{end}}{{end}}' ./cmd/gopher |
    sort -u | while IFS=$'\t' read -r module dir; do
      notice "$module" "$dir"/{LICENSE,NOTICE}*
    done
} | tr -d '\r' >dist/NOTICES.txt

cd dist
sha256sum gopher-* NOTICES.txt | sed 's/ \*/  /' >SHA256SUMS
cat SHA256SUMS
