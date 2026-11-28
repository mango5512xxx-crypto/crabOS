#!/usr/bin/env bash
# Run from ~/crabOS on the Fedora host:
#   sudo dnf install kbd terminus-fonts-console
#   ./add-cyrillic.sh && ./build.sh && ./build-iso.sh
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
KB=/usr/lib/kbd
OV="$ROOT_DIR/overlay"

command -v loadkeys >/dev/null || { echo "Error: loadkeys not found. sudo dnf install kbd" >&2; exit 1; }
[ -d "$KB/consolefonts" ] || { echo "Error: $KB/consolefonts not found. sudo dnf install kbd terminus-fonts-console" >&2; exit 1; }

# find_in DIR NAME...  -> first existing file DIR/**/NAME(.gz etc.)
find_in() {
    local dir="$1" n f; shift
    for n in "$@"; do
        f="$(find "$dir" -name "$n" -o -name "$n.*" 2>/dev/null | head -n1 || true)"
        [ -n "$f" ] && { echo "$f"; return 0; }
    done
    return 1
}

mkdir -p "$OV/usr/share/consolefonts" "$OV/usr/share/keymaps" "$OV/usr/sbin"

# 1. Console font with Russian + Ukrainian (ґ є і ї) glyphs.
FONT="$(find_in "$KB/consolefonts" ter-v16n.psf UniCyr_8x16.psf LatArCyrHeb-16.psfu cyr-sun16.psfu)" \
    || { echo "Error: no Cyrillic console font found" >&2; exit 1; }
echo "Font: $FONT"
case "$FONT" in
    *.gz) zcat "$FONT" > "$OV/usr/share/consolefonts/cyr.psf" ;;
    *)    cp "$FONT" "$OV/usr/share/consolefonts/cyr.psf" ;;
esac

# 2. Binary keymaps for BusyBox loadkmap (Unicode mode).
mkmap() {  # name candidates...
    local name="$1" f; shift
    f="$(find_in "$KB/keymaps" "$@")" || { echo "Warning: no keymap for $name" >&2; return 0; }
    echo "Keymap $name: $f"
    loadkeys -u -b "$f" > "$OV/usr/share/keymaps/$name.bmap"
}
mkmap us us
mkmap ru ruwin_alt_sh-UTF-8 ruwin_cplk-UTF-8 ruwin_ct_sh-UTF-8 ru
mkmap ua ua-utf ua-utf-ws ua

# 3. Helper: kb [us|ru|ua]  (UTF-8 console + font + keymap)
cat > "$OV/usr/sbin/kb" <<'EOS'
#!/bin/sh
# Usage: kb [us|ru|ua]
L="${1:-us}"
i=0
while [ ! -e /dev/tty0 ] && [ "$i" -lt 20 ]; do sleep 1; i=$((i+1)); done
printf '\033%%G' > /dev/tty0
kbd_mode -u -C /dev/tty0
setfont /usr/share/consolefonts/cyr.psf -C /dev/tty0
if [ -f "/usr/share/keymaps/$L.bmap" ]; then
    loadkmap < "/usr/share/keymaps/$L.bmap"
else
    echo "kb: unknown layout '$L' (try: us ru ua)" >&2
fi
EOS
chmod 755 "$OV/usr/sbin/kb"

# 4. Run it at boot (background; waits for /dev/tty0 itself).
if [ -f "$OV/init" ]; then
    grep -q '/usr/sbin/kb' "$OV/init" || sed -i '1a (/usr/sbin/kb us >/dev/null 2>&1 \&)' "$OV/init"
else
    echo "Warning: overlay/init not found, add this line to your init manually:" >&2
    echo "  (/usr/sbin/kb us >/dev/null 2>&1 &)" >&2
fi

# 5. BusyBox applets needed for the above.
BB="$ROOT_DIR/configs/busybox.config"
for opt in SETFONT LOADKMAP KBD_MODE; do
    sed -i "/^# CONFIG_$opt is not set/d; /^CONFIG_$opt=/d" "$BB"
    echo "CONFIG_$opt=y" >> "$BB"
done

# 6. The installer prints emoji; the Linux console can't draw them.
for f in "$ROOT_DIR"/utilities/main.go "$ROOT_DIR"/crab-install/main.go; do
    [ -f "$f" ] && sed -i 's/🦀 //g; s/⏳ //g; s/✅ //g; s/⚠️ //g' "$f"
done

echo "Done. Now: ./build.sh && ./build-iso.sh"
