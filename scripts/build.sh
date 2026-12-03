#!/bin/sh
set -eu
mkdir -p dist
build_revision=$(git describe --always --dirty 2>/dev/null || echo unknown)
pull_url=$(python3 python/keepsess/_source.py)
for target in linux/amd64 linux/arm64 windows/amd64; do
  target_os=${target%/*}
  target_arch=${target#*/}
  suffix=
  if [ "$target_os" = windows ]; then suffix=.exe; fi
  CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go build -buildvcs=false -trimpath -ldflags="-s -w -X github.com/zytyan/keepsess/internal/buildinfo.Revision=$build_revision -X github.com/zytyan/keepsess/internal/buildinfo.GitPullURL=$pull_url" -o "dist/keepsess-$target_os-$target_arch$suffix" ./cmd/keepsess
done
(cd dist && sha256sum keepsess-* > SHA256SUMS)
