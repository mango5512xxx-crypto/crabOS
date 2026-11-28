# crabOS

Минималистичная Linux-система: ядро Linux 6.18.65 + musl 1.2.6 + статический BusyBox 1.38.0.
Загружается с initramfs, содержит интерактивный установщик `crab-install`.

## Сборка

```bash
./build.sh         # полная сборка из исходников (ядро, musl, BusyBox, образ)
./quick-build.sh   # пересобрать только установщик и initramfs из уже собранных частей
./run.sh           # загрузить live-систему в QEMU (BIOS/serial console)
./build-iso.sh     # собрать crabos.iso из уже собранных артефактов (UEFI)
./git-push.sh      # закоммитить и запушить репозиторий на GitHub
```

`build-iso.sh` использует `out/bzImage` и `out/initramfs.cpio.gz`, при необходимости
пересобирает ядро со встроенным initramfs (`out/bzImage-iso`) и делает загрузочный
UEFI-ISO с El Torito FAT12-образом. Для BIOS-загрузки нужен `isolinux.bin`.

`git-push.sh` использует уже настроенные учётные данные Git и не запрашивает пароль:
если есть SSH-ключ, берётся SSH-URL, иначе HTTPS (токен/credential helper).
Репозиторий: `https://github.com/mango5512xxx-crypto/crabOS.git`.
Вызов `./quick-build.sh --push` делает то же самое.

## Установка на диск

В live-системе доступен `/bin/crab-install`. Установщик:

- создаёт MBR: EFI-раздел 512 МБ (тип `0xef`) + root-раздел с метками
  `CRABBOOT` / `CRABROOT`, и записывает фиксированную сигнатуру MBR;
- распаковывает `rootfs.tar.gz` и копирует ядро на EFI-раздел;
- ставит ядро по стандартному EFI-пути `EFI/BOOT/BOOTX64.EFI` (используется
  встроенный `CONFIG_EFI_STUB` и командная строка
  `root=PARTUUID=4352424f-02 rw init=/init`);
- отдельный загрузчик (syslinux/extlinux) не нужен.

Автоматическая проверка (установка + загрузка через UEFI):

```bash
./test-install.sh
```

Ручная проверка:

```bash
truncate -s 4G test-disk.img

# 1. Загрузиться в live и выполнить crab-install
qemu-system-x86_64 -m 512M \
  -kernel out/bzImage -initrd out/initramfs.cpio.gz \
  -drive file=test-disk.img,format=raw -nographic \
  -append "console=ttyS0 rdinit=/init"

# 2. Загрузить установленную систему через UEFI (OVMF)
qemu-system-x86_64 -m 512M -drive file=test-disk.img,format=raw \
  -bios /usr/share/OVMF/OVMF_CODE.fd -nographic
```

## Зависимости хост-системы

`gcc`, `make`, `wget`, `cpio`, `tar`, `qemu-system-x86_64`, `go` (для сборки
установщика) и OVMF (для EFI-загрузки установленной системы).
