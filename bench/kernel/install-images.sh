#!/usr/bin/env bash
# install-images.sh STATE_DIR NAME=GUEST_DIR...
# Put guest images (vmlinux + rootfs-slim.ext4) into a running boatd's stateDir, all the
# same way (dense, NOCOW: what boatd's own conversion does at start), and a NAME-debug
# twin that boots with initcall_debug. Needs root.
set -euo pipefail
state=$1; shift
# boatd's defaultBootArgs + initcall timing. log_buf_len: every initcall logs two lines.
args=$(sed -n 's/^const defaultBootArgs = "\(.*\)"$/\1/p' "$(dirname "$0")/../../components/boat/boatd/config.go")
[ -n "$args" ] || { echo "install-images: defaultBootArgs not found in boatd/config.go" >&2; exit 1; }
for spec in "$@"; do
  name=${spec%%=*} dir=${spec#*=}
  for n in "$name" "$name-debug"; do
    d=$state/images/$n
    rm -rf "$d"; mkdir -p "$d"; chattr +C "$d"
    cp "$dir/vmlinux" "$d/vmlinux"
  done
  cp --sparse=never "$dir/rootfs-slim.ext4" "$state/images/$name/rootfs.ext4"
  cp --reflink=always "$state/images/$name/rootfs.ext4" "$state/images/$name-debug/rootfs.ext4"
  printf '{"boot_args":"%s initcall_debug log_buf_len=4M"}\n' "$args" >"$state/images/$name-debug/meta.json"
done
sync
