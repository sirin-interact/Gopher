#!/usr/bin/env bash
# Builds the image for both processors from the programs in a folder, and with --push uploads it.
set -euo pipefail

version=${1:?usage: packaging/docker/build.sh <version> <folder with the Linux programs> [--push]}
folder=${2:?usage: packaging/docker/build.sh <version> <folder with the Linux programs> [--push]}
image=ghcr.io/sirin-interact/gopher

tags=(--tag "$image:$version")
if [[ $version != *-* || $version == v0.* ]]; then # until there is a final version
  tags+=(--tag "$image:latest")
fi
docker buildx create --name gopher --driver docker-container >/dev/null
trap 'docker buildx rm gopher >/dev/null' EXIT
docker buildx build --builder gopher --platform linux/amd64,linux/arm64 "${tags[@]}" "${@:3}" \
  --label org.opencontainers.image.version="$version" --file "$(dirname "$0")/Dockerfile" "$folder"
