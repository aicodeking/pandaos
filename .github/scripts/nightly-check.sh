#!/usr/bin/env bash
# Build one flake check for nightly.yml and leave its results in OUTDIR:
# check.log, metrics.json (if the check has one) and `passed` (only on success).
#
# RUNS > 1 repeats the check to catch flakiness. A passed check is cached, so
# each repeat first drops its output and builds without the Actions cache;
# cache.nixos.org does not have our checks, so the test really runs again.
#
# usage: nightly-check.sh CHECK OUTDIR [RUNS]
set -euo pipefail

check=$1
out=$2
runs=${3:-1}
[[ $runs =~ ^[1-9]$ ]] || { echo "::error::runs must be 1 to 9, got '$runs'"; exit 2; }
attr=".#checks.x86_64-linux.$check"
retry=$(dirname "$0")/nix-retry.sh
mkdir -p "$out"

"$retry" "$out/check.log" nix build "$attr" -L -o result --no-update-lock-file
for ((i = 2; i <= runs; i++)); do
  echo "== $check: run $i of $runs" | tee -a "$out/check.log"
  path=$(readlink -f result)
  rm result
  nix store delete "$path"
  "$retry" "$out/check.log" nix build "$attr" -L -o result --no-update-lock-file \
    --option substituters https://cache.nixos.org
done

if [ -f result/metrics.json ]; then
  cp result/metrics.json "$out/metrics.json"
fi
touch "$out/passed"
