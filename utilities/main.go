//go:build linux

package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	rootfsPath = "/run/crab/rootfs.tar.gz"

	// MBR disk signature -> PARTUUID of partition N is "4352424f-0N".
	mbrSignature = 0x4352424f
	rootArgs     = "root=PARTUUID=4352424f-02 rootwait rw"

	sectorSize  = 512
	espStart    = 2048              // 1 MiB alignment
	espSectors  = 512 * 1024 * 2    // 512 MiB
	rootStart   = espStart + espSectors
	minDiskSect = 2 * 1024 * 1024   // 1 GiB total
	blkrrpart   = 0x125F            // ioctl BLKRRPART
)

type texts struct {
	welcome          string
	needRoot         string
	noDisks          string
	chooseDisk       string
	confirmWipe      string
	cancelled        string
	partitioning     string
	partsTimeout     string
	formatting       string
	mounting         string
	copying          string
	rootfsMissing    string
	unpackFail       string
	fstabGen         string
	writeFail        string
	hostnamePrompt   string
	askPassword      string
	passwordPrompt   string
	passwordConfirm  string
	passwordMismatch string
	passwordFail     string
	bootloader       string
	efiFail          string
	kernelMissing    string
	cmdFail          string
	invalidChoice    string
	done             string
	diskBusy         string
	diskTooSmall     string
	unmounting       string
}

var en = texts{
	"🦀 Welcome to Crab Install (crabOS edition)!",
	"crab-install must be run as root.",
	"No suitable block devices found in /sys/block.",
	"Select disk to install",
	"WARNING! Disk %s will be COMPLETELY ERASED. Continue?",
	"Installation cancelled.",
	"⏳ Partitioning disk...",
	"Partition device nodes did not appear in time.",
	"⏳ Formatting partitions...",
	"⏳ Mounting...",
	"⏳ Copying local rootfs...",
	"File %s not found!",
	"failed to unpack rootfs",
	"⏳ Generating /etc/fstab...",
	"failed to write file",
	"Hostname",
	"Set root password?",
	"Root password: ",
	"Confirm password: ",
	"Passwords do not match, try again.",
	"⚠️ Could not set root password (chpasswd missing in rootfs?).",
	"⏳ Setting up EFI boot (kernel EFI stub)...",
	"failed to set up EFI boot",
	"boot/bzImage (the kernel) is missing in the rootfs archive.",
	"%s failed: %s",
	"Invalid choice, try again.",
	"\n✅ crabOS installation complete! Reboot the system.",
	"Disk %s is in use (it has mounted partitions). Is it the installation medium? Aborting.",
	"Disk %s is too small (at least 1 GiB required).",
	"⏳ Syncing and unmounting...",
}

var ru = texts{
	"🦀 Добро пожаловать в Crab Install (crabOS edition)!",
	"crab-install должен запускаться от имени root.",
	"Не найдено подходящих блочных устройств (/sys/block).",
	"Выберите диск для установки",
	"ВНИМАНИЕ! Диск %s будет ПОЛНОСТЬЮ СТЁРТ. Продолжить?",
	"Установка отменена.",
	"⏳ Разметка диска...",
	"Устройства разделов не появились вовремя.",
	"⏳ Форматирование разделов...",
	"⏳ Монтирование...",
	"⏳ Копирование локального rootfs...",
	"Файл %s не найден!",
	"ошибка распаковки rootfs",
	"⏳ Генерация /etc/fstab...",
	"не удалось записать файл",
	"Имя хоста",
	"Задать пароль root?",
	"Пароль root: ",
	"Повторите пароль: ",
	"Пароли не совпадают, попробуйте ещё раз.",
	"⚠️ Не удалось задать пароль root (нет chpasswd в rootfs?).",
	"⏳ Настройка EFI-загрузки (EFI stub ядра)...",
	"не удалось настроить EFI-загрузку",
	"В архиве rootfs нет boot/bzImage (ядра).",
	"ошибка выполнения %s: %s",
	"Неверный выбор, попробуйте ещё раз.",
	"\n✅ Установка crabOS завершена! Перезагрузите систему.",
	"Диск %s используется (есть смонтированные разделы). Не установочный ли это носитель? Прерываю.",
	"Диск %s слишком мал (нужно минимум 1 ГиБ).",
	"⏳ Синхронизация и размонтирование...",
}

var uk = texts{
	"🦀 Ласкаво просимо до Crab Install (crabOS edition)!",
	"crab-install потрібно запускати від імені root.",
	"Не знайдено відповідних блокових пристроїв (/sys/block).",
	"Оберіть диск для встановлення",
	"УВАГА! Диск %s буде ПОВНІСТЮ СТЕРТО. Продовжити?",
	"Встановлення скасовано.",
	"⏳ Розмітка диска...",
	"Пристрої розділів не з'явилися вчасно.",
	"⏳ Форматування розділів...",
	"⏳ Монтування...",
	"⏳ Копіювання локального rootfs...",
	"Файл %s не знайдено!",
	"помилка розпакування rootfs",
	"⏳ Генерація /etc/fstab...",
	"не вдалося записати файл",
	"Ім'я хоста",
	"Задати пароль root?",
	"Пароль root: ",
	"Повторіть пароль: ",
	"Паролі не збігаються, спробуйте ще раз.",
	"⚠️ Не вдалося задати пароль root (немає chpasswd у rootfs?).",
	"⏳ Налаштування EFI-завантаження (EFI stub ядра)...",
	"не вдалося налаштувати EFI-завантаження",
	"В архіві rootfs немає boot/bzImage (ядра).",
	"помилка виконання %s: %s",
	"Невірний вибір, спробуйте ще раз.",
	"\n✅ Встановлення crabOS завершено! Перезавантажте систему.",
	"Диск %s використовується (є змонтовані розділи). Чи не це інсталяційний носій? Припиняю.",
	"Диск %s замалий (потрібно щонайменше 1 ГіБ).",
	"⏳ Синхронізація та розмонтування...",
}

var t = en
var reader = bufio.NewReader(os.Stdin)

type disk struct {
	name    string
	label   string
	sectors uint64
}

func main() {
	if err := install(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func install() (retErr error) {
	fmt.Println("🦀 Crab Install")
	idx := choose("Language / Язык / Мова", []string{"English", "Русский", "Українська"}, 0)
	switch idx {
	case 1:
		t = ru
	case 2:
		t = uk
	}
	fmt.Println(t.welcome)
	if os.Geteuid() != 0 {
		return errors.New(t.needRoot)
	}

	// Validate everything we can BEFORE touching the disk.
	if !fileExists(rootfsPath) {
		return fmt.Errorf(t.rootfsMissing, rootfsPath)
	}
	if ok, err := archiveHasKernel(rootfsPath); err != nil {
		return fmt.Errorf("%s: %w", t.unpackFail, err)
	} else if !ok {
		return errors.New(t.kernelMissing)
	}

	disks, err := getDisks()
	if err != nil {
		return err
	}
	if len(disks) == 0 {
		return errors.New(t.noDisks)
	}
	labels := make([]string, len(disks))
	for i, d := range disks {
		labels[i] = d.label
	}
	sel := choose(t.chooseDisk, labels, 0)
	d := disks[sel]
	diskPath := "/dev/" + d.name
	if d.sectors < minDiskSect {
		return fmt.Errorf(t.diskTooSmall, diskPath)
	}
	if diskInUse(d.name) {
		return fmt.Errorf(t.diskBusy, diskPath)
	}
	if !confirm(fmt.Sprintf(t.confirmWipe, diskPath), false) {
		fmt.Println(t.cancelled)
		return nil
	}
	hostname := ask(t.hostnamePrompt, "crabos")
	pass := ""
	if confirm(t.askPassword, true) {
		pass = password(t.passwordPrompt, t.passwordConfirm)
	}

	fmt.Println(t.partitioning)
	if err := partitionDisk(diskPath, d.sectors); err != nil {
		return err
	}
	bootPart, rootPart := partitionNames(diskPath)
	if err := waitPartitions(bootPart, rootPart); err != nil {
		return err
	}

	fmt.Println(t.formatting)
	if err := run("mkfs.vfat", "-F", "32", "-n", "CRABBOOT", bootPart); err != nil {
		return err
	}
	if err := run("mkfs.ext2", "-F", "-L", "CRABROOT", rootPart); err != nil {
		return err
	}

	fmt.Println(t.mounting)
	var mounted []string
	unmountAll := func() error {
		syscall.Sync()
		var first error
		for i := len(mounted) - 1; i >= 0; i-- {
			var err error
			for try := 0; try < 10; try++ {
				if err = syscall.Unmount(mounted[i], 0); err == nil {
					break
				}
				time.Sleep(200 * time.Millisecond)
			}
			if err != nil && first == nil {
				first = fmt.Errorf("umount %s: %w", mounted[i], err)
			}
		}
		mounted = nil
		return first
	}
	defer unmountAll() // safety net for error paths; no-op after a clean unmount

	mountFS := func(src, dst, fstype, data string) error {
		if err := os.MkdirAll(dst, 0755); err != nil {
			return err
		}
		if err := syscall.Mount(src, dst, fstype, 0, data); err != nil {
			return fmt.Errorf("mount %s -> %s: %w", src, dst, err)
		}
		mounted = append(mounted, dst)
		return nil
	}
	if err := mountFS(rootPart, "/mnt", "ext2", ""); err != nil {
		// ext4 driver can mount ext2 as well; some kernels only ship that one.
		if err2 := mountFS(rootPart, "/mnt", "ext4", ""); err2 != nil {
			return err
		}
	}
	// "quiet": FAT can't hold owners/modes, silently ignore chown/chmod.
	if err := mountFS(bootPart, "/mnt/boot", "vfat", "quiet"); err != nil {
		return err
	}

	fmt.Println(t.copying)
	if err := extractRootfs(rootfsPath, "/mnt"); err != nil {
		return fmt.Errorf("%s: %w", t.unpackFail, err)
	}

	fmt.Println(t.fstabGen)
	if err := generateFstab(); err != nil {
		return err
	}
	if err := os.WriteFile("/mnt/etc/hostname", []byte(hostname+"\n"), 0644); err != nil {
		return fmt.Errorf("%s: %w", t.writeFail, err)
	}
	if pass != "" {
		if err := runStdin("chroot", []string{"/mnt", "chpasswd"}, "root:"+pass+"\n"); err != nil {
			fmt.Println(t.passwordFail)
		}
	}

	fmt.Println(t.bootloader)
	if err := setupEFI(diskPath); err != nil {
		return err
	}

	fmt.Println(t.unmounting)
	if err := unmountAll(); err != nil {
		return err
	}
	fmt.Println(t.done)
	return nil
}

// ---------- input helpers ----------

func readLine() string {
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

func choose(prompt string, items []string, def int) int {
	for {
		fmt.Printf("%s:\n", prompt)
		for i, it := range items {
			fmt.Printf("  %d) %s\n", i+1, it)
		}
		fmt.Printf("[%d]: ", def+1)
		in := readLine()
		if in == "" {
			return def
		}
		n, err := strconv.Atoi(in)
		if err == nil && n >= 1 && n <= len(items) {
			return n - 1
		}
		fmt.Println(t.invalidChoice)
	}
}

func confirm(prompt string, def bool) bool {
	hint := "[y/N]"
	if def {
		hint = "[Y/n]"
	}
	for {
		fmt.Printf("%s %s: ", prompt, hint)
		switch strings.ToLower(readLine()) {
		case "":
			return def
		case "y", "yes":
			return true
		case "n", "no":
			return false
		}
		fmt.Println(t.invalidChoice)
	}
}

func ask(prompt, def string) string {
	fmt.Printf("%s [%s]: ", prompt, def)
	in := readLine()
	if in == "" {
		return def
	}
	return in
}

func password(prompt, confirmPrompt string) string {
	for {
		p1 := readHidden(prompt)
		p2 := readHidden(confirmPrompt)
		if p1 == p2 {
			return p1
		}
		fmt.Println(t.passwordMismatch)
	}
}

func readHidden(prompt string) string {
	fmt.Print(prompt)
	fd := os.Stdin.Fd()
	var old syscall.Termios
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&old))); e != 0 {
		// not a terminal: just read the line
		line := readRawLine()
		fmt.Println()
		return line
	}
	hidden := old
	hidden.Lflag &^= syscall.ECHO
	hidden.Lflag |= syscall.ICANON | syscall.ISIG
	hidden.Iflag |= syscall.ICRNL
	syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&hidden)))
	defer func() {
		syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&old)))
		fmt.Println()
	}()
	return readRawLine()
}

// Passwords must not be trimmed, only the line ending is removed.
func readRawLine() string {
	line, _ := reader.ReadString('\n')
	return strings.TrimRight(line, "\r\n")
}

// ---------- command helpers ----------

func cmdError(name string, out []byte, err error) error {
	msg := strings.TrimSpace(string(out))
	if msg == "" {
		msg = err.Error()
	}
	return fmt.Errorf(t.cmdFail, name, msg)
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return cmdError(name, out, err)
	}
	return nil
}

func runStdin(name string, args []string, input string) error {
	c := exec.Command(name, args...)
	c.Stdin = strings.NewReader(input)
	out, err := c.CombinedOutput()
	if err != nil {
		return cmdError(name, out, err)
	}
	return nil
}

// ---------- disks ----------

func getDisks() ([]disk, error) {
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return nil, err
	}
	skip := []string{"loop", "ram", "sr", "dm-", "md", "zram", "nbd", "fd"}
	var disks []disk
	for _, e := range entries {
		name := e.Name()
		bad := false
		for _, p := range skip {
			if strings.HasPrefix(name, p) {
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		var sectors uint64
		if b, err := os.ReadFile("/sys/block/" + name + "/size"); err == nil {
			sectors, _ = strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		}
		if sectors == 0 { // empty card reader etc.
			continue
		}
		model := ""
		if b, err := os.ReadFile("/sys/block/" + name + "/device/model"); err == nil {
			model = strings.TrimSpace(string(b))
		}
		label := "/dev/" + name + "  " + humanSize(sectors*sectorSize)
		if model != "" {
			label += "  [" + model + "]"
		}
		disks = append(disks, disk{name, label, sectors})
	}
	sort.Slice(disks, func(i, j int) bool { return disks[i].name < disks[j].name })
	return disks, nil
}

// diskInUse reports whether any partition of the disk is currently mounted.
func diskInUse(name string) bool {
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || !strings.HasPrefix(f[0], "/dev/") {
			continue
		}
		dev := f[0]
		if r, err := filepath.EvalSymlinks(dev); err == nil {
			dev = r
		}
		base := filepath.Base(dev)
		if base == name {
			return true
		}
		if strings.HasPrefix(base, name) {
			rest := strings.TrimPrefix(strings.TrimPrefix(base, name), "p")
			if _, err := strconv.Atoi(rest); err == nil {
				return true
			}
		}
	}
	return false
}

func humanSize(b uint64) string {
	v := float64(b)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func partitionNames(d string) (string, string) {
	last := d[len(d)-1]
	if last >= '0' && last <= '9' { // nvme0n1, mmcblk0, ...
		return d + "p1", d + "p2"
	}
	return d + "1", d + "2"
}

func mbrEntry(dst []byte, boot, typ byte, start, size uint32) {
	dst[0] = boot
	dst[1], dst[2], dst[3] = 0xFE, 0xFF, 0xFF // CHS: not used, LBA only
	dst[4] = typ
	dst[5], dst[6], dst[7] = 0xFE, 0xFF, 0xFF
	binary.LittleEndian.PutUint32(dst[8:], start)
	binary.LittleEndian.PutUint32(dst[12:], size)
}

// partitionDisk writes the MBR directly (no fdisk needed):
//   p1 = EFI System (0xEF) 512 MiB, bootable; p2 = Linux (0x83), rest of the disk.
// The disk signature is fixed so root=PARTUUID=4352424f-02 is deterministic.
// Old GPT/boot structures at the start and end of the disk are wiped.
func partitionDisk(path string, totalSectors uint64) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	const wipe = 1 << 20
	zero := make([]byte, wipe)
	if _, err := f.WriteAt(zero, 0); err != nil {
		return err
	}
	size := int64(totalSectors) * sectorSize
	if size > 2*wipe {
		if _, err := f.WriteAt(zero, size-wipe); err != nil {
			return err
		}
	}

	limit := totalSectors
	if limit > 0xFFFFFFFF {
		limit = 0xFFFFFFFF // MBR can't address more than 2 TiB
	}
	rootSectors := (limit - rootStart) &^ 2047

	mbr := make([]byte, 512)
	binary.LittleEndian.PutUint32(mbr[440:], mbrSignature)
	mbrEntry(mbr[446:], 0x80, 0xEF, espStart, espSectors)
	mbrEntry(mbr[462:], 0x00, 0x83, rootStart, uint32(rootSectors))
	mbr[510], mbr[511] = 0x55, 0xAA
	if _, err := f.WriteAt(mbr, 0); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}

	// Make the kernel re-read the table (so PARTUUID and nodes are up to date).
	var errno syscall.Errno
	for i := 0; i < 10; i++ {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), blkrrpart, 0)
		if errno == 0 {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("BLKRRPART %s: %w", path, errno)
}

func waitPartitions(boot, root string) error {
	exec.Command("mdev", "-s").Run()
	for i := 0; i < 50; i++ {
		if fileExists(boot) && fileExists(root) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New(t.partsTimeout)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ---------- rootfs ----------

func archiveHasKernel(src string) (bool, error) {
	f, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	found := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return found, nil
		}
		if err != nil {
			return false, err
		}
		if filepath.Clean("/"+hdr.Name) == "/boot/bzImage" {
			found = true
		}
	}
}

func unixMode(m int64) os.FileMode {
	mode := os.FileMode(m & 0777)
	if m&04000 != 0 {
		mode |= os.ModeSetuid
	}
	if m&02000 != 0 {
		mode |= os.ModeSetgid
	}
	if m&01000 != 0 {
		mode |= os.ModeSticky
	}
	return mode
}

func makedev(major, minor int64) int {
	ma, mi := uint64(major), uint64(minor)
	return int((mi & 0xff) | ((ma & 0xfff) << 8) | ((mi &^ 0xff) << 12) | ((ma &^ 0xfff) << 32))
}

func inside(base, p string) bool {
	return p == base || strings.HasPrefix(p, base+string(os.PathSeparator))
}

func extractRootfs(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	cleanDst := filepath.Clean(dst)
	bootDir := filepath.Join(cleanDst, "boot")
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean("/" + hdr.Name)
		if name == "/" {
			continue
		}
		target := filepath.Join(cleanDst, name)
		if !inside(cleanDst, target) {
			continue
		}
		onFAT := inside(bootDir, target) // vfat: no symlinks/nodes/owners
		mode := unixMode(hdr.Mode)

		if hdr.Typeflag != tar.TypeDir {
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			os.Lchown(target, hdr.Uid, hdr.Gid)
			os.Chmod(target, mode)

		case tar.TypeReg:
			os.Remove(target)
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
			os.Lchown(target, hdr.Uid, hdr.Gid) // chown first: it clears setuid bits
			os.Chmod(target, mode)

		case tar.TypeSymlink:
			if onFAT {
				continue
			}
			os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
			os.Lchown(target, hdr.Uid, hdr.Gid)

		case tar.TypeLink:
			link := filepath.Join(cleanDst, filepath.Clean("/"+hdr.Linkname))
			if !inside(cleanDst, link) {
				continue
			}
			os.Remove(target)
			if err := os.Link(link, target); err != nil {
				if onFAT { // no hardlinks on FAT: copy instead
					if err := copyFile(link, target, mode); err != nil {
						return err
					}
					continue
				}
				return err
			}

		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			if onFAT {
				continue
			}
			var typ uint32
			switch hdr.Typeflag {
			case tar.TypeChar:
				typ = syscall.S_IFCHR
			case tar.TypeBlock:
				typ = syscall.S_IFBLK
			default:
				typ = syscall.S_IFIFO
			}
			os.Remove(target)
			if err := syscall.Mknod(target, typ|uint32(hdr.Mode&0777), makedev(hdr.Devmajor, hdr.Devminor)); err != nil {
				return fmt.Errorf("mknod %s: %w", target, err)
			}
			os.Lchown(target, hdr.Uid, hdr.Gid)
			os.Chmod(target, mode)
		}
	}
}

func generateFstab() error {
	if err := os.MkdirAll("/mnt/etc", 0755); err != nil {
		return err
	}
	// "auto": root is formatted as ext2 but may be mounted by an ext4 driver.
	content := "LABEL=CRABROOT / auto defaults,noatime 0 1\n" +
		"LABEL=CRABBOOT /boot vfat defaults 0 2\n"
	if err := os.WriteFile("/mnt/etc/fstab", []byte(content), 0644); err != nil {
		return fmt.Errorf("%s: %w", t.writeFail, err)
	}
	return nil
}

// ---------- boot ----------

// The kernel is an EFI stub, so no external bootloader is needed. The kernel
// cannot resolve root=LABEL=... without an initramfs, so the command line
// uses PARTUUID (fixed by the MBR signature we wrote). It is passed:
//   1) via a UEFI boot entry (efibootmgr, if available in the live system),
//   2) via startup.nsh (when the firmware drops into the EFI shell).
// Fallback path \EFI\BOOT\BOOTX64.EFI is always created; if the kernel was built
// with a built-in CONFIG_CMDLINE, make sure it contains root=PARTUUID=4352424f-02.
func setupEFI(diskPath string) error {
	kernel := "/mnt/boot/bzImage"
	if !fileExists(kernel) {
		return errors.New(t.kernelMissing)
	}
	dir := "/mnt/boot/EFI/BOOT"
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("%s: %w", t.efiFail, err)
	}
	if err := copyFile(kernel, dir+"/BOOTX64.EFI", 0755); err != nil {
		return fmt.Errorf("%s: %w", t.efiFail, err)
	}
	nsh := "for %a run (0 9)\n" +
		"  if exist fs%a:\\EFI\\BOOT\\BOOTX64.EFI then\n" +
		"    fs%a:\\EFI\\BOOT\\BOOTX64.EFI " + rootArgs + "\n" +
		"  endif\n" +
		"endfor\n"
	for _, p := range []string{"/mnt/boot/startup.nsh", dir + "/startup.nsh"} {
		if err := os.WriteFile(p, []byte(nsh), 0644); err != nil {
			return fmt.Errorf("%s: %w", t.writeFail, err)
		}
	}
	// Best effort: a proper UEFI boot entry with the kernel command line.
	if fileExists("/sys/firmware/efi") {
		if _, err := exec.LookPath("efibootmgr"); err == nil {
			exec.Command("efibootmgr", "-c", "-d", diskPath, "-p", "1",
				"-L", "crabOS", "-l", `\EFI\BOOT\BOOTX64.EFI`, "-u", rootArgs).Run()
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}
