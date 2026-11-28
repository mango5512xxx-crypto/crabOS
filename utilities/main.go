package main

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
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
	"⚠️ /bzImage missing on boot partition, add the kernel to the rootfs archive.",
	"%s failed: %s",
	"Invalid choice, try again.",
	"\n✅ crabOS installation complete! Reboot the system.",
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
	"⚠️ На boot-разделе нет /bzImage, добавьте ядро в архив rootfs.",
	"ошибка выполнения %s: %s",
	"Неверный выбор, попробуйте ещё раз.",
	"\n✅ Установка crabOS завершена! Перезагрузите систему.",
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
	"⚠️ На boot-розділі немає /bzImage, додайте ядро до архіву rootfs.",
	"помилка виконання %s: %s",
	"Невірний вибір, спробуйте ще раз.",
	"\n✅ Встановлення crabOS завершено! Перезавантажте систему.",
}

var t = en
var reader = bufio.NewReader(os.Stdin)

type disk struct {
	name  string
	label string
}

func main() {
	if err := install(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func install() error {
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
	diskPath := "/dev/" + disks[sel].name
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
	// MBR: partition 1 = EFI System (type 0xef, 512M), partition 2 = root.
	script := "o\nn\np\n1\n\n+512M\nt\nef\nn\np\n2\n\n\na\n1\nw\n"
	if err := runStdin("fdisk", []string{diskPath}, script); err != nil {
		return err
	}
	// Fixed MBR signature makes root=PARTUUID=4352424f-02 deterministic.
	if err := setMBRSignature(diskPath); err != nil {
		return err
	}
	bootPart, rootPart := partitionNames(diskPath)
	if err := waitPartitions(bootPart, rootPart); err != nil {
		return err
	}
	fmt.Println(t.formatting)
	if err := run("mkfs.vfat", "-F32", "-n", "CRABBOOT", bootPart); err != nil {
		return err
	}
	if err := run("mkfs.ext2", "-F", "-L", "CRABROOT", rootPart); err != nil {
		return err
	}
	fmt.Println(t.mounting)
	if err := os.MkdirAll("/mnt", 0755); err != nil {
		return err
	}
	if err := run("mount", rootPart, "/mnt"); err != nil {
		return err
	}
	defer exec.Command("umount", "-R", "/mnt").Run()
	if err := os.MkdirAll("/mnt/boot", 0755); err != nil {
		return err
	}
	if err := run("mount", bootPart, "/mnt/boot"); err != nil {
		return err
	}
	fmt.Println(t.copying)
	rootfs := "/run/crab/rootfs.tar.gz"
	if !fileExists(rootfs) {
		return errors.New(fmt.Sprintf(t.rootfsMissing, rootfs))
	}
	if err := extractRootfs(rootfs, "/mnt"); err != nil {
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
	if err := setupEFI(); err != nil {
		return err
	}
	fmt.Println(t.done)
	return nil
}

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
	syscall.Syscall6(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&old)), 0, 0, 0)
	hidden := old
	hidden.Lflag &^= syscall.ECHO
	hidden.Lflag |= syscall.ICANON | syscall.ISIG
	hidden.Iflag |= syscall.ICRNL
	syscall.Syscall6(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&hidden)), 0, 0, 0)
	line := readLine()
	syscall.Syscall6(syscall.SYS_IOCTL, fd, syscall.TCSETS, uintptr(unsafe.Pointer(&old)), 0, 0, 0)
	fmt.Println()
	return line
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(fmt.Sprintf(t.cmdFail, name, msg))
	}
	return nil
}

func runStdin(name string, args []string, input string) error {
	c := exec.Command(name, args...)
	c.Stdin = strings.NewReader(input)
	out, err := c.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(fmt.Sprintf(t.cmdFail, name, msg))
	}
	return nil
}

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
		model := ""
		if b, err := os.ReadFile("/sys/block/" + name + "/device/model"); err == nil {
			model = strings.TrimSpace(string(b))
		}
		label := "/dev/" + name + "  " + humanSize(sectors*512)
		if model != "" {
			label += "  [" + model + "]"
		}
		disks = append(disks, disk{name, label})
	}
	sort.Slice(disks, func(i, j int) bool { return disks[i].name < disks[j].name })
	return disks, nil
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
	if strings.Contains(d, "nvme") || strings.Contains(d, "mmcblk") {
		return d + "p1", d + "p2"
	}
	return d + "1", d + "2"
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
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(hdr.Name)
		if name == "." {
			continue
		}
		target := filepath.Join(cleanDst, name)
		if !strings.HasPrefix(target, cleanDst+string(os.PathSeparator)) {
			continue
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)); err != nil {
				return err
			}
			os.Chmod(target, os.FileMode(hdr.Mode))
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
			os.Chmod(target, os.FileMode(hdr.Mode))
		case tar.TypeSymlink:
			link := filepath.Clean(filepath.Join(filepath.Dir(target), hdr.Linkname))
			if !strings.HasPrefix(link, cleanDst+string(os.PathSeparator)) {
				continue
			}
			os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		case tar.TypeLink:
			link := filepath.Join(cleanDst, filepath.Clean(hdr.Linkname))
			if !strings.HasPrefix(link, cleanDst+string(os.PathSeparator)) {
				continue
			}
			os.Remove(target)
			if err := os.Link(link, target); err != nil {
				return err
			}
		}
	}
}

func setMBRSignature(disk string) error {
	f, err := os.OpenFile(disk, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	// 0x4352424f ("CRBO") is stored little-endian at MBR offset 440.
	_, err = f.WriteAt([]byte{0x4f, 0x42, 0x52, 0x43}, 440)
	return err
}

func generateFstab() error {
	if err := os.MkdirAll("/mnt/etc", 0755); err != nil {
		return err
	}
	content := "LABEL=CRABROOT / ext4 defaults,noatime 0 1\n" +
		"LABEL=CRABBOOT /boot vfat defaults 0 2\n"
	if err := os.WriteFile("/mnt/etc/fstab", []byte(content), 0644); err != nil {
		return fmt.Errorf("%s: %w", t.writeFail, err)
	}
	return nil
}

// The kernel is built with CONFIG_EFI_STUB and a built-in
// "root=LABEL=CRABROOT" command line, so no external bootloader is needed.
// UEFI finds the kernel at the standard fallback path on the ESP.
func setupEFI() error {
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
	nsh := "fs0:\\EFI\\BOOT\\BOOTX64.EFI\n"
	if err := os.WriteFile(dir+"/startup.nsh", []byte(nsh), 0644); err != nil {
		return fmt.Errorf("%s: %w", t.writeFail, err)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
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
