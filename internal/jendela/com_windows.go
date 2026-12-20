//go:build windows

package jendela

// Pustaka go-webview2 belum menyediakan event NavigationStarting,
// NewWindowRequested, dan DownloadStarting — padahal ketiganya inti dari
// exambro (mengunci situs, mencegah jendela popup, memblokir unduhan yang
// bisa dipakai membuka aplikasi lain). Di sini kita memanggil vtable COM
// WebView2 secara langsung. Urutan indeks mengikuti WebView2.h:
//
//	ICoreWebView2        : 0-2 IUnknown, 7 add_NavigationStarting,
//	                       37 get_BrowserProcessId, 44 add_NewWindowRequested
//	ICoreWebView2_2..._4 : 75 add_DownloadStarting (ICoreWebView2_4)

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	idxAddNavigationStarting  = 7
	idxGetBrowserProcessID    = 37
	idxAddNewWindowRequested  = 44
	idxAddDownloadStarting    = 75 // pada ICoreWebView2_4
	idxNavStartGetURI         = 3
	idxNavStartPutCancel      = 8
	idxNewWinGetURI           = 3
	idxNewWinPutHandled       = 6
	idxDownloadPutCancel      = 5
	idxNavDoneGetIsSuccess    = 3
	idxNavDoneGetWebErrStatus = 4
)

// IID_ICoreWebView2_4 {20D02D59-6DF2-42DC-BD06-F98A694B1302}
var iidCoreWebView2_4 = windows.GUID{
	Data1: 0x20d02d59, Data2: 0x6df2, Data3: 0x42dc,
	Data4: [8]byte{0xbd, 0x06, 0xf9, 0x8a, 0x69, 0x4b, 0x13, 0x02},
}

// comCall memanggil metode ke-idx pada vtable objek COM.
func comCall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// comString membaca properti LPWSTR lalu membebaskan memorinya.
func comString(obj uintptr, idx int) string {
	var p *uint16
	if hr := comCall(obj, idx, uintptr(unsafe.Pointer(&p))); int32(hr) < 0 || p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return s
}

func comBool(obj uintptr, idx int) bool {
	var b int32
	comCall(obj, idx, uintptr(unsafe.Pointer(&b)))
	return b != 0
}

func comInt(obj uintptr, idx int) int {
	var v int32
	comCall(obj, idx, uintptr(unsafe.Pointer(&v)))
	return int(v)
}

// penangananCOM objek event handler COM minimal (IUnknown + Invoke).
type penangananCOM struct {
	vtbl *vtblPenanganan
	fn   func(sender, args uintptr)
}

type vtblPenanganan struct {
	QueryInterface, AddRef, Release, Invoke uintptr
}

var (
	vtblBersama = &vtblPenanganan{
		QueryInterface: syscall.NewCallback(func(this, riid, obj uintptr) uintptr {
			*(*uintptr)(unsafe.Pointer(obj)) = this
			return 0
		}),
		AddRef:  syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
		Release: syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
		Invoke: syscall.NewCallback(func(this, sender, args uintptr) uintptr {
			h := (*penangananCOM)(unsafe.Pointer(this))
			if h.fn != nil {
				h.fn(sender, args)
			}
			return 0
		}),
	}
	// penahan supaya handler tidak dibersihkan GC selama aplikasi hidup.
	penahan []*penangananCOM
)

func daftarEvent(obj uintptr, idx int, fn func(sender, args uintptr)) bool {
	h := &penangananCOM{vtbl: vtblBersama, fn: fn}
	penahan = append(penahan, h)
	var token int64
	hr := comCall(obj, idx, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&token)))
	return int32(hr) >= 0
}

// pasangEventTambahan mendaftarkan event yang tidak disediakan pustaka.
func (j *Jendela) pasangEventTambahan(wv uintptr) {
	daftarEvent(wv, idxAddNavigationStarting, func(_, args uintptr) {
		uri := comString(args, idxNavStartGetURI)
		if j.p.IzinkanNavigasi != nil && !j.p.IzinkanNavigasi(uri, false) {
			comCall(args, idxNavStartPutCancel, 1)
		}
	})

	daftarEvent(wv, idxAddNewWindowRequested, func(_, args uintptr) {
		uri := comString(args, idxNewWinGetURI)
		// Jangan pernah membuat jendela kedua: buka di jendela utama bila
		// alamatnya diizinkan.
		comCall(args, idxNewWinPutHandled, 1)
		if uri != "" && (j.p.IzinkanNavigasi == nil || j.p.IzinkanNavigasi(uri, true)) {
			j.Navigasi(uri)
		}
	})

	var wv4 uintptr
	if hr := comCall(wv, 0, uintptr(unsafe.Pointer(&iidCoreWebView2_4)), uintptr(unsafe.Pointer(&wv4))); int32(hr) >= 0 && wv4 != 0 {
		daftarEvent(wv4, idxAddDownloadStarting, func(_, args uintptr) {
			comCall(args, idxDownloadPutCancel, 1)
			if j.p.Info != nil {
				j.p.Info("Unduhan file diblokir selama ujian.")
			}
		})
	}
}

// IID_ICoreWebView2_8 {E9632730-6E1E-43AB-B7B8-7B2C9E62E094}: suara halaman.
var iidCoreWebView2_8 = windows.GUID{
	Data1: 0xE9632730, Data2: 0x6E1E, Data3: 0x43AB,
	Data4: [8]byte{0xB7, 0xB8, 0x7B, 0x2C, 0x9E, 0x62, 0xE0, 0x94},
}

const (
	idxGetIsMuted = 83 // ICoreWebView2_8
	idxPutIsMuted = 84
)

// aturBisu mengatur IsMuted dan memastikan nilainya benar-benar berubah.
func aturBisu(wv uintptr, bisu bool) error {
	var wv8 uintptr
	if hr := comCall(wv, 0, uintptr(unsafe.Pointer(&iidCoreWebView2_8)), uintptr(unsafe.Pointer(&wv8))); int32(hr) < 0 || wv8 == 0 {
		return fmt.Errorf("ICoreWebView2_8 tidak tersedia (hr %#x)", hr)
	}
	defer comCall(wv8, 2) // Release
	v := uintptr(0)
	if bisu {
		v = 1
	}
	if hr := comCall(wv8, idxPutIsMuted, v); int32(hr) < 0 {
		return fmt.Errorf("put_IsMuted gagal (hr %#x)", hr)
	}
	if comBool(wv8, idxGetIsMuted) != bisu {
		return errors.New("status bisu tidak berubah")
	}
	return nil
}

// IID_ICoreWebView2Settings2 {EE9A0F68-F46C-4E32-AC23-EF8CAC224D2A}
var iidSettings2 = windows.GUID{
	Data1: 0xee9a0f68, Data2: 0xf46c, Data3: 0x4e32,
	Data4: [8]byte{0xac, 0x23, 0xef, 0x8c, 0xac, 0x22, 0x4d, 0x2a},
}

// tambahUserAgent menempelkan teks ke User-Agent bawaan. (GetUserAgent di
// go-webview2 v1.0.23 mengirim pointer nil sehingga selalu gagal.)
func tambahUserAgent(settings uintptr, tambahan string) error {
	var s2 uintptr
	if hr := comCall(settings, 0, uintptr(unsafe.Pointer(&iidSettings2)), uintptr(unsafe.Pointer(&s2))); int32(hr) < 0 || s2 == 0 {
		return fmt.Errorf("ICoreWebView2Settings2 tidak tersedia (0x%x)", hr)
	}
	defer comCall(s2, 2)    // Release
	ua := comString(s2, 21) // get_UserAgent
	if ua == "" {
		return fmt.Errorf("User-Agent bawaan kosong")
	}
	p, err := windows.UTF16PtrFromString(strings.TrimSpace(ua + " " + tambahan))
	if err != nil {
		return err
	}
	if hr := comCall(s2, 22, uintptr(unsafe.Pointer(p))); int32(hr) < 0 { // put_UserAgent
		return fmt.Errorf("put_UserAgent gagal (0x%x)", hr)
	}
	return nil
}

func browserPID(wv uintptr) uint32 {
	var pid uint32
	comCall(wv, idxGetBrowserProcessID, uintptr(unsafe.Pointer(&pid)))
	return pid
}
