#!/bin/bash
set -euo pipefail
go mod verify
go vet -mod=readonly ./... ./testdata/projects
go vet -mod=readonly -tags e2e ./cmd/winrei-app ./internal/macui
go -C tools/mygo tool mygo vet ../../internal/macui
go -C tools/mygo tool mygo vet ../../internal/design
go test -mod=readonly -race -shuffle=on -count=1 ./... ./testdata/projects

if [[ ${WINREI_REHEARSAL:-} == 1 ]]; then
  unset WINREI_SIGN_IDENTITY
  out="${RUNNER_TEMP:?}/mac"
  packaging/macos/build.sh "$out"
  packaging/macos/verify.sh "$out/WinRei.dmg"
fi
