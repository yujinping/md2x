#!/usr/bin/env bash
# Build md2x from this checkout and install it as the user's local CLI.
#
# Run after every release (tag + GitHub release) so `md2x` on PATH is never
# older than the published version. Kept dependency-free on purpose.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dest="${MD2X_INSTALL_DIR:-$HOME/.local/bin}"

cd "$root"
go build -trimpath -o bin/md2x ./cmd/md2x
mkdir -p "$dest"
install -m 0755 bin/md2x "$dest/md2x"

"$dest/md2x" version --json
