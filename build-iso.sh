#!/usr/bin/env bash
# UEFI + BIOS hybrid live ISO builder (no kernel recompilation).
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT_DIR"

KERNEL="$ROOT_DIR/out/bzImage"
INITRD="$ROOT_DIR/out/initramfs.cpio.gz"
ISO="$ROOT_DIR/crabos.iso"
CMDLINE="rdinit=/init console=ttyS0 console=tty0"

for f in "$KERNEL" "$INITRD"; do
    if [ ! -f "$f" ]; then
        echo "Error: missing $f. Run ./build.sh or ./quick-build.sh first." >&2
        exit 1
    fi
done

for cmd in xorriso mkfs.fat mmd mcopy; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "Error: $cmd not found. Install xorriso and mtools." >&2
        exit 1
    fi
done

TMP="$(mktemp -d -p "$ROOT_DIR")"
trap 'rm -rf "$TMP"' EXIT

# --- 1. EFI System Partition (FAT32) --------------------------------------
# Size: kernel + initramfs + 16 MB headroom (FAT32 needs >= ~33 MB anyway).
TOTAL_MB=$(( ($(stat -c%s "$KERNEL") + $(stat -c%s "$INITRD")) / 1024 / 1024 + 16 ))
[ "$TOTAL_MB" -lt 64 ] && TOTAL_MB=64

ESP="$TMP/esp.img"
dd if=/dev/zero of="$ESP" bs=1M count="$TOTAL_MB" status=none
mkfs.fat -F32 -n CRABOS "$ESP" >/dev/null
mmd -i "$ESP" ::/EFI ::/EFI/BOOT >/dev/null

# Firmware runs \EFI\BOOT\BOOTX64.EFI DIRECTLY, with no command line, and does
# NOT execute startup.nsh. So the kernel alone can't find its initrd. Wrap
# kernel + initrd + cmdline into a single Unified Kernel Image (UKI) instead.
UKI="$TMP/BOOTX64.EFI"
STUB=""
for s in /usr/lib/systemd/boot/efi/linuxx64.efi.stub /usr/lib/gummiboot/linuxx64.efi.stub; do
    [ -f "$s" ] && STUB="$s" && break
done

if command -v ukify >/dev/null 2>&1; then
    ukify build --linux="$KERNEL" --initrd="$INITRD" --cmdline="$CMDLINE" --output="$UKI" >/dev/null
elif [ -n "$STUB" ] && command -v objcopy >/dev/null 2>&1; then
    printf '%s' "$CMDLINE" > "$TMP/cmdline"
    OSREL=()
    [ -f /etc/os-release ] && OSREL=(--add-section .osrel=/etc/os-release --change-section-vma .osrel=0x20000)
    objcopy ${OSREL[@]+"${OSREL[@]}"} \
        --add-section .cmdline="$TMP/cmdline" --change-section-vma .cmdline=0x30000 \
        --add-section .linux="$KERNEL"        --change-section-vma .linux=0x2000000 \
        --add-section .initrd="$INITRD"       --change-section-vma .initrd=0x3000000 \
        "$STUB" "$UKI"
fi

if [ -f "$UKI" ]; then
    mcopy -i "$ESP" "$UKI" ::/EFI/BOOT/BOOTX64.EFI >/dev/null
else
    echo "WARNING: no ukify / systemd EFI stub found -> UEFI boot will NOT work without a" >&2
    echo "         bootloader (install systemd-ukify or systemd-boot-efi). BIOS boot is unaffected." >&2
    mcopy -i "$ESP" "$KERNEL" ::/EFI/BOOT/BOOTX64.EFI >/dev/null
    mcopy -i "$ESP" "$INITRD" ::/initramfs.cpio.gz >/dev/null
    # Only helps when the user starts it manually from the UEFI shell.
    printf 'fs0:\\EFI\\BOOT\\BOOTX64.EFI initrd=\\initramfs.cpio.gz %s\n' "$CMDLINE" > "$TMP/startup.nsh"
    mcopy -i "$ESP" "$TMP/startup.nsh" ::/startup.nsh >/dev/null
fi

# --- 2. ISO tree ----------------------------------------------------------
TREE="$TMP/iso"
mkdir -p "$TREE"
cp "$KERNEL" "$TREE/bzImage"
cp "$INITRD" "$TREE/initramfs.cpio.gz"
mv "$ESP" "$TREE/esp.img"

# --- 3. Optional BIOS boot via isolinux ----------------------------------
BIOS_ARGS=()
ISOHYBRID_MBR=()
ISOLINUX=""
for f in /usr/share/syslinux/isolinux.bin /usr/lib/syslinux/isolinux.bin /usr/lib/syslinux/bios/isolinux.bin /usr/lib/ISOLINUX/isolinux.bin; do
    [ -f "$f" ] && ISOLINUX="$f" && break
done

if [ -n "$ISOLINUX" ]; then
    SYSLINUX_DIR="$(dirname "$ISOLINUX")"
    cp "$ISOLINUX" "$TREE/isolinux.bin"
    for c32 in "$SYSLINUX_DIR/ldlinux.c32" /usr/lib/syslinux/modules/bios/ldlinux.c32; do
        if [ -f "$c32" ]; then cp "$c32" "$TREE/ldlinux.c32"; break; fi
    done

    for mbr in "$SYSLINUX_DIR/isohdpfx.bin" /usr/share/syslinux/isohdpfx.bin /usr/lib/syslinux/mbr/isohdpfx.bin /usr/lib/ISOLINUX/isohdpfx.bin; do
        if [ -f "$mbr" ]; then
            ISOHYBRID_MBR=(-isohybrid-mbr "$mbr")
            break
        fi
    done

    cat > "$TREE/isolinux.cfg" << CFG
default crabos
timeout 10
prompt 0
label crabos
  kernel /bzImage
  initrd /initramfs.cpio.gz
  append $CMDLINE
CFG
    BIOS_ARGS=(
        -b isolinux.bin
        -c boot.cat
        -no-emul-boot
        -boot-load-size 4
        -boot-info-table
        -eltorito-alt-boot
    )
else
    echo "Note: isolinux not found, building a UEFI-only ISO." >&2
fi

# --- 4. Build the ISO -----------------------------------------------------
# ${arr[@]+"${arr[@]}"}: empty arrays are "unbound" under set -u on bash < 4.4.
xorriso -as mkisofs \
    -o "$ISO" \
    -V CRABOS -J -r \
    ${ISOHYBRID_MBR[@]+"${ISOHYBRID_MBR[@]}"} \
    ${BIOS_ARGS[@]+"${BIOS_ARGS[@]}"} \
    -e esp.img -no-emul-boot \
    -isohybrid-gpt-basdat \
    "$TREE"

echo "ISO ready: $ISO"
