//go:build linux

package sistem

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// DaftarProses membaca /proc.
func DaftarProses() ([]Proses, error) {
	ent, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var hasil []Proses
	for _, e := range ent {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		nama := ""
		if link, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe")); err == nil {
			nama = filepath.Base(link)
		} else if b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm")); err == nil {
			nama = strings.TrimSpace(string(b))
		}
		if nama != "" {
			hasil = append(hasil, Proses{PID: pid, Nama: nama})
		}
	}
	return hasil, nil
}

// Hentikan proses (hanya milik pengguna yang sama, kecuali dijalankan root).
func Hentikan(pid int) error {
	if pid <= 1 || pid == os.Getpid() || pid == os.Getppid() {
		return errors.New("proses dilindungi")
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}

// JumlahMonitor di Linux dihitung oleh lapisan jendela (GDK); paket ini
// tidak tahu, kembalikan 1.
func JumlahMonitor() int { return 1 }

// SesiRemote: sesi xrdp / VNC / SSH X forwarding.
func SesiRemote() bool {
	return os.Getenv("XRDP_SESSION") != "" || os.Getenv("SSH_CONNECTION") != "" ||
		strings.HasPrefix(os.Getenv("DISPLAY"), "localhost:")
}

// MesinVirtual dari data DMI.
func MesinVirtual() (bool, string) {
	var bagian []string
	for _, f := range []string{"sys_vendor", "product_name", "board_vendor", "bios_vendor"} {
		if b, err := os.ReadFile("/sys/class/dmi/id/" + f); err == nil {
			bagian = append(bagian, strings.TrimSpace(string(b)))
		}
	}
	return cocokVM(strings.Join(bagian, " | "))
}

// NamaOS dari /etc/os-release.
func NamaOS() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "Linux"
}

// Admin: dijalankan sebagai root.
func Admin() bool { return os.Geteuid() == 0 }

// JalankanSebagaiAdmin tidak didukung di Linux (jalankan dengan sudo/pkexec).
func JalankanSebagaiAdmin(args []string) error {
	return errors.New("tidak didukung di Linux")
}

var berkasKunci *os.File

// KunciInstance memakai flock di direktori runtime pengguna.
func KunciInstance(nama string, tunggu time.Duration) bool {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	f, err := os.OpenFile(filepath.Join(dir, nama+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true // jangan halangi aplikasi hanya karena tidak bisa membuat kunci
	}
	batas := time.Now().Add(tunggu)
	for {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			berkasKunci = f
			return true
		}
		if time.Now().After(batas) {
			f.Close()
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// Pesan memakai zenity/kdialog bila ada, selain itu stderr.
func Pesan(judul, isi string, galat bool) {
	jenis := "--warning"
	if galat {
		jenis = "--error"
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		_ = exec.Command(p, jenis, "--title", judul, "--text", isi, "--no-wrap").Run()
		return
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		_ = exec.Command(p, "--title", judul, "--error", isi).Run()
		return
	}
	fmt.Fprintf(os.Stderr, "%s: %s\n", judul, isi)
}

// Tanya Ya/Tidak lewat zenity; tanpa zenity dianggap "Ya".
func Tanya(judul, isi string) bool {
	if p, err := exec.LookPath("zenity"); err == nil {
		return exec.Command(p, "--question", "--title", judul, "--text", isi, "--no-wrap").Run() == nil
	}
	return true
}

// BukaTautan dengan xdg-open.
func BukaTautan(u string) { _ = exec.Command("xdg-open", u).Start() }

// Baterai dari /sys/class/power_supply.
func Baterai() (ada bool, persen int, mengisi bool) {
	daftar, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, d := range daftar {
		jenis, _ := os.ReadFile(filepath.Join(d, "type"))
		switch strings.TrimSpace(string(jenis)) {
		case "Mains":
			on, _ := os.ReadFile(filepath.Join(d, "online"))
			if strings.TrimSpace(string(on)) == "1" {
				mengisi = true
			}
		case "Battery":
			kap, err := os.ReadFile(filepath.Join(d, "capacity"))
			if err != nil {
				continue
			}
			if n, err := strconv.Atoi(strings.TrimSpace(string(kap))); err == nil {
				ada, persen = true, n
			}
			st, _ := os.ReadFile(filepath.Join(d, "status"))
			if s := strings.TrimSpace(string(st)); s == "Charging" || s == "Full" {
				mengisi = true
			}
		}
	}
	return
}

// Memori total & tersedia (byte) dari /proc/meminfo.
func Memori() (total, tersedia uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		b := strings.Fields(sc.Text())
		if len(b) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(b[1], 10, 64)
		switch b[0] {
		case "MemTotal:":
			total = n * 1024
		case "MemAvailable:":
			tersedia = n * 1024
		}
	}
	return
}

// RuangKosong ruang disk tersisa (byte).
func RuangKosong(path string) uint64 {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return 0
	}
	return s.Bavail * uint64(s.Bsize)
}

// NamaProsesor dari /proc/cpuinfo.
func NamaProsesor() string {
	data, _ := os.ReadFile("/proc/cpuinfo")
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(l, "model name") {
			if _, v, ok := strings.Cut(l, ":"); ok {
				return strings.Join(strings.Fields(v), " ")
			}
		}
	}
	return ""
}
