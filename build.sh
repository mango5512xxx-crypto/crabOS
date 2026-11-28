#!/usr/bin/env bash
set -euo pipefail

LINUX_VER="6.18.65"
MUSL_VER="1.2.6"
BUSYBOX_VER="1.38.0"

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
OUT="$ROOT_DIR/out"
MUSL_PREFIX="/usr/local/musl"
MUSL_SYSROOT="$ROOT_DIR/musl-out$MUSL_PREFIX"
ROOTFS="$ROOT_DIR/rootfs"   # generated here (rm -rf below): keep hand-written files in overlay/

mkdir -p "$OUT" "$ROOT_DIR/musl-out"
cd "$ROOT_DIR"

# Download to a temp file first: a failed wget must not leave a broken
# "present" tarball that the next run would happily skip.
fetch() {
    local file="$1" url="$2"
    [ -s "$file" ] && return 0
    rm -f "$file.part"
    wget -O "$file.part" "$url" || { rm -f "$file.part"; echo "Error: cannot download $url" >&2; exit 1; }
    mv "$file.part" "$file"
}

# 1. Sources (download only what is missing).
fetch "linux-$LINUX_VER.tar.xz"      "https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-$LINUX_VER.tar.xz"
fetch "musl-$MUSL_VER.tar.gz"        "https://musl.libc.org/releases/musl-$MUSL_VER.tar.gz"
fetch "busybox-$BUSYBOX_VER.tar.bz2" "https://busybox.net/downloads/busybox-$BUSYBOX_VER.tar.bz2"

# 2. musl (skip when the sysroot with musl-gcc.specs is already installed).
if [ ! -f "$MUSL_SYSROOT/lib/musl-gcc.specs" ]; then
    [ -d "musl-$MUSL_VER" ] || tar -xf "musl-$MUSL_VER.tar.gz"
    (cd "musl-$MUSL_VER" && \
        ./configure --prefix="$MUSL_PREFIX" && \
        make -j"$(nproc)" && \
        make DESTDIR="$ROOT_DIR/musl-out" install)
    sed -i "s|$MUSL_PREFIX|$MUSL_SYSROOT|g" "$MUSL_SYSROOT/lib/musl-gcc.specs"
fi

# 3. Kernel + headers.
[ -d "linux-$LINUX_VER" ] || tar -xf "linux-$LINUX_VER.tar.xz"
(
    cd "linux-$LINUX_VER"
    cp "$ROOT_DIR/configs/linux.config" .config
    make olddefconfig
    # Options the installer / boot flow relies on.
    for opt in BLK_DEV_INITRD DEVTMPFS EFI_STUB VFAT_FS; do
        grep -q "^CONFIG_$opt=y" .config || echo "WARNING: CONFIG_$opt is not =y in linux.config" >&2
    done
    grep -q '^CONFIG_EXT[24]_FS=[ym]' .config || echo "WARNING: neither ext2 nor ext4 is enabled" >&2
    grep -q '^CONFIG_CMDLINE_BOOL=y' .config || \
        echo "WARNING: no built-in CONFIG_CMDLINE; the installed system cannot find root (needs root=PARTUUID=4352424f-02 rootwait)" >&2
    make headers_install INSTALL_HDR_PATH="$MUSL_SYSROOT"
    make -j"$(nproc)" bzImage
    cp arch/x86/boot/bzImage "$OUT/bzImage"
)

# 4. BusyBox, linked statically against musl.
[ -d "busybox-$BUSYBOX_VER" ] || tar -xf "busybox-$BUSYBOX_VER.tar.bz2"
(
    cd "busybox-$BUSYBOX_VER"
    cp "$ROOT_DIR/configs/busybox.config" .config
    # 'tc' does not build against kernel >= 6.8 headers (CBQ was removed).
    sed -i 's/^CONFIG_TC=y/# CONFIG_TC is not set/' .config
    # BusyBox kconfig has no olddefconfig target. Feed answers via process
    # substitution: with "yes | make" pipefail sees yes die of SIGPIPE (141)
    # and set -e aborts the whole build.
    make oldconfig < <(yes '') >/dev/null
    MUSL_CC="gcc -specs=$MUSL_SYSROOT/lib/musl-gcc.specs"
    make -j"$(nproc)" CC="$MUSL_CC" EXTRA_CFLAGS="-isystem $MUSL_SYSROOT/include"
    rm -rf "$ROOTFS"
    make CONFIG_PREFIX="$ROOTFS" CC="$MUSL_CC" install
)

# 5. Assemble rootfs.tar.gz and initramfs, build the installer.
exec "$ROOT_DIR/quick-build.sh"
