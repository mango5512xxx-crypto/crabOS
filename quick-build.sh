#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
WORK="$ROOT_DIR/work"
OUT="$ROOT_DIR/out"
ROOTFS="$WORK/rootfs"
REPO_URL="https://github.com/mango5512xxx-crypto/crabOS.git"

DO_PUSH=0
if [ "${1:-}" = "push" ] || [ "${1:-}" = "git" ]; then
    DO_PUSH=1
fi

mkdir -p "$OUT" "$ROOT_DIR/overlay/bin"

# 1. Kernel: prefer the freshly built tree, fall back to an existing artifact.
BZIMAGE=""
for p in "$WORK"/linux-*/arch/x86/boot/bzImage "$ROOT_DIR"/linux-*/arch/x86/boot/bzImage "$OUT/bzImage"; do
    if [ -f "$p" ]; then
        BZIMAGE="$p"
        break
    fi
done
if [ -z "$BZIMAGE" ]; then
    echo "Error: bzImage not found. Run ./build.sh first."
    exit 1
fi
cp "$BZIMAGE" "$OUT/bzImage"

# 2. Installer: sources live in utilities/, with crab-install/ kept as a fallback.
INSTALL_SRC="$ROOT_DIR/utilities"
if [ ! -f "$INSTALL_SRC/go.mod" ] && [ ! -f "$INSTALL_SRC/Cargo.toml" ] && [ -d "$ROOT_DIR/crab-install" ]; then
    INSTALL_SRC="$ROOT_DIR/crab-install"
fi

if [ -f "$INSTALL_SRC/go.mod" ]; then
    echo "Building crab-install (Go)..."
    if ! command -v go >/dev/null 2>&1; then
        echo "Error: go not found. Install Go to build crab-install."
        exit 1
    fi
    (cd "$INSTALL_SRC" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$ROOT_DIR/overlay/bin/crab-install" .)
elif [ -f "$INSTALL_SRC/Cargo.toml" ]; then
    echo "Building crab-install (Rust)..."
    cargo build --release --target x86_64-unknown-linux-musl --manifest-path "$INSTALL_SRC/Cargo.toml"
    cp "$INSTALL_SRC/target/x86_64-unknown-linux-musl/release/crab-install" "$ROOT_DIR/overlay/bin/"
elif [ -f "$INSTALL_SRC/crab-install" ]; then
    cp "$INSTALL_SRC/crab-install" "$ROOT_DIR/overlay/bin/crab-install"
else
    echo "Warning: crab-install sources not found, skipping."
fi
if [ -f "$ROOT_DIR/overlay/bin/crab-install" ]; then
    chmod 755 "$ROOT_DIR/overlay/bin/crab-install"
fi

# 3. Assemble rootfs: base rootfs first, overlay wins on conflicts.
rm -rf "$ROOTFS"
mkdir -p "$ROOTFS"/{proc,sys,dev,etc,root,tmp,mnt,boot,run/crab}
cp -a "$ROOT_DIR/rootfs/." "$ROOTFS/"
cp -a "$ROOT_DIR/overlay/." "$ROOTFS/"
cp "$OUT/bzImage" "$ROOTFS/boot/bzImage"
if [ -f "$ROOTFS/init" ]; then
    chmod 755 "$ROOTFS/init"
fi
if [ -f "$ROOTFS/etc/shadow" ]; then
    chmod 640 "$ROOTFS/etc/shadow"
fi

echo "Packing rootfs.tar.gz..."
tar -czf "$ROOTFS/run/crab/rootfs.tar.gz" -C "$ROOTFS" --owner=0 --group=0 --exclude='./run/crab' .

echo "Packing initramfs..."
(cd "$ROOTFS" && find . | cpio -H newc -o --quiet -R 0:0 | gzip -9 > "$OUT/initramfs.cpio.gz")

if [ "$DO_PUSH" = "1" ]; then
    echo "Pushing to GitHub..."
    exec "$ROOT_DIR/git-push.sh"
fi

echo "Quick build complete. Run ./run.sh"
