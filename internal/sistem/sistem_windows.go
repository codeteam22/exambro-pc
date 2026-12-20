//go:build windows

package sistem

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procMessageBoxW      = user32.NewProc("MessageBoxW")
	procShellExecuteW    = shell32.NewProc("ShellExecuteW")
)

const (
	smRemoteSession = 0x1000
	smCMonitors     = 80
)

// DaftarProses semua proses yang berjalan.
func DaftarProses() ([]Proses, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := windows.Process32First(snap, &e); err != nil {
		return nil, err
	}
	var hasil []Proses
	for {
		hasil = append(hasil, Proses{PID: int(e.ProcessID), Nama: windows.UTF16ToString(e.ExeFile[:])})
		if err := windows.Process32Next(snap, &e); err != nil {
			break
		}
	}
	return hasil, nil
}

// Hentikan proses berdasarkan PID (tidak pernah menghentikan diri sendiri).
func Hentikan(pid int) error {
	if pid <= 4 || pid == os.Getpid() {
		return errors.New("proses dilindungi")
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

// JumlahMonitor yang terpasang.
func JumlahMonitor() int {
	n, _, _ := procGetSystemMetrics.Call(smCMonitors)
	return int(n)
}

// SesiRemote: aplikasi dijalankan lewat Remote Desktop.
func SesiRemote() bool {
	r, _, _ := procGetSystemMetrics.Call(smRemoteSession)
	return r != 0
}

// MesinVirtual mendeteksi VM dari informasi BIOS di registry.
func MesinVirtual() (bool, string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, registry.QUERY_VALUE)
	if err != nil {
		return false, ""
	}
	defer k.Close()
	var bagian []string
	for _, nama := range []string{"SystemManufacturer", "SystemProductName", "BIOSVendor", "BaseBoardManufacturer"} {
		if v, _, err := k.GetStringValue(nama); err == nil {
			bagian = append(bagian, v)
		}
	}
	return cocokVM(strings.Join(bagian, " | "))
}

// NamaOS contoh "Windows 11 Pro 24H2 (build 26100)".
func NamaOS() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows"
	}
	defer k.Close()
	nama, _, _ := k.GetStringValue("ProductName")
	rilis, _, _ := k.GetStringValue("DisplayVersion")
	build, _, _ := k.GetStringValue("CurrentBuildNumber")
	// Registry Windows 11 masih menulis "Windows 10" di ProductName.
	var b int
	fmt.Sscanf(build, "%d", &b)
	if b >= 22000 {
		nama = strings.Replace(nama, "Windows 10", "Windows 11", 1)
	}
	return strings.TrimSpace(fmt.Sprintf("%s %s (build %s)", nama, rilis, build))
}

// Admin: proses berjalan dengan hak Administrator (terangkat/elevated).
func Admin() bool { return windows.GetCurrentProcessToken().IsElevated() }

// JalankanSebagaiAdmin membuka ulang aplikasi lewat UAC ("runas").
// Mengembalikan error bila pengguna menolak / gagal.
func JalankanSebagaiAdmin(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var q []string
	for _, a := range args {
		q = append(q, `"`+strings.ReplaceAll(a, `"`, `\"`)+`"`)
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	par, _ := syscall.UTF16PtrFromString(strings.Join(q, " "))
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(par)), 0, 1)
	if r <= 32 {
		return fmt.Errorf("UAC ditolak atau gagal (kode %d)", r)
	}
	return nil
}

// ---- instance tunggal ----------------------------------------------------

var mutex windows.Handle

// KunciInstance memastikan hanya satu aplikasi berjalan. tunggu > 0 dipakai
// setelah pembaruan: instance baru menunggu instance lama keluar.
func KunciInstance(nama string, tunggu time.Duration) bool {
	p, _ := windows.UTF16PtrFromString(`Local\` + nama)
	batas := time.Now().Add(tunggu)
	for {
		h, err := windows.CreateMutex(nil, true, p)
		if err == nil {
			mutex = h
			return true
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) || time.Now().After(batas) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// ---- dialog & tautan -------------------------------------------------------

const (
	mbOK          = 0x0
	mbIconError   = 0x10
	mbIconWarning = 0x30
	mbYesNo       = 0x4
	mbTopmost     = 0x40000
	idYes         = 6
)

// Pesan menampilkan kotak pesan Windows.
func Pesan(judul, isi string, galat bool) {
	flag := uintptr(mbOK | mbTopmost | mbIconWarning)
	if galat {
		flag = mbOK | mbTopmost | mbIconError
	}
	j, _ := syscall.UTF16PtrFromString(judul)
	t, _ := syscall.UTF16PtrFromString(isi)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(j)), flag)
}

// Tanya menampilkan pertanyaan Ya/Tidak.
func Tanya(judul, isi string) bool {
	j, _ := syscall.UTF16PtrFromString(judul)
	t, _ := syscall.UTF16PtrFromString(isi)
	r, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(j)), mbYesNo|mbTopmost|mbIconWarning)
	return r == idYes
}

// BukaTautan membuka URL di peramban bawaan (dipakai sebelum ujian dimulai,
// misal untuk mengunduh WebView2 Runtime).
func BukaTautan(u string) {
	op, _ := syscall.UTF16PtrFromString("open")
	p, _ := syscall.UTF16PtrFromString(u)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(op)), uintptr(unsafe.Pointer(p)), 0, 0, 1)
}

var procGetSystemPowerStatus = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

// Baterai: ada=false untuk komputer tanpa baterai (PC meja).
func Baterai() (ada bool, persen int, mengisi bool) {
	var s struct {
		ACLineStatus, BatteryFlag, BatteryLifePercent, SystemStatusFlag byte
		BatteryLifeTime, BatteryFullLifeTime                            uint32
	}
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&s))); r == 0 {
		return false, 0, false
	}
	if s.BatteryFlag == 128 || s.BatteryFlag == 255 || s.BatteryLifePercent > 100 {
		return false, 0, s.ACLineStatus == 1
	}
	return true, int(s.BatteryLifePercent), s.ACLineStatus == 1
}

var procGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// Memori total & tersedia (byte).
func Memori() (total, tersedia uint64) {
	var m struct {
		Length, MemoryLoad                     uint32
		TotalPhys, AvailPhys                   uint64
		TotalPageFile, AvailPageFile           uint64
		TotalVirtual, AvailVirtual, AvailExtra uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0, 0
	}
	return m.TotalPhys, m.AvailPhys
}

// RuangKosong ruang disk tersisa (byte) pada drive tempat path berada.
func RuangKosong(path string) uint64 {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0
	}
	var bebas, total, totalBebas uint64
	if windows.GetDiskFreeSpaceEx(p, &bebas, &total, &totalBebas) != nil {
		return 0
	}
	return bebas
}

// NamaProsesor dari registry.
func NamaProsesor() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue("ProcessorNameString")
	return strings.Join(strings.Fields(s), " ")
}
