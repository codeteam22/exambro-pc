//go:build linux

package jendela

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <stdlib.h>
#include "jendela_linux.h"
*/
import "C"

import (
	"errors"
	"sync"
	"unsafe"
)

// Jendela utama aplikasi (Linux).
type Jendela struct {
	opsi Opsi
	p    Penanganan

	mu      sync.Mutex
	antrean map[uintptr]func()
	nomor   uintptr

	terkunci bool
}

var aktif *Jendela

// TautanPrasyarat petunjuk pemasangan WebKitGTK.
const TautanPrasyarat = "https://webkitgtk.org/"

// Prasyarat memastikan tampilan grafis & WebKitGTK tersedia.
func Prasyarat(folder string) (string, error) {
	if C.ex_init() == 0 {
		return "", errors.New("Tidak ada tampilan grafis (DISPLAY/WAYLAND_DISPLAY). Jalankan dari sesi desktop.\nBila pustaka belum ada: sudo apt install libwebkit2gtk-4.1-0")
	}
	v := C.ex_versi_webkit()
	defer C.free(unsafe.Pointer(v))
	return C.GoString(v), nil
}

// Pulihkan: Linux tidak mengubah pengaturan sistem permanen.
func Pulihkan() bool { return false }

// Jalankan membuat jendela; loop berjalan sampai Tutup dipanggil.
func Jalankan(opsi Opsi, p Penanganan) (*Jendela, func() error, error) {
	j := &Jendela{opsi: opsi, p: p, antrean: map[uintptr]func(){}}
	aktif = j
	loop := func() error {
		judul := C.CString(opsi.Judul)
		ua := C.CString(opsi.UserAgentTambahan)
		data := C.CString(opsi.FolderData)
		skrip := C.CString(opsi.SkripAwal)
		defer func() {
			C.free(unsafe.Pointer(judul))
			C.free(unsafe.Pointer(ua))
			C.free(unsafe.Pointer(data))
			C.free(unsafe.Pointer(skrip))
		}()
		C.ex_buat(judul, ua, cbool(opsi.DevTools), cbool(opsi.IzinkanZoom), cbool(opsi.IzinkanKamera), cbool(opsi.IzinkanMikrofon), cbool(opsi.AbaikanSertifikat), data, skrip)
		C.ex_jalankan()
		return nil
	}
	return j, loop, nil
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// Navigasi membuka URL.
func (j *Jendela) Navigasi(u string) {
	c := C.CString(u)
	defer C.free(unsafe.Pointer(c))
	C.ex_navigasi(c)
}

// Eval menjalankan JavaScript di halaman aktif.
func (j *Jendela) Eval(js string) {
	c := C.CString(js)
	defer C.free(unsafe.Pointer(c))
	C.ex_eval(c)
}

// Fokus mengembalikan fokus ke jendela.
func (j *Jendela) Fokus() { C.ex_fokus() }

// Bisukan membisukan/menyalakan suara halaman.
func (j *Jendela) Bisukan(bisu bool) { C.ex_bisukan(cbool(bisu)) }

// Tutup mengakhiri loop GTK.
func (j *Jendela) Tutup() { C.ex_keluar() }

// Kirim menjalankan fn di thread UI.
func (j *Jendela) Kirim(fn func()) {
	j.mu.Lock()
	j.nomor++
	id := j.nomor
	j.antrean[id] = fn
	j.mu.Unlock()
	C.ex_kirim(C.uintptr_t(id))
}

// AktifkanKunci: layar penuh, selalu di atas, tangkap keyboard, jaga fokus.
func (j *Jendela) AktifkanKunci(o OpsiKunci) error {
	j.terkunci = true
	C.ex_kunci(1, cbool(o.IzinkanScreenshot))
	return nil
}

// NonaktifkanKunci melepas penguncian.
func (j *Jendela) NonaktifkanKunci() {
	j.terkunci = false
	C.ex_kunci(0, 0)
}

// Terkunci menandakan penguncian aktif.
func (j *Jendela) Terkunci() bool { return j.terkunci }

// JumlahMonitor dari GDK (thread UI).
func (j *Jendela) JumlahMonitor() int { return int(C.ex_jumlah_monitor()) }

// BersihkanClipboard mengosongkan papan klip.
func (j *Jendela) BersihkanClipboard() { C.ex_bersihkan_clipboard() }

// AturAntiTangkap: X11/Wayland tidak punya cara menyembunyikan jendela dari
// tangkapan layar; PrintScreen tetap diblokir selama ujian terkunci.
func (j *Jendela) AturAntiTangkap(aktif bool) {}

// AturMikrofon mengizinkan/menolak mikrofon untuk permintaan berikutnya (thread UI).
func (j *Jendela) AturMikrofon(izin bool) { C.ex_mikrofon(cbool(izin)) }

// AturDevTools menyalakan/mematikan alat pengembang (thread UI).
func (j *Jendela) AturDevTools(aktif bool) { C.ex_devtools(cbool(aktif)) }

// ---- callback dari C ----------------------------------------------------------

//export goSiap
func goSiap() {
	if aktif != nil && aktif.p.Siap != nil {
		aktif.p.Siap()
	}
}

//export goPesan
func goPesan(isi, uri *C.char) {
	if aktif != nil && aktif.p.Pesan != nil {
		aktif.p.Pesan(C.GoString(uri), C.GoString(isi))
	}
}

//export goIzinkanNavigasi
func goIzinkanNavigasi(uri *C.char, baru C.int) C.int {
	if aktif == nil || aktif.p.IzinkanNavigasi == nil {
		return 1
	}
	return cbool(aktif.p.IzinkanNavigasi(C.GoString(uri), baru != 0))
}

//export goNavigasiSelesai
func goNavigasiSelesai(uri *C.char, sukses, kode C.int) {
	if aktif != nil && aktif.p.NavigasiSelesai != nil {
		aktif.p.NavigasiSelesai(C.GoString(uri), sukses != 0, int(kode))
	}
}

//export goPelanggaran
func goPelanggaran(jenis, detail *C.char) {
	if aktif != nil && aktif.p.Pelanggaran != nil {
		aktif.p.Pelanggaran(C.GoString(jenis), C.GoString(detail))
	}
}

//export goInfo
func goInfo(p *C.char) {
	if aktif != nil && aktif.p.Info != nil {
		aktif.p.Info(C.GoString(p))
	}
}

//export goMintaTutup
func goMintaTutup() {
	if aktif != nil && aktif.p.MintaTutup != nil {
		aktif.p.MintaTutup()
	}
}

//export goJalankan
func goJalankan(id C.uintptr_t) {
	j := aktif
	if j == nil {
		return
	}
	j.mu.Lock()
	fn := j.antrean[uintptr(id)]
	delete(j.antrean, uintptr(id))
	j.mu.Unlock()
	if fn != nil {
		fn()
	}
}
