#!/usr/bin/env bash
# Link the repo's versioned hooks into .git/hooks (idempotent).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
chmod +x "$root/scripts/hooks/pre-push"
ln -sfn "../../scripts/hooks/pre-push" "$root/.git/hooks/pre-push"
echo "linked $root/.git/hooks/pre-push -> ../../scripts/hooks/pre-push"
