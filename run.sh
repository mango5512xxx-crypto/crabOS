#!/usr/bin/env bash
ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
qemu-system-x86_64 \
  -m 512M \
  -kernel "$ROOT_DIR/out/bzImage" \
  -initrd "$ROOT_DIR/out/initramfs.cpio.gz" \
  -nographic \
  -append "console=ttyS0 rdinit=/init"
