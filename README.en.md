# crabOS 🦀

[Русский](README.md) | **English**

A minimal Linux system: Linux kernel 6.18.65 + musl 1.2.6 + statically linked BusyBox 1.38.0.
It boots from an initramfs (live system), ships an interactive installer, `crab-install` (Go),
and the `apk` package manager using the Alpine Linux v3.23 repositories.

> **Status: 0.1.** x86_64 and UEFI only. Tested in VirtualBox and QEMU; not tested on real hardware yet.

## Features

- live system from an ISO (UEFI; BIOS via isolinux if it is installed at build time);
- `crab-install`: partitioning, formatting, copying the system, booting through the EFI stub;
- networking comes up automatically (DHCP); `apk update && apk add ...` works out of the box;
- UTF-8 console with a Cyrillic font and `us` / `ru` / `ua` layouts (the `kb` command);
- local X11 via `crab-x` (experimental).

## Repository layout

| Path | Purpose |
|------|---------|
| `configs/` | kernel (`linux.config`) and BusyBox (`busybox.config`) configs |
| `overlay/` | your files layered on top of the rootfs (`init`, `etc/`, `usr/sbin/` ...) |
| `utilities/` | installer sources (`main.go`, `go.mod`) and `crabfetch.c` |
| `rootfs/` | **generated** by `build.sh` (BusyBox install); do not edit by hand |
| `out/`, `work/` | build artifacts (`bzImage`, `initramfs.cpio.gz`); not tracked by git |

Put everything that should end up in the system into `overlay/`.

## Building

```bash
./build.sh         # full build from source (kernel, musl, BusyBox, image)
./quick-build.sh   # rebuild installer, rootfs and initramfs from already built parts
./build-iso.sh     # build crabos.iso (UEFI + optional BIOS)
./run.sh           # live system in QEMU (creates a 4 GB test-disk.img)
./run.sh disk      # boot the installed system from test-disk.img (UEFI, OVMF)
./git-push.sh      # commit and push to GitHub (same as: ./quick-build.sh push)
```

`build-iso.sh` bundles the kernel, initramfs and command line into one UKI
(Unified Kernel Image) using `ukify` or `objcopy` + the `systemd` EFI stub, because
UEFI firmware runs `BOOTX64.EFI` without any arguments. Without `ukify` or the stub the
script warns that UEFI boot will not work. BIOS boot needs `isolinux.bin` (the `syslinux` package).

`git-push.sh` uses the Git credentials you already have: if a private SSH key exists it uses
the SSH URL, otherwise HTTPS. Kernel, musl and BusyBox sources are listed in `.gitignore`.
Repository: `https://github.com/mango5512xxx-crypto/crabOS.git`.

### Host dependencies (Fedora)

```bash
sudo dnf install gcc make wget cpio tar flex bison bc perl diffutils \
    elfutils-libelf-devel openssl-devel ncurses-devel \
    golang qemu-system-x86 edk2-ovmf \
    xorriso mtools dosfstools syslinux systemd-ukify systemd-boot-unsigned \
    kbd terminus-fonts-console
```

## Installing to disk

`crab-install` is available in the live system. It **completely erases the selected disk** and:

- writes the MBR itself, without `fdisk`: partition 1 is EFI (`0xEF`, 512 MiB, FAT32, label `CRABBOOT`),
  partition 2 is root (`0x83`, ext2, label `CRABROOT`), with a fixed disk signature so the
  PARTUUID is known in advance (`4352424f-02`); old GPT data and signatures are wiped;
- unpacks `rootfs.tar.gz` (owners, modes, setuid bits, device nodes, links);
- installs the kernel as `EFI/BOOT/BOOTX64.EFI` (EFI stub); no separate bootloader is needed;
- writes `/etc/fstab`, the hostname and (optionally) the root password.

**Important:** when booted via `\EFI\BOOT\BOOTX64.EFI` the kernel gets no command line
from the firmware, so it must be built into the kernel (`configs/linux.config`):

```
CONFIG_CMDLINE_BOOL=y
CONFIG_CMDLINE="root=PARTUUID=4352424f-02 rootwait rw init=/init console=ttyS0 console=tty0"
```

The installer also writes `startup.nsh` and, if `efibootmgr` exists in the live system,
creates a UEFI boot entry with the same command line.

### Limitations

- x86_64 + UEFI only; Secure Boot must be off (the image is unsigned);
- MBR partition table: disks larger than 2 TiB are only partly used;
- the whole disk goes to crabOS; dual boot is not supported;
- the live medium is not mounted, so the installer cannot tell it apart from the target disk. Choose the disk carefully.

## Testing in VirtualBox

1. Create a VM: Linux 64-bit, **≥ 1 GB RAM**, **EFI enabled**, Secure Boot off, a SATA disk ≥ 2 GB, and `crabos.iso` in the optical drive.
2. (Optional) Serial → COM1 → "Raw File" → `/home/<user>/com1.txt`: the kernel logs to `ttyS0`.
3. Boot the ISO, run `crab-install`, wait for it to finish.
4. **Eject the ISO** (Devices → Optical Drives → Remove disk) and reboot from the disk.

If the VM boots an old system instead of the ISO, press **Esc** at the logo and pick the CD-ROM in the Boot Manager.

## Testing in QEMU

```bash
./run.sh          # live + an empty test-disk.img
# inside: crab-install
./run.sh disk     # boot the installed system through UEFI
```

Automated check (install + UEFI boot): `./test-install.sh`.

## Packages (apk)

The Alpine v3.23 repositories (`main`, `community`) are set in `/etc/apk/repositories`:

```sh
apk update
apk add htop
```

Do not upgrade the `busybox` package from Alpine: it replaces the system BusyBox, which may
lack applets you rely on (for example `cttyhack`). `init` starts the shell with a fallback, but it is best avoided.

## Console and keyboard layouts

The console runs in UTF-8 with the Terminus font (Cyrillic, including `ґ є і ї`).
Switch the layout with:

```sh
kb us    # English (default)
kb ru    # Russian
kb ua    # Ukrainian
```

## Graphics (X11, experimental)

```sh
apk add eudev xorg-server xf86-input-libinput
crab-x
```

`crab-x` prepares the environment (`HOME`, `/etc/hosts`, `udevd`) and starts `startx` on a real
virtual terminal through `openvt`. The kernel needs DRM (simpledrm/vmwgfx), evdev and VT;
BusyBox needs `openvt` and `chvt`.

## Troubleshooting

| Symptom | Cause and fix |
|---------|---------------|
| `Kernel panic ... Attempted to kill init` | `init` failed to start a shell; it runs the shell in a loop with a fallback. Do not replace BusyBox with the Alpine package |
| `VFS: Unable to mount root fs` | missing `CONFIG_CMDLINE` with `root=PARTUUID=4352424f-02`, or the kernel lacks SATA (`CONFIG_SATA_AHCI=y`) |
| Black screen after the bootloader | missing `SYSFB_SIMPLEFB` / `DRM_SIMPLEDRM` / `FRAMEBUFFER_CONSOLE`; check the COM1 log |
| ISO does not boot under UEFI | the UKI was not built: install `systemd-ukify` / `systemd-boot-unsigned`; `bzImage` must be < 16 MiB |
| `apk`: `DNS: transient error` | network is down: `udhcpc -i eth0`, then check `/etc/resolv.conf` |
| `crab-install`: no disks | the VM has no hard disk, or the kernel lacks the controller driver |

## License

Add a project license (for example MIT) as `LICENSE`. The components (Linux, musl, BusyBox) are distributed under their own licenses.
