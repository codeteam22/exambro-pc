//go:build windows

package jendela

// Penguncian sistem Windows selama ujian:
//
//  1. Kait keyboard tingkat rendah (WH_KEYBOARD_LL): Win, Alt+Tab, Alt+Esc,
//     Alt+F4, Ctrl+Esc, Ctrl+Shift+Esc, PrintScreen, tombol menu/media.
//  2. Kebijakan registry pengguna (HKCU, tidak butuh admin): Task Manager,
//     Kunci layar, Ganti sandi, Keluar akun di layar Ctrl+Alt+Del dimatikan.
//     Nilai lama dicatat ke berkas pemulihan SEBELUM diubah, sehingga bila
//     aplikasi mati mendadak, pemulihan berjalan otomatis saat aplikasi
//     dibuka lagi (atau dengan `--pulihkan`).
//  3. Pintasan aksesibilitas (Shift 5x Sticky Keys, dll.) dimatikan.
//  4. Jendela selalu di atas + dikecualikan dari tangkapan layar/rekaman.
//  5. Penjaga fokus: bila jendela lain mengambil alih, jendela ujian direbut
//     kembali dan pelanggaran dicatat.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	idTimerJaga = 7701

	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmSysKeyDown = 0x0104
	llkhfAltDown = 0x20

	vkTab      = 0x09
	vkShift    = 0x10
	vkControl  = 0x11
	vkEscape   = 0x1B
	vkSpace    = 0x20
	vkSnapshot = 0x2C
	vkInsert   = 0x2D
	vkDelete   = 0x2E
	vkLWin     = 0x5B
	vkRWin     = 0x5C
	vkApps     = 0x5D
	vkSleep    = 0x5F
	vkF4       = 0x73

	spiGetFilterKeys = 0x0032
	spiSetFilterKeys = 0x0033
	spiGetToggleKeys = 0x0034
	spiSetToggleKeys = 0x0035
	spiGetStickyKeys = 0x003A
	spiSetStickyKeys = 0x003B
	hotkeyAktif      = 0x00000004 // SKF/FKF/TKF_HOTKEYACTIVE
	konfirmasiHotkey = 0x00000008 // SKF/FKF/TKF_CONFIRMHOTKEY
)

type kbdllhook struct {
	VkCode    uint32
	ScanCode  uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type aksesKunci struct { // STICKYKEYS / TOGGLEKEYS
	Size  uint32
	Flags uint32
}

type aksesFilter struct { // FILTERKEYS
	Size, Flags, Wait, Delay, Repeat, Bounce uint32
}

type nilaiLama struct {
	Ada   bool   `json:"ada"`
	Nilai uint32 `json:"nilai"`
}

type catatanPemulihan struct {
	Registry map[string]nilaiLama `json:"registry"`
	Sticky   uint32               `json:"sticky"`
	Filter   uint32               `json:"filter"`
	Toggle   uint32               `json:"toggle"`
}

// kebijakan yang dimatikan selama ujian: "subkunci|nama".
var kebijakan = []string{
	`Software\Microsoft\Windows\CurrentVersion\Policies\System|DisableTaskMgr`,
	`Software\Microsoft\Windows\CurrentVersion\Policies\System|DisableLockWorkstation`,
	`Software\Microsoft\Windows\CurrentVersion\Policies\System|DisableChangePassword`,
	`Software\Microsoft\Windows\CurrentVersion\Policies\Explorer|NoLogoff`,
}

type penguncian struct {
	j     *Jendela
	aktif bool
	opsi  OpsiKunci
	hook  uintptr
	catat *catatanPemulihan

	lepasBerturut int  // tik penjaga berturut-turut fokus di luar
	sudahLapor    bool // pelanggaran fokus saat ini sudah dicatat
	monitorLapor  bool
	tik           int
	tirai         []uintptr // penutup monitor tambahan
}

// alatScreenshot: jendela alat tangkap layar bawaan Windows yang boleh
// mengambil fokus sebentar bila screenshot diizinkan pengawas.
var alatScreenshot = map[string]bool{
	"snippingtool": true, "screenclippinghost": true, "screensketch": true,
	"lightshot": true, "sharex": true, "greenshot": true,
}

var (
	kunciAktif *penguncian
	hookCB     = syscall.NewCallback(prosesKeyboard)
)

// BerkasPemulihan lokasi catatan pengaturan sistem sebelum dikunci.
func BerkasPemulihan() string {
	dir, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "UjianOnlinePC", "pemulihan.json")
}

// Pulihkan mengembalikan pengaturan sistem yang tertinggal bila aplikasi
// sebelumnya berhenti mendadak saat ujian. Aman dipanggil kapan saja.
func Pulihkan() bool {
	data, err := os.ReadFile(BerkasPemulihan())
	if err != nil {
		return false
	}
	var c catatanPemulihan
	if json.Unmarshal(data, &c) == nil {
		pulihkanDari(&c)
	}
	_ = os.Remove(BerkasPemulihan())
	return true
}

func pulihkanDari(c *catatanPemulihan) {
	for kunci, lama := range c.Registry {
		sub, nama := pisah(kunci)
		k, err := registry.OpenKey(registry.CURRENT_USER, sub, registry.SET_VALUE)
		if err != nil {
			continue
		}
		if lama.Ada {
			_ = k.SetDWordValue(nama, lama.Nilai)
		} else {
			_ = k.DeleteValue(nama)
		}
		k.Close()
	}
	if c.Sticky != 0 {
		aturAkses(spiSetStickyKeys, c.Sticky)
	}
	if c.Toggle != 0 {
		aturAkses(spiSetToggleKeys, c.Toggle)
	}
	if c.Filter != 0 {
		aturFilter(c.Filter)
	}
}

func pisah(s string) (string, string) {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '|' {
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}

func (k *penguncian) aktifkan(o OpsiKunci) error {
	if k.aktif {
		k.opsi = o
		return nil
	}
	k.opsi = o
	c := &catatanPemulihan{Registry: map[string]nilaiLama{}}

	// 1. catat nilai lama dulu, tulis berkas pemulihan, baru ubah.
	for _, item := range kebijakan {
		sub, nama := pisah(item)
		lama := nilaiLama{}
		if rk, err := registry.OpenKey(registry.CURRENT_USER, sub, registry.QUERY_VALUE); err == nil {
			if v, _, err := rk.GetIntegerValue(nama); err == nil {
				lama = nilaiLama{Ada: true, Nilai: uint32(v)}
			}
			rk.Close()
		}
		c.Registry[item] = lama
	}
	c.Sticky = bacaAkses(spiGetStickyKeys)
	c.Toggle = bacaAkses(spiGetToggleKeys)
	c.Filter = bacaFilter()
	if err := tulisPemulihan(c); err != nil {
		return err
	}
	k.catat = c

	for _, item := range kebijakan {
		sub, nama := pisah(item)
		rk, _, err := registry.CreateKey(registry.CURRENT_USER, sub, registry.SET_VALUE)
		if err == nil {
			_ = rk.SetDWordValue(nama, 1)
			rk.Close()
		}
	}

	// 2. pintasan aksesibilitas.
	if c.Sticky != 0 {
		aturAkses(spiSetStickyKeys, c.Sticky&^(hotkeyAktif|konfirmasiHotkey))
	}
	if c.Toggle != 0 {
		aturAkses(spiSetToggleKeys, c.Toggle&^(hotkeyAktif|konfirmasiHotkey))
	}
	if c.Filter != 0 {
		aturFilter(c.Filter &^ (hotkeyAktif | konfirmasiHotkey))
	}

	// 3. kait keyboard (harus di thread UI yang punya loop pesan).
	hInst, _, _ := pGetModuleHandleW.Call(0)
	k.hook, _, _ = pSetWindowsHookExW.Call(whKeyboardLL, hookCB, hInst, 0)
	kunciAktif = k

	// 4. selalu di atas + anti tangkap layar (kecuali diizinkan pengawas).
	hwnd := k.j.hwnd
	if !o.IzinkanScreenshot {
		if r, _, _ := pSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture); r == 0 {
			pSetWindowDisplayAffinity.Call(hwnd, wdaMonitor) // Windows 10 lama
		}
	}
	k.aktif = true
	k.j.pasLayar()
	if o.TutupMonitorLain {
		k.pasangTirai()
	}
	bersihkanClipboard(hwnd)

	// 5. penjaga fokus.
	k.lepasBerturut, k.sudahLapor, k.monitorLapor, k.tik = 0, false, false, 0
	pSetTimer.Call(hwnd, idTimerJaga, 400, 0)
	k.paksaDepan(0)
	return nil
}

func (k *penguncian) nonaktifkan() {
	if !k.aktif {
		return
	}
	k.aktif = false
	hwnd := k.j.hwnd
	pKillTimer.Call(hwnd, idTimerJaga)
	if k.hook != 0 {
		pUnhookWindowsHookEx.Call(k.hook)
		k.hook = 0
	}
	kunciAktif = nil
	k.lepasTirai()
	pSetWindowDisplayAffinity.Call(hwnd, wdaNone)
	pSetWindowPos.Call(hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	if k.catat != nil {
		pulihkanDari(k.catat)
		k.catat = nil
	}
	_ = os.Remove(BerkasPemulihan())
	bersihkanClipboard(hwnd)
}

// jaga dipanggil timer tiap 400 ms selama terkunci.
func (k *penguncian) jaga() {
	if !k.aktif {
		return
	}
	k.tik++
	fg, _, _ := pGetForegroundWindow.Call()
	if k.opsi.IzinkanScreenshot && fg != 0 && alatScreenshot[strings.TrimSuffix(strings.ToLower(namaProsesJendela(fg)), ".exe")] {
		return // alat tangkap layar sedang dipakai, biarkan sampai selesai
	}
	if k.milikSendiri(fg) {
		k.lepasBerturut = 0
		k.sudahLapor = false
	} else {
		k.lepasBerturut++
		// dua tik berturut (±0,8 dtk) agar transisi sesaat tidak dihitung.
		if k.lepasBerturut >= 2 && !k.sudahLapor {
			k.sudahLapor = true
			if k.j.p.Pelanggaran != nil {
				k.j.p.Pelanggaran("fokus", namaProsesJendela(fg))
			}
		}
		k.paksaDepan(fg)
	}
	// monitor tambahan dicek tiap ±2 detik.
	if k.opsi.PantauMonitor && k.tik%5 == 0 {
		lebih := jumlahMonitor() > 1
		if lebih && !k.monitorLapor && k.j.p.Pelanggaran != nil {
			k.j.p.Pelanggaran("monitor", "monitor tambahan terpasang")
		}
		k.monitorLapor = lebih
	}
}

func (k *penguncian) milikSendiri(fg uintptr) bool {
	if fg == 0 {
		return false
	}
	h := k.j.hwnd
	if fg == h {
		return true
	}
	if r, _, _ := pGetAncestor.Call(fg, gaRootOwner); r == h {
		return true
	}
	if r, _, _ := pGetAncestor.Call(fg, gaRoot); r == h {
		return true
	}
	pid, _ := pidJendela(fg)
	// dialog alert/konfirmasi milik proses WebView2 kita sendiri
	return pid == uint32(os.Getpid()) || (k.j.pidWV != 0 && pid == k.j.pidWV)
}

// paksaDepan merebut kembali fokus. SetForegroundWindow dibatasi Windows,
// jadi antrean input dilekatkan sementara ke thread jendela yang aktif.
func (k *penguncian) paksaDepan(fg uintptr) {
	h := k.j.hwnd
	cur := threadSekarang()
	var tid uintptr
	if fg != 0 {
		_, tid = pidJendela(fg)
	}
	lekat := tid != 0 && tid != cur
	if lekat {
		pAttachThreadInput.Call(tid, cur, 1)
	}
	if r, _, _ := pIsIconic.Call(h); r != 0 {
		pShowWindow.Call(h, swRestore)
	}
	pSetWindowPos.Call(h, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)
	pBringWindowToTop.Call(h)
	pSetForegroundWindow.Call(h)
	pSetFocus.Call(h)
	if lekat {
		pAttachThreadInput.Call(tid, cur, 0)
	}
	k.j.Fokus()
}

// prosesKeyboard kait WH_KEYBOARD_LL. Mengembalikan 1 = tombol ditelan.
func prosesKeyboard(nCode, wParam, lParam uintptr) uintptr {
	k := kunciAktif
	if int32(nCode) == 0 && k != nil && k.aktif {
		kb := (*kbdllhook)(unsafe.Pointer(lParam))
		if blokir(kb, k.opsi) {
			return 1
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, nCode, wParam, lParam)
	return r
}

func tekan(vk uintptr) bool {
	r, _, _ := pGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

func blokir(kb *kbdllhook, o OpsiKunci) bool {
	vk := kb.VkCode
	alt := kb.Flags&llkhfAltDown != 0
	switch vk {
	case vkLWin, vkRWin, vkApps, vkSleep:
		return true
	case vkSnapshot:
		return !o.IzinkanScreenshot
	}
	if vk >= 0xA6 && vk <= 0xB7 { // tombol peramban, media, peluncur aplikasi
		return true
	}
	if alt && (vk == vkTab || vk == vkEscape || vk == vkF4 || vk == vkSpace) {
		return true
	}
	ctrl := tekan(vkControl)
	if ctrl && vk == vkEscape { // Ctrl+Esc (Start) & Ctrl+Shift+Esc (Task Manager)
		return true
	}
	if o.BlokirSalinTempel {
		shift := tekan(vkShift)
		if ctrl && (vk == 'C' || vk == 'V' || vk == 'X' || vk == vkInsert) {
			return true
		}
		if shift && (vk == vkInsert || vk == vkDelete) {
			return true
		}
	}
	return false
}

// ---- utilitas ---------------------------------------------------------------

func tulisPemulihan(c *catatanPemulihan) error {
	path := BerkasPemulihan()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, _ := json.Marshal(c)
	return os.WriteFile(path, data, 0o600)
}

func bacaAkses(aksi uintptr) uint32 {
	a := aksesKunci{Size: uint32(unsafe.Sizeof(aksesKunci{}))}
	if r, _, _ := pSystemParametersInfoW.Call(aksi, uintptr(a.Size), ptr(&a), 0); r == 0 {
		return 0
	}
	return a.Flags
}

func aturAkses(aksi uintptr, flags uint32) {
	a := aksesKunci{Size: uint32(unsafe.Sizeof(aksesKunci{})), Flags: flags}
	pSystemParametersInfoW.Call(aksi, uintptr(a.Size), ptr(&a), 0) // tanpa SPIF_UPDATEINIFILE: hanya sesi ini
}

func bacaFilter() uint32 {
	a := aksesFilter{Size: uint32(unsafe.Sizeof(aksesFilter{}))}
	if r, _, _ := pSystemParametersInfoW.Call(spiGetFilterKeys, uintptr(a.Size), ptr(&a), 0); r == 0 {
		return 0
	}
	return a.Flags
}

func aturFilter(flags uint32) {
	a := aksesFilter{Size: uint32(unsafe.Sizeof(aksesFilter{}))}
	if r, _, _ := pSystemParametersInfoW.Call(spiGetFilterKeys, uintptr(a.Size), ptr(&a), 0); r == 0 {
		return
	}
	a.Flags = flags
	pSystemParametersInfoW.Call(spiSetFilterKeys, uintptr(a.Size), ptr(&a), 0)
}

func bersihkanClipboard(hwnd uintptr) {
	if r, _, _ := pOpenClipboard.Call(hwnd); r != 0 {
		pEmptyClipboard.Call()
		pCloseClipboard.Call()
	}
}
