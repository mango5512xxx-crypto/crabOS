#!/usr/bin/env bash
# End-to-end check: install crabOS into a raw image, then boot it via UEFI.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
DISK="$ROOT_DIR/test-disk.img"
OVMF_CODE="/usr/share/OVMF/OVMF_CODE.fd"
OVMF_VARS="/usr/share/OVMF/OVMF_VARS.fd"

[ -f "$DISK" ] || truncate -s 2G "$DISK"

TMPDIR="$(mktemp -d /tmp/crabos-test.XXXXXX)"
trap 'rm -rf "$TMPDIR"' EXIT
cp "$OVMF_VARS" "$TMPDIR/OVMF_VARS.fd"

echo "== Installing crabOS on $DISK =="
(
    sleep 14
    printf 'echo READY\n'; sleep 2
    printf 'crab-install\n'; sleep 2
    printf '\n'; sleep 1          # language: English
    printf '\n'; sleep 1          # disk: first one
    printf 'y\n'; sleep 1         # confirm wipe
    printf '\n'; sleep 1          # hostname: crabos
    printf 'n\n'; sleep 50        # no root password
    printf 'poweroff\n'; sleep 5
) | timeout 150 qemu-system-x86_64 -m 512M \
        -kernel "$ROOT_DIR/out/bzImage" \
        -initrd "$ROOT_DIR/out/initramfs.cpio.gz" \
        -drive "file=$DISK,format=raw" -nographic \
        -append 'console=ttyS0 rdinit=/init' 2>&1 | tee "$TMPDIR/install.log" || true

grep -q 'installation complete' "$TMPDIR/install.log"
echo "Install: OK"

echo "== Booting installed crabOS via UEFI =="
(
    sleep 14
    printf 'echo WARMUP\n'; sleep 2
    printf 'echo INSTALLED_OK\n'; sleep 1
    printf 'cat /etc/hostname\n'; sleep 1
    printf 'poweroff\n'; sleep 3
) | timeout 70 qemu-system-x86_64 -m 512M -machine q35 \
        -drive "if=pflash,format=raw,readonly=on,file=$OVMF_CODE" \
        -drive "if=pflash,format=raw,file=$TMPDIR/OVMF_VARS.fd" \
        -drive "file=$DISK,format=raw" \
        -serial mon:stdio -display none 2>&1 | tee "$TMPDIR/boot.log" || true

grep -q 'INSTALLED_OK' "$TMPDIR/boot.log"
echo "UEFI boot: OK"
