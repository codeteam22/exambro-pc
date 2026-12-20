//go:build windows

package jendela

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
)

// Jendela utama aplikasi (hanya satu per proses).
type Jendela struct {
	hwnd  uintptr
	cr    *edge.Chromium
	wv    *edge.ICoreWebView2
	opsi  Opsi
	p     Penanganan
	siap  bool
	pidWV uint32
	// dlmAman > 0: sedang di dalam j.aman — galat WebView2 dilempar sebagai
	// panic lalu ditangkap, bukan menutup aplikasi.
	dlmAman int
	// antiTangkap: jendela disembunyikan dari tangkapan layar juga di luar
	// ujian (beranda), kecuali pengawas mengizinkan screenshot.
	antiTangkap bool

	mu      sync.Mutex
	antrean []func()

	kunci *penguncian
}

var aktif *Jendela

// Prasyarat memastikan mesin peramban Chromium (Microsoft Edge WebView2)
// tersedia: dari folder versi tetap bila folder tidak kosong, selain itu
// Evergreen Runtime yang terpasang di Windows. Mengembalikan versi mesin.
func Prasyarat(folder string) (string, error) {
	v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(folder)
	if err != nil || v == "" {
		if folder != "" {
			return "", fmt.Errorf("mesin peramban di folder %s tidak dapat dipakai (periksa versi 64/32-bit)", folder)
		}
		return "", errors.New("Mesin peramban Microsoft Edge WebView2 (Chromium) belum terpasang")
	}
	return v, nil
}

// TautanPrasyarat alamat unduhan WebView2 Runtime.
const TautanPrasyarat = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

// Jalankan membuat jendela dan menjalankan loop pesan sampai jendela ditutup.
// Harus dipanggil dari goroutine utama yang sudah runtime.LockOSThread().
func Jalankan(opsi Opsi, p Penanganan) (*Jendela, func() error, error) {
	aturDPI()
	j := &Jendela{opsi: opsi, p: p}
	j.kunci = &penguncian{j: j}
	aktif = j
	if err := j.buatJendela(); err != nil {
		return nil, nil, err
	}
	loop := func() error {
		if err := j.pasangPeramban(); err != nil {
			return err
		}
		var m msg
		for {
			r, _, _ := pGetMessageW.Call(ptr(&m), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			pTranslateMessage.Call(ptr(&m))
			pDispatchMessageW.Call(ptr(&m))
		}
		j.kunci.nonaktifkan()
		return nil
	}
	return j, loop, nil
}

func (j *Jendela) buatJendela() error {
	hInst, _, _ := pGetModuleHandleW.Call(0)
	kursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	latar, _, _ := pGetStockObject.Call(blackBrush)
	ikon, _, _ := pLoadImageW.Call(hInst, uintptr(unsafe.Pointer(utf16("APP"))), imageIcon, 0, 0, lrDefaultSize|lrShared)
	kelas := utf16("UjianOnlinePCJendela")
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		style:         csHRedraw | csVRedraw,
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hIcon:         ikon,
		hIconSm:       ikon,
		hCursor:       kursor,
		hbrBackground: latar,
		lpszClassName: kelas,
	}
	if r, _, err := pRegisterClassExW.Call(ptr(&wc)); r == 0 {
		return fmt.Errorf("RegisterClassEx: %v", err)
	}
	k := kotakMonitor(0)
	hwnd, _, err := pCreateWindowExW.Call(
		wsExAppWindow,
		uintptr(unsafe.Pointer(kelas)),
		uintptr(unsafe.Pointer(utf16(j.opsi.Judul))),
		wsPopup|wsVisible|wsClipChildren,
		uintptr(k.Left), uintptr(k.Top), uintptr(k.Right-k.Left), uintptr(k.Bottom-k.Top),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %v", err)
	}
	j.hwnd = hwnd
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)
	pSetForegroundWindow.Call(hwnd)
	return nil
}

func (j *Jendela) pasangPeramban() error {
	cr := edge.NewChromium()
	j.cr = cr
	cr.DataPath = j.opsi.FolderData
	cr.BrowserPath = j.opsi.FolderMesin
	cr.Debug = j.opsi.DevTools
	cr.AdditionalBrowserArgs = []string{
		"--autoplay-policy=no-user-gesture-required", // soal listening + bunyi keluar aplikasi
		"--disable-features=msSmartScreenProtection,msEdgeTranslate",
	}
	if j.opsi.AbaikanSertifikat {
		cr.AdditionalBrowserArgs = append(cr.AdditionalBrowserArgs, "--ignore-certificate-errors")
	}
	if (j.opsi.IzinkanKamera || j.opsi.IzinkanMikrofon) && len(j.opsi.AsalAman) > 0 {
		// getUserMedia hanya jalan di konteks aman; server CBT LAN biasanya http://.
		cr.AdditionalBrowserArgs = append(cr.AdditionalBrowserArgs,
			"--unsafely-treat-insecure-origin-as-secure="+strings.Join(j.opsi.AsalAman, ","))
	}
	var galatFatal error
	cr.SetErrorCallback(func(err error) {
		log.Printf("[WebView2] %v", err)
		if !j.siap && galatFatal == nil {
			galatFatal = err
		}
		// go-webview2 asli memanggil os.Exit(1) setelah callback ini untuk
		// galat APA PUN; salinan tertambal (third_party/go-webview2) hanya
		// melakukannya sebelum WebView2 siap. Di dalam j.aman, sisa fungsi
		// tetap dibatalkan lewat panic.
		if j.dlmAman > 0 {
			panic(galatPeramban{err})
		}
	})
	cr.MessageCallback = func(pesan string, sender *edge.ICoreWebView2, args *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		sumber, _ := args.GetSource()
		if j.p.Pesan != nil {
			j.p.Pesan(sumber, pesan)
		}
	}
	cr.NavigationCompletedCallback = func(sender *edge.ICoreWebView2, args *edge.ICoreWebView2NavigationCompletedEventArgs) {
		a := uintptr(unsafe.Pointer(args))
		sukses := comBool(a, idxNavDoneGetIsSuccess)
		kode := comInt(a, idxNavDoneGetWebErrStatus)
		u, _ := sender.GetSource()
		if j.p.NavigasiSelesai != nil {
			j.p.NavigasiSelesai(u, sukses, kode)
		}
	}
	cr.ProcessFailedCallback = func(sender *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
		u, _ := sender.GetSource()
		if j.p.NavigasiSelesai != nil {
			j.p.NavigasiSelesai(u, false, -1)
		}
	}

	if !cr.Embed(j.hwnd) || cr.GetController() == nil {
		if galatFatal == nil {
			galatFatal = errors.New("mesin peramban gagal dimuat")
		}
		return galatFatal
	}
	wv, err := cr.GetController().GetCoreWebView2()
	if err != nil {
		return err
	}
	j.wv = wv
	j.pidWV = browserPID(uintptr(unsafe.Pointer(wv)))
	cr.Resize()

	// Pengaturan mesin peramban.
	if s, err := cr.GetSettings(); err == nil {
		_ = s.PutAreDevToolsEnabled(j.opsi.DevTools)
		_ = s.PutAreDefaultContextMenusEnabled(j.opsi.DevTools)
		_ = s.PutIsStatusBarEnabled(false)
		_ = s.PutAreBrowserAcceleratorKeysEnabled(j.opsi.DevTools) // Ctrl+P, Ctrl+F, F12, Ctrl+U, Ctrl+S ...
		_ = s.PutIsZoomControlEnabled(j.opsi.IzinkanZoom)
		_ = s.PutIsBuiltInErrorPageEnabled(false) // halaman galat kita sendiri
		_ = s.PutAreHostObjectsAllowed(false)
		_ = s.PutIsWebMessageEnabled(true)
		_ = s.PutAreDefaultScriptDialogsEnabled(true)
		if j.opsi.UserAgentTambahan != "" {
			if err := tambahUserAgent(uintptr(unsafe.Pointer(s)), j.opsi.UserAgentTambahan); err != nil {
				log.Printf("user-agent: %v", err)
			}
		}
	}
	_ = cr.PutIsSwipeNavigationEnabled(false)
	_ = cr.PutIsGeneralAutofillEnabled(false)
	_ = cr.PutIsPasswordAutosaveEnabled(false)
	_ = cr.AllowExternalDrag(false)

	// Izin perangkat: semua ditolak kecuali kamera/mikrofon bila diizinkan.
	for _, k := range []edge.CoreWebView2PermissionKind{
		edge.CoreWebView2PermissionKindGeolocation, edge.CoreWebView2PermissionKindNotifications,
		edge.CoreWebView2PermissionKindOtherSensors, edge.CoreWebView2PermissionKindClipboardRead,
		edge.CoreWebView2PermissionKindUnknownPermission,
	} {
		cr.SetPermission(k, edge.CoreWebView2PermissionStateDeny)
	}
	kamera := edge.CoreWebView2PermissionStateDeny
	if j.opsi.IzinkanKamera {
		kamera = edge.CoreWebView2PermissionStateAllow
	}
	mikrofon := edge.CoreWebView2PermissionStateDeny
	if j.opsi.IzinkanMikrofon {
		mikrofon = edge.CoreWebView2PermissionStateAllow
	}
	cr.SetPermission(edge.CoreWebView2PermissionKindCamera, kamera)
	cr.SetPermission(edge.CoreWebView2PermissionKindMicrophone, mikrofon)

	// Sesi login lama (siswa sebelumnya di PC lab yang sama) dibuang.
	if cm, err := cr.GetCookieManager(); err == nil && cm != nil {
		_ = cm.DeleteAllCookies()
	}

	j.pasangEventTambahan(uintptr(unsafe.Pointer(wv)))
	if j.opsi.SkripAwal != "" {
		cr.Init(j.opsi.SkripAwal)
	}
	j.siap = true
	j.Fokus()
	if j.p.Siap != nil {
		j.p.Siap()
	}
	return nil
}

// ---- API publik (thread UI) -------------------------------------------------

// galatPeramban galat WebView2 yang diabaikan (lihat SetErrorCallback).
type galatPeramban struct{ error }

// aman menjalankan fn; galat WebView2 di dalamnya dicatat saja, tidak
// menutup aplikasi (thread UI).
func (j *Jendela) aman(fn func()) {
	if j.cr == nil || !j.siap {
		return
	}
	j.dlmAman++
	defer func() {
		j.dlmAman--
		if r := recover(); r != nil {
			if _, ok := r.(galatPeramban); !ok {
				panic(r)
			}
		}
	}()
	fn()
}

// Navigasi membuka URL di jendela utama.
func (j *Jendela) Navigasi(u string) { j.aman(func() { j.cr.Navigate(u) }) }

// Eval menjalankan JavaScript di halaman aktif.
func (j *Jendela) Eval(js string) { j.aman(func() { j.cr.Eval(js) }) }

// Bisukan membisukan/menyalakan suara halaman (ICoreWebView2_8.IsMuted).
func (j *Jendela) Bisukan(bisu bool) {
	if j.wv == nil || !j.siap {
		return
	}
	if err := aturBisu(uintptr(unsafe.Pointer(j.wv)), bisu); err != nil {
		log.Printf("bisukan suara: %v", err)
	}
}

// Fokus memindahkan fokus keyboard ke halaman.
func (j *Jendela) Fokus() { j.aman(func() { j.cr.Focus() }) }

// Tutup menutup jendela; loop pesan berakhir.
func (j *Jendela) Tutup() {
	j.kunci.nonaktifkan()
	pDestroyWindow.Call(j.hwnd)
}

// Kirim menjalankan fn di thread UI (aman dipanggil dari goroutine mana saja).
func (j *Jendela) Kirim(fn func()) {
	j.mu.Lock()
	j.antrean = append(j.antrean, fn)
	j.mu.Unlock()
	pPostMessageW.Call(j.hwnd, wmJalankan, 0, 0)
}

func (j *Jendela) jalankanAntrean() {
	j.mu.Lock()
	daftar := j.antrean
	j.antrean = nil
	j.mu.Unlock()
	for _, fn := range daftar {
		fn()
	}
}

// AktifkanKunci menyalakan penguncian sistem (thread UI).
func (j *Jendela) AktifkanKunci(o OpsiKunci) error { return j.kunci.aktifkan(o) }

// NonaktifkanKunci mematikan penguncian dan memulihkan pengaturan sistem.
func (j *Jendela) NonaktifkanKunci() { j.kunci.nonaktifkan() }

// Terkunci menandakan penguncian sedang aktif.
func (j *Jendela) Terkunci() bool { return j.kunci.aktif }

// JumlahMonitor yang terpasang.
func (j *Jendela) JumlahMonitor() int { return jumlahMonitor() }

// AturAntiTangkap menyembunyikan jendela dari tangkapan layar/rekaman
// (PrintScreen, Snipping Tool, OBS → hitam) sejak beranda, bukan hanya saat
// ujian terkunci (thread UI).
func (j *Jendela) AturAntiTangkap(aktif bool) {
	j.antiTangkap = aktif
	if !j.kunci.aktif {
		aturAfinitas(j.hwnd, aktif)
	}
}

// AturMikrofon mengizinkan/menolak mikrofon untuk permintaan berikutnya
// (thread UI). Server http:// baru bisa memakai mikrofon setelah aplikasi
// dibuka ulang bila sebelumnya kamera & mikrofon sama-sama ditolak.
func (j *Jendela) AturMikrofon(izin bool) {
	j.opsi.IzinkanMikrofon = izin
	if j.cr == nil {
		return
	}
	s := edge.CoreWebView2PermissionStateDeny
	if izin {
		s = edge.CoreWebView2PermissionStateAllow
	}
	j.cr.SetPermission(edge.CoreWebView2PermissionKindMicrophone, s)
}

// AturDevTools menyalakan/mematikan alat pengembang tanpa membuka ulang
// aplikasi (thread UI).
func (j *Jendela) AturDevTools(aktif bool) {
	j.opsi.DevTools = aktif
	if j.cr == nil {
		return
	}
	if s, err := j.cr.GetSettings(); err == nil {
		_ = s.PutAreDevToolsEnabled(aktif)
		_ = s.PutAreDefaultContextMenusEnabled(aktif)
		_ = s.PutAreBrowserAcceleratorKeysEnabled(aktif)
	}
}

func aturAfinitas(hwnd uintptr, sembunyi bool) {
	if !sembunyi {
		pSetWindowDisplayAffinity.Call(hwnd, wdaNone)
		return
	}
	if r, _, _ := pSetWindowDisplayAffinity.Call(hwnd, wdaExcludeFromCapture); r == 0 {
		pSetWindowDisplayAffinity.Call(hwnd, wdaMonitor) // Windows 10 lama
	}
}

// BersihkanClipboard mengosongkan papan klip.
func (j *Jendela) BersihkanClipboard() { bersihkanClipboard(j.hwnd) }

// ---- prosedur jendela -------------------------------------------------------

func wndProc(hwnd, pesan, wParam, lParam uintptr) uintptr {
	j := aktif
	if j == nil || j.hwnd != hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, pesan, wParam, lParam)
		return r
	}
	switch uint32(pesan) {
	case wmJalankan:
		j.jalankanAntrean()
		return 0
	case wmSize:
		j.aman(func() { j.cr.Resize() })
		return 0
	case wmMove:
		if j.cr != nil && j.siap {
			_ = j.cr.NotifyParentWindowPositionChanged()
		}
	case wmSetFocus:
		j.Fokus()
		return 0
	case wmClose:
		if j.p.MintaTutup != nil {
			j.p.MintaTutup()
		}
		return 0 // jangan biarkan Windows menutup jendela sendiri
	case wmDestroy:
		j.kunci.nonaktifkan()
		pPostQuitMessage.Call(0)
		return 0
	case wmSysCommand:
		switch wParam & 0xFFF0 {
		case scClose, scMinimize, scMaximize, scMove, scSize, scKeyMenu, scTaskList, scScreenSave, scMonitorPower:
			return 0
		}
	case wmTimer:
		if wParam == idTimerJaga {
			j.kunci.jaga()
			return 0
		}
	case wmDisplayChange:
		j.pasLayar()
		return 0
	case wmQueryEndSession:
		return 1 // izinkan komputer dimatikan
	case wmEndSession:
		if wParam != 0 {
			j.kunci.nonaktifkan()
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, pesan, wParam, lParam)
	return r
}

// pasLayar menyesuaikan jendela ke monitor (setelah resolusi berubah).
func (j *Jendela) pasLayar() {
	k := kotakMonitor(j.hwnd)
	sisip := hwndNoTopmost
	if j.kunci.aktif {
		sisip = hwndTopmost
	}
	pSetWindowPos.Call(j.hwnd, sisip, uintptr(k.Left), uintptr(k.Top),
		uintptr(k.Right-k.Left), uintptr(k.Bottom-k.Top), swpShowWindow|swpFrameChanged)
	if j.kunci.aktif && j.kunci.opsi.TutupMonitorLain {
		j.kunci.pasangTirai() // monitor dicabut/dipasang saat ujian
	}
}
