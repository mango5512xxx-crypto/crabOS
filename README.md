# crabOS 🦀

**Русский** | [English](README.en.md)

Минималистичная Linux-система: ядро Linux 6.18.65 + musl 1.2.6 + статический BusyBox 1.38.0.
Загружается с initramfs (live), содержит интерактивный установщик `crab-install` (Go)
и пакетный менеджер `apk` с репозиториями Alpine Linux v3.23.

> **Статус: 0.1.** Только x86_64 и UEFI. Проверено в VirtualBox и QEMU, на реальном железе не тестировалось.

## Возможности

- live-система из ISO (UEFI; BIOS через isolinux, если он установлен при сборке);
- установщик `crab-install`: разметка диска, форматирование, копирование системы, загрузка через EFI stub;
- сеть поднимается автоматически (DHCP), `apk update && apk add ...` работает из коробки;
- консоль в UTF-8 с кириллическим шрифтом, раскладки `us` / `ru` / `ua` (команда `kb`);
- локальный запуск X11 командой `crab-x` (экспериментально).

## Структура репозитория

| Путь | Назначение |
|------|------------|
| `configs/` | конфиги ядра (`linux.config`) и BusyBox (`busybox.config`) |
| `overlay/` | ваши файлы поверх rootfs (`init`, `etc/`, `usr/sbin/` ...) |
| `utilities/` | исходники установщика (`main.go`, `go.mod`) и `crabfetch.c` |
| `rootfs/` | **генерируется** `build.sh` (установка BusyBox); руками не править |
| `out/`, `work/` | артефакты сборки (`bzImage`, `initramfs.cpio.gz`), в git не попадают |

Всё, что должно оказаться в системе, кладите в `overlay/`.

## Сборка

```bash
./build.sh         # полная сборка из исходников (ядро, musl, BusyBox, образ)
./quick-build.sh   # пересобрать установщик, rootfs и initramfs из уже собранных частей
./build-iso.sh     # собрать crabos.iso (UEFI + опционально BIOS)
./run.sh           # live-система в QEMU (создаёт test-disk.img на 4 ГБ)
./run.sh disk      # загрузить установленную систему из test-disk.img (UEFI, OVMF)
./git-push.sh      # закоммитить и запушить на GitHub (то же: ./quick-build.sh push)
```

`build-iso.sh` кладёт ядро, initramfs и командную строку в один образ UKI
(Unified Kernel Image) через `ukify` или `objcopy` + EFI-stub `systemd`, потому что
UEFI запускает `BOOTX64.EFI` без параметров. Без `ukify`/stub скрипт предупредит,
что UEFI-загрузка работать не будет. Для BIOS-загрузки нужен `isolinux.bin` (пакет `syslinux`).

`git-push.sh` использует уже настроенные учётные данные Git: при наличии приватного
SSH-ключа берётся SSH-URL, иначе HTTPS. Исходники ядра, musl и BusyBox в `.gitignore`.
Репозиторий: `https://github.com/mango5512xxx-crypto/crabOS.git`.

### Зависимости хост-системы (Fedora)

```bash
sudo dnf install gcc make wget cpio tar flex bison bc perl diffutils \
    elfutils-libelf-devel openssl-devel ncurses-devel \
    golang qemu-system-x86 edk2-ovmf \
    xorriso mtools dosfstools syslinux systemd-ukify systemd-boot-unsigned \
    kbd terminus-fonts-console
```

## Установка на диск

В live-системе доступен `crab-install`. Он **полностью стирает выбранный диск** и:

- пишет MBR сам, без `fdisk`: раздел 1 — EFI (`0xEF`, 512 МиБ, FAT32, метка `CRABBOOT`),
  раздел 2 — root (`0x83`, ext2, метка `CRABROOT`), и фиксирует сигнатуру диска, чтобы
  PARTUUID был известен заранее (`4352424f-02`); старые GPT/сигнатуры затираются;
- распаковывает `rootfs.tar.gz` (владельцы, права, setuid, узлы устройств, ссылки);
- ставит ядро как `EFI/BOOT/BOOTX64.EFI` (EFI stub), отдельный загрузчик не нужен;
- задаёт `/etc/fstab`, имя хоста и (по желанию) пароль root.

**Важно:** ядро не получает командную строку от прошивки при загрузке по пути
`\EFI\BOOT\BOOTX64.EFI`, поэтому она должна быть вшита в ядро (`configs/linux.config`):

```
CONFIG_CMDLINE_BOOL=y
CONFIG_CMDLINE="root=PARTUUID=4352424f-02 rootwait rw init=/init console=ttyS0 console=tty0"
```

Установщик дополнительно пишет `startup.nsh` и, если в live-системе есть `efibootmgr`,
создаёт запись UEFI с этой же командной строкой.

### Ограничения

- только x86_64 + UEFI; Secure Boot должен быть выключен (образ не подписан);
- таблица разделов MBR: диски больше 2 ТиБ используются не полностью;
- диск целиком отдаётся crabOS, соседние системы не поддерживаются;
- в live-системе носитель не смонтирован, поэтому установщик не отличит его от целевого диска — выбирайте диск внимательно.

## Проверка в VirtualBox

1. Создайте VM: Linux 64-bit, **≥ 1 ГБ RAM**, **EFI включён**, Secure Boot выключен, SATA-диск ≥ 2 ГБ, в оптическом приводе `crabos.iso`.
2. (По желанию) Serial → COM1 → «Перенаправлен в файл» → `/home/<user>/com1.txt`: ядро пишет лог в `ttyS0`.
3. Загрузитесь с ISO, запустите `crab-install`, дождитесь завершения.
4. **Извлеките ISO** (Устройства → Оптические диски → Извлечь диск) и перезагрузитесь с диска.

Если VM грузит старую систему вместо ISO, нажмите **Esc** при логотипе и выберите CD-ROM в Boot Manager.

## Проверка в QEMU

```bash
./run.sh          # live + пустой test-disk.img
# внутри: crab-install
./run.sh disk     # загрузка установленной системы через UEFI
```

Автоматическая проверка (установка + загрузка через UEFI): `./test-install.sh`.

## Пакеты (apk)

Репозитории Alpine v3.23 (`main`, `community`) прописаны в `/etc/apk/repositories`:

```sh
apk update
apk add htop
```

Не обновляйте пакет `busybox` из Alpine: он заменит системный BusyBox, в котором
может не быть нужных апплетов (например, `cttyhack`). `init` запускает шелл с запасным вариантом, но лучше этого не делать.

## Консоль и раскладки

Консоль работает в UTF-8, шрифт Terminus (кириллица, включая `ґ є і ї`).
Раскладка меняется командой:

```sh
kb us    # английская (по умолчанию)
kb ru    # русская
kb ua    # украинская
```

## Графика (X11, экспериментально)

```sh
apk add eudev xorg-server xf86-input-libinput
crab-x
```

`crab-x` готовит окружение (`HOME`, `/etc/hosts`, `udevd`) и запускает `startx` на
настоящем виртуальном терминале через `openvt`. В ядре должны быть DRM (simpledrm/vmwgfx),
evdev и VT; в BusyBox — `openvt`, `chvt`.

## Частые проблемы

| Симптом | Причина и решение |
|---------|-------------------|
| `Kernel panic ... Attempted to kill init` | `init` не смог запустить шелл; шелл запускается циклом с запасным вариантом, не заменяйте BusyBox пакетом Alpine |
| `VFS: Unable to mount root fs` | нет `CONFIG_CMDLINE` с `root=PARTUUID=4352424f-02` или ядро не видит SATA (`CONFIG_SATA_AHCI=y`) |
| Чёрный экран после загрузчика | нет `SYSFB_SIMPLEFB`/`DRM_SIMPLEDRM`/`FRAMEBUFFER_CONSOLE`; смотрите лог на COM1 |
| ISO не грузится в UEFI | не собрался UKI: установите `systemd-ukify` / `systemd-boot-unsigned`; `bzImage` должен быть < 16 МиБ |
| `apk`: `DNS: transient error` | сеть не поднялась: `udhcpc -i eth0`, затем проверьте `/etc/resolv.conf` |
| `crab-install`: нет дисков | у VM нет жёсткого диска или в ядре нет драйвера контроллера |

## Лицензия

Укажите лицензию проекта (например, MIT) в файле `LICENSE`. Компоненты (Linux, musl, BusyBox) распространяются под своими лицензиями.
