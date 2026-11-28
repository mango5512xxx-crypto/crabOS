#!/usr/bin/env bash
# Usage:
#   ./run.sh        boot the live system (kernel + initramfs) with an empty test disk
#   ./run.sh disk   boot the INSTALLED system from test-disk.img (UEFI, needs OVMF)
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
DISK="$ROOT_DIR/test-disk.img"
MODE="${1:-live}"

# The installer needs a target disk; create a sparse one if missing.
[ -f "$DISK" ] || truncate -s 4G "$DISK"

ACCEL=()
[ -w /dev/kvm ] && ACCEL=(-enable-kvm -cpu host)

case "$MODE" in
live)
    qemu-system-x86_64 -m 1G ${ACCEL[@]+"${ACCEL[@]}"} \
        -kernel "$ROOT_DIR/out/bzImage" \
        -initrd "$ROOT_DIR/out/initramfs.cpio.gz" \
        -drive file="$DISK",format=raw \
        -nographic \
        -append "console=ttyS0 rdinit=/init"
    ;;
disk)
    OVMF=""
    for f in /usr/share/OVMF/OVMF_CODE.fd /usr/share/OVMF/OVMF_CODE_4M.fd /usr/share/ovmf/OVMF.fd \
             /usr/share/edk2/ovmf/OVMF_CODE.fd /usr/share/edk2-ovmf/x64/OVMF_CODE.fd /usr/share/qemu/OVMF.fd; do
        [ -f "$f" ] && OVMF="$f" && break
    done
    [ -n "$OVMF" ] || { echo "Error: OVMF firmware not found (install ovmf/edk2-ovmf)." >&2; exit 1; }
    qemu-system-x86_64 -m 1G ${ACCEL[@]+"${ACCEL[@]}"} \
        -bios "$OVMF" \
        -drive file="$DISK",format=raw \
        -nographic
    ;;
*)
    echo "Usage: $0 [live|disk]" >&2
    exit 1
    ;;
esac
