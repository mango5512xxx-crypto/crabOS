#!/usr/bin/env bash
set -euo pipefail

LINUX_VER="6.18.65"
MUSL_VER="1.2.6"
BUSYBOX_VER="1.38.0"

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
OUT="$ROOT_DIR/out"
MUSL_PREFIX="/usr/local/musl"
MUSL_SYSROOT="$ROOT_DIR/musl-out$MUSL_PREFIX"
ROOTFS="$ROOT_DIR/rootfs"

mkdir -p "$OUT" "$ROOT_DIR/musl-out"
cd "$ROOT_DIR"

# 1. Sources (download only what is missing).
[ -f "linux-$LINUX_VER.tar.xz" ] || \
    wget -O "linux-$LINUX_VER.tar.xz" "https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-$LINUX_VER.tar.xz"
[ -f "musl-$MUSL_VER.tar.gz" ] || \
    wget -O "musl-$MUSL_VER.tar.gz" "https://musl.libc.org/releases/musl-$MUSL_VER.tar.gz"
[ -f "busybox-$BUSYBOX_VER.tar.bz2" ] || \
    wget -O "busybox-$BUSYBOX_VER.tar.bz2" "https://busybox.net/downloads/busybox-$BUSYBOX_VER.tar.bz2"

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
    make headers_install INSTALL_HDR_PATH="$MUSL_SYSROOT"
    make -j"$(nproc)" bzImage
    cp arch/x86/boot/bzImage "$OUT/bzImage"
)

# 4. BusyBox, linked statically against musl.
[ -d "busybox-$BUSYBOX_VER" ] || tar -xf "busybox-$BUSYBOX_VER.tar.bz2"
(
    cd "busybox-$BUSYBOX_VER"
    cp "$ROOT_DIR/configs/busybox.config" .config
    # BusyBox kconfig has no olddefconfig target.
    yes '' | make oldconfig >/dev/null
    MUSL_CC="gcc -specs=$MUSL_SYSROOT/lib/musl-gcc.specs"
    make -j"$(nproc)" CC="$MUSL_CC" EXTRA_CFLAGS="-isystem $MUSL_SYSROOT/include"
    rm -rf "$ROOTFS"
    make CONFIG_PREFIX="$ROOTFS" CC="$MUSL_CC" install
)

# 5. Assemble rootfs.tar.gz and initramfs, build the installer.
exec "$ROOT_DIR/quick-build.sh"
