//go:build windows

package jendela

import (
	"syscall"
	"unsafe"
)

// Tirai: jendela gelap yang menutupi monitor tambahan selama ujian bila
// pengawas mengizinkan lebih dari satu monitor, supaya layar kedua tidak
// bisa dipakai untuk membuka catatan.

var (
	pEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	pBeginPaint          = user32.NewProc("BeginPaint")
	pEndPaint            = user32.NewProc("EndPaint")
	pFillRect            = user32.NewProc("FillRect")
	pDrawTextW           = user32.NewProc("DrawTextW")
	pGetClientRect       = user32.NewProc("GetClientRect")
	pCreateSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	pSetTextColor        = gdi32.NewProc("SetTextColor")
	pSetBkMode           = gdi32.NewProc("SetBkMode")
	pCreateFontW         = gdi32.NewProc("CreateFontW")
	pSelectObject        = gdi32.NewProc("SelectObject")

	tiraiTerdaftar bool
	kuasTirai      uintptr
	hurufTirai     uintptr
	tiraiCB        = syscall.NewCallback(tiraiProc)
	enumMonitorCB  = syscall.NewCallback(enumMonitor)
	kotakEnum      []rect
)

const (
	wmPaint         = 0x000F
	wmMouseActivate = 0x0021
	maNoActivate    = 3
	wsExToolWindow  = 0x00000080
	wsExNoActivate  = 0x08000000
	dtCenter        = 0x1
	dtVCenter       = 0x4
	dtSingleLine    = 0x20
	transparan      = 1
)

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

func tiraiProc(hwnd, pesan, wParam, lParam uintptr) uintptr {
	switch uint32(pesan) {
	case wmMouseActivate:
		return maNoActivate
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, ptr(&ps))
		var r rect
		pGetClientRect.Call(hwnd, ptr(&r))
		pFillRect.Call(hdc, ptr(&r), kuasTirai)
		pSetBkMode.Call(hdc, transparan)
		pSetTextColor.Call(hdc, rgb(0x8A, 0x9B, 0xB0))
		if hurufTirai != 0 {
			pSelectObject.Call(hdc, hurufTirai)
		}
		teks, _ := syscall.UTF16FromString("Layar ini dinonaktifkan selama ujian")
		pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&teks[0])), ^uintptr(0), ptr(&r), dtCenter|dtVCenter|dtSingleLine)
		pEndPaint.Call(hwnd, ptr(&ps))
		return 0
	case wmClose:
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, pesan, wParam, lParam)
	return r
}

func enumMonitor(hMon, hdc, lprc, data uintptr) uintptr {
	mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	pGetMonitorInfoW.Call(hMon, ptr(&mi))
	kotakEnum = append(kotakEnum, mi.rcMonitor)
	return 1
}

func semuaMonitor() []rect {
	kotakEnum = nil
	pEnumDisplayMonitors.Call(0, 0, enumMonitorCB, 0)
	return kotakEnum
}

// pasangTirai menutup semua monitor selain monitor jendela ujian.
func (k *penguncian) pasangTirai() {
	k.lepasTirai()
	hInst, _, _ := pGetModuleHandleW.Call(0)
	kelas := utf16("UjianOnlinePCTirai")
	if !tiraiTerdaftar {
		kuasTirai, _, _ = pCreateSolidBrush.Call(rgb(0x0B, 0x1A, 0x2D))
		hurufTirai, _, _ = pCreateFontW.Call(^uintptr(31), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16("Segoe UI"))))
		kursor, _, _ := pLoadCursorW.Call(0, idcArrow)
		wc := wndClassEx{
			cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			lpfnWndProc:   tiraiCB,
			hInstance:     hInst,
			hCursor:       kursor,
			hbrBackground: kuasTirai,
			lpszClassName: kelas,
		}
		pRegisterClassExW.Call(ptr(&wc))
		tiraiTerdaftar = true
	}
	utama := kotakMonitor(k.j.hwnd)
	for _, m := range semuaMonitor() {
		if m == utama {
			continue
		}
		h, _, _ := pCreateWindowExW.Call(
			wsExTopmost|wsExToolWindow|wsExNoActivate,
			uintptr(unsafe.Pointer(kelas)), 0,
			wsPopup|wsVisible,
			uintptr(m.Left), uintptr(m.Top), uintptr(m.Right-m.Left), uintptr(m.Bottom-m.Top),
			k.j.hwnd, 0, hInst, 0,
		)
		if h != 0 {
			k.tirai = append(k.tirai, h)
		}
	}
}

func (k *penguncian) lepasTirai() {
	for _, h := range k.tirai {
		pDestroyWindow.Call(h)
	}
	k.tirai = nil
}
