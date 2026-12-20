//go:build windows

package jendela

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pUpdateWindow                  = user32.NewProc("UpdateWindow")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pBringWindowToTop              = user32.NewProc("BringWindowToTop")
	pSetFocus                      = user32.NewProc("SetFocus")
	pGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput             = user32.NewProc("AttachThreadInput")
	pGetAncestor                   = user32.NewProc("GetAncestor")
	pIsIconic                      = user32.NewProc("IsIconic")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pLoadImageW                    = user32.NewProc("LoadImageW")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pSetWindowDisplayAffinity      = user32.NewProc("SetWindowDisplayAffinity")
	pSetWindowsHookExW             = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx           = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx                = user32.NewProc("CallNextHookEx")
	pGetAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	pSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	pOpenClipboard                 = user32.NewProc("OpenClipboard")
	pEmptyClipboard                = user32.NewProc("EmptyClipboard")
	pCloseClipboard                = user32.NewProc("CloseClipboard")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pGetClassNameW                 = user32.NewProc("GetClassNameW")

	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")

	pGetStockObject = gdi32.NewProc("GetStockObject")
)

const (
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsClipChildren = 0x02000000
	wsExAppWindow  = 0x00040000
	wsExTopmost    = 0x00000008

	csHRedraw = 0x2
	csVRedraw = 0x1

	wmDestroy         = 0x0002
	wmMove            = 0x0003
	wmSize            = 0x0005
	wmSetFocus        = 0x0007
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	wmActivateApp     = 0x001C
	wmDisplayChange   = 0x007E
	wmSysCommand      = 0x0112
	wmTimer           = 0x0113
	wmApp             = 0x8000
	wmJalankan        = wmApp + 1

	scSize         = 0xF000
	scMove         = 0xF010
	scMinimize     = 0xF020
	scMaximize     = 0xF030
	scClose        = 0xF060
	scKeyMenu      = 0xF100
	scTaskList     = 0xF130
	scScreenSave   = 0xF140
	scMonitorPower = 0xF170

	swShow    = 5
	swRestore = 9

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoActivate   = 0x0010
	swpShowWindow   = 0x0040
	swpFrameChanged = 0x0020

	hwndTopmost   = ^uintptr(0)     // -1
	hwndNoTopmost = ^uintptr(0) - 1 // -2

	gaRoot      = 2
	gaRootOwner = 3

	monitorDefaultToPrimary = 1
	monitorDefaultToNearest = 2

	smCMonitors = 80

	wdaNone               = 0x0
	wdaMonitor            = 0x1
	wdaExcludeFromCapture = 0x11

	idcArrow      = 32512
	blackBrush    = 4
	imageIcon     = 1
	lrDefaultSize = 0x40
	lrShared      = 0x8000
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	private uint32
}

type rect struct{ Left, Top, Right, Bottom int32 }

type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func ptr[T any](v *T) uintptr { return uintptr(unsafe.Pointer(v)) }

// aturDPI: koordinat jendela dalam piksel fisik (WebView2 memakai mode raw
// pixels) supaya tampilan tajam di layar 125%/150%.
func aturDPI() {
	const perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	if pSetProcessDpiAwarenessContext.Find() == nil {
		if r, _, _ := pSetProcessDpiAwarenessContext.Call(perMonitorV2); r != 0 {
			return
		}
	}
	pSetProcessDPIAware.Call()
}

// kotakMonitor area monitor tempat jendela berada (atau monitor utama).
func kotakMonitor(hwnd uintptr) rect {
	var mon uintptr
	if hwnd != 0 {
		mon, _, _ = pMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	} else {
		mon, _, _ = pMonitorFromPoint.Call(0, monitorDefaultToPrimary)
	}
	mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	pGetMonitorInfoW.Call(mon, ptr(&mi))
	return mi.rcMonitor
}

func jumlahMonitor() int {
	n, _, _ := pGetSystemMetrics.Call(smCMonitors)
	return int(n)
}

func threadSekarang() uintptr {
	t, _, _ := pGetCurrentThreadId.Call()
	return t
}

func pidJendela(hwnd uintptr) (uint32, uintptr) {
	var pid uint32
	tid, _, _ := pGetWindowThreadProcessId.Call(hwnd, ptr(&pid))
	return pid, tid
}

func namaKelas(hwnd uintptr) string {
	buf := make([]uint16, 256)
	pGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

// namaProsesJendela untuk catatan pelanggaran ("chrome.exe" dsb).
func namaProsesJendela(hwnd uintptr) string {
	if hwnd == 0 {
		return "layar sistem (Ctrl+Alt+Del / UAC / layar kunci)"
	}
	pid, _ := pidJendela(hwnd)
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return namaKelas(hwnd)
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return namaKelas(hwnd)
	}
	p := windows.UTF16ToString(buf[:n])
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '\\' {
			return p[i+1:]
		}
	}
	return p
}
