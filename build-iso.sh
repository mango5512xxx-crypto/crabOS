#!/usr/bin/env bash
# Build a bootable UEFI live ISO from the already-built crabOS artifacts.
# Requires: xorriso, mtools (mkfs.fat, mmd, mcopy), kernel source tree.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT_DIR"

KERNEL="$ROOT_DIR/out/bzImage"
INITRD="$ROOT_DIR/out/initramfs.cpio.gz"
ISO_KERNEL="$ROOT_DIR/out/bzImage-iso"
ISO="$ROOT_DIR/crabos.iso"

for f in "$KERNEL" "$INITRD"; do
    if [ ! -f "$f" ]; then
        echo "Error: missing $f. Run ./build.sh first." >&2
        exit 1
    fi
done
for cmd in xorriso mkfs.fat mmd mcopy; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "Error: $cmd not found. Install xorriso and mtools." >&2
        exit 1
    fi
done

LINUX_DIR=""
for d in "$ROOT_DIR"/linux-*/; do
    [ -f "$d/Makefile" ] && LINUX_DIR="$d" && break
done
if [ -z "$LINUX_DIR" ]; then
    echo "Error: kernel source tree (linux-*/) not found." >&2
    exit 1
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# --- 1. Self-contained kernel for the ISO ---------------------------------
# The EFI stub is booted directly by firmware, so it needs the initramfs
# built in and the live command line forced (no external bootloader).
if [ ! -f "$ISO_KERNEL" ] || [ "$INITRD" -nt "$ISO_KERNEL" ] || [ "$KERNEL" -nt "$ISO_KERNEL" ]; then
    echo "Building ISO kernel with embedded initramfs..."
    (
        cd "$LINUX_DIR"
        cp .config "$TMP/kernel.config.saved" 2>/dev/null || true
        cp "$ROOT_DIR/configs/linux.config" .config
        sed -i 's|^CONFIG_INITRAMFS_SOURCE=.*|CONFIG_INITRAMFS_SOURCE="../out/initramfs.cpio.gz"|' .config
        sed -i 's|^CONFIG_CMDLINE=.*|CONFIG_CMDLINE="console=ttyS0 rdinit=/init"|' .config
        sed -i 's|^CONFIG_CMDLINE_BOOL=.*|CONFIG_CMDLINE_BOOL=y|' .config
        sed -i 's|^# CONFIG_CMDLINE_OVERRIDE is not set$|CONFIG_CMDLINE_OVERRIDE=y|' .config
        sed -i 's|^CONFIG_CMDLINE_OVERRIDE=.*|CONFIG_CMDLINE_OVERRIDE=y|' .config
        grep -q '^CONFIG_CMDLINE_OVERRIDE=y' .config || echo 'CONFIG_CMDLINE_OVERRIDE=y' >> .config
        make olddefconfig >/dev/null
        make -j"$(nproc)" bzImage >/dev/null
        cp arch/x86/boot/bzImage "$ISO_KERNEL"
        if [ -f "$TMP/kernel.config.saved" ]; then
            cp "$TMP/kernel.config.saved" .config
        fi
    )
fi

# --- 2. EFI System Partition (FAT12 for broad firmware compatibility) ----
# 31 MB with 8 KB clusters stays within FAT12 limits and fits the kernel.
ESP="$TMP/esp.img"
dd if=/dev/zero of="$ESP" bs=1M count=31 status=none
mkfs.fat -F12 -s 16 -n CRABOS "$ESP" >/dev/null 2>&1
mmd -i "$ESP" ::/EFI ::/EFI/BOOT >/dev/null
mcopy -i "$ESP" "$ISO_KERNEL" ::/EFI/BOOT/BOOTX64.EFI >/dev/null
printf 'fs0:\\EFI\\BOOT\\BOOTX64.EFI\n' > "$TMP/startup.nsh"
mcopy -i "$ESP" "$TMP/startup.nsh" ::/startup.nsh >/dev/null

# --- 3. ISO tree ----------------------------------------------------------
TREE="$TMP/iso"
mkdir -p "$TREE"
cp "$ISO_KERNEL" "$TREE/bzImage"
cp "$INITRD" "$TREE/initramfs.cpio.gz"
cp "$ESP" "$TREE/esp.img"

# --- 4. Optional BIOS boot via isolinux ----------------------------------
BIOS_ARG=()
ISOLINUX=""
for f in /usr/share/syslinux/isolinux.bin /usr/lib/syslinux/isolinux.bin; do
    [ -f "$f" ] && ISOLINUX="$f" && break
done
if [ -n "$ISOLINUX" ]; then
    cp "$ISOLINUX" "$TREE/isolinux.bin"
    cat > "$TREE/isolinux.cfg" <<'EOF'
default crabos
timeout 0
prompt 0
label crabos
  kernel /bzImage
  append rdinit=/init console=ttyS0
EOF
    BIOS_ARG=(-b isolinux.bin -c boot.cat -no-emul-boot -boot-load-size 4 -boot-info-table)
else
    echo "Note: isolinux.bin not found; the ISO will boot via UEFI only."
fi

# --- 5. Build the ISO -----------------------------------------------------
xorriso -as mkisofs \
    -o "$ISO" \
    -V CRABOS -J -r \
    -e esp.img -no-emul-boot \
    "${BIOS_ARG[@]}" \
    "$TREE" >/dev/null

echo "ISO ready: $ISO"
