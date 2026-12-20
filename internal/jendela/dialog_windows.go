//go:build windows

package jendela

import (
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comdlg32          = windows.NewLazySystemDLL("comdlg32.dll")
	pGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
)

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

const (
	ofnOverwritePrompt = 0x2
	ofnHideReadOnly    = 0x4
	ofnNoChangeDir     = 0x8
	ofnPathMustExist   = 0x800
	ofnFileMustExist   = 0x1000
	ofnExplorer        = 0x80000
)

// PilihBerkas membuka dialog berkas (modal, thread UI). selesai dipanggil di
// thread UI; ok=false bila dibatalkan.
func (j *Jendela) PilihBerkas(d DialogBerkas, selesai func(path string, ok bool)) {
	// "Berkas pengaturan (*.json)\0*.json\0Semua berkas (*.*)\0*.*\0\0"
	namaJenis, eks := d.jenis()
	var filter []uint16
	for _, s := range []string{namaJenis, "*." + eks, "Semua berkas (*.*)", "*.*"} {
		u, _ := windows.UTF16FromString(s)
		filter = append(filter, u...)
	}
	filter = append(filter, 0)

	buf := make([]uint16, 1024)
	if d.Simpan && d.NamaBawaan != "" {
		u, _ := windows.UTF16FromString(d.NamaBawaan)
		copy(buf, u)
	}
	awal := ""
	if home, err := os.UserHomeDir(); err == nil {
		awal = filepath.Join(home, "Documents")
	}
	judul, _ := windows.UTF16PtrFromString(d.Judul)
	ext, _ := windows.UTF16PtrFromString(eks)
	dir, _ := windows.UTF16PtrFromString(awal)
	o := openFileName{
		hwndOwner:       j.hwnd,
		lpstrFilter:     &filter[0],
		nFilterIndex:    1,
		lpstrFile:       &buf[0],
		nMaxFile:        uint32(len(buf)),
		lpstrInitialDir: dir,
		lpstrTitle:      judul,
		lpstrDefExt:     ext,
		flags:           ofnExplorer | ofnNoChangeDir | ofnHideReadOnly | ofnPathMustExist,
	}
	o.lStructSize = uint32(unsafe.Sizeof(o))
	proc := pGetOpenFileNameW
	if d.Simpan {
		proc = pGetSaveFileNameW
		o.flags |= ofnOverwritePrompt
	} else {
		o.flags |= ofnFileMustExist
	}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		selesai("", false)
		return
	}
	selesai(windows.UTF16ToString(buf), true)
}
