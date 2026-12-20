package sistem

// Status Bluetooth lewat WinRT Windows.Devices.Radios (hanya membaca, tidak
// pernah mengubah radio) dan WiFi lewat Native Wifi API (wlanapi.dll).

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modCombase              = windows.NewLazySystemDLL("combase.dll")
	pRoInitialize           = modCombase.NewProc("RoInitialize")
	pRoUninitialize         = modCombase.NewProc("RoUninitialize")
	pRoGetActivationFactory = modCombase.NewProc("RoGetActivationFactory")
	pWindowsCreateString    = modCombase.NewProc("WindowsCreateString")
	pWindowsDeleteString    = modCombase.NewProc("WindowsDeleteString")

	modWlan             = windows.NewLazySystemDLL("wlanapi.dll")
	pWlanOpenHandle     = modWlan.NewProc("WlanOpenHandle")
	pWlanCloseHandle    = modWlan.NewProc("WlanCloseHandle")
	pWlanEnumInterfaces = modWlan.NewProc("WlanEnumInterfaces")
	pWlanQueryInterface = modWlan.NewProc("WlanQueryInterface")
	pWlanFreeMemory     = modWlan.NewProc("WlanFreeMemory")
)

var (
	// IRadioStatics {5FB6A12E-67CB-46AE-AAE9-65919F86EFF4}
	iidRadioStatics = windows.GUID{Data1: 0x5FB6A12E, Data2: 0x67CB, Data3: 0x46AE, Data4: [8]byte{0xAA, 0xE9, 0x65, 0x91, 0x9F, 0x86, 0xEF, 0xF4}}
	// IAsyncInfo {00000036-0000-0000-C000-000000000046}
	iidAsyncInfo = windows.GUID{Data1: 0x00000036, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	rpcEChangedMode = 0x80010106
	radioKindBT     = 3 // Windows.Devices.Radios.RadioKind.Bluetooth
	radioStateOn    = 1 // RadioState.On
)

// metode alamat fungsi ke-idx pada vtable objek COM. Pemanggilan memakai
// syscall.SyscallN langsung dengan uintptr(unsafe.Pointer(&x)) di ekspresi
// panggilan, supaya penunjuk tetap sah.
func metode(obj uintptr, idx int) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
}

func lepasCOM(obj uintptr) {
	if obj != 0 {
		syscall.SyscallN(metode(obj, 2), obj)
	}
}

func gagalHR(hr uintptr) bool { return int32(hr) < 0 }

// Bluetooth: ada = komputer punya radio Bluetooth, nyala = sedang menyala.
func Bluetooth() (ada, nyala bool, err error) {
	type hasil struct {
		ada, nyala bool
		err        error
	}
	c := make(chan hasil, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		var h hasil
		h.ada, h.nyala, h.err = bacaBluetooth()
		c <- h
	}()
	select {
	case h := <-c:
		return h.ada, h.nyala, h.err
	case <-time.After(5 * time.Second):
		return false, false, errors.New("waktu habis membaca radio")
	}
}

func bacaBluetooth() (ada, nyala bool, err error) {
	if err := modCombase.Load(); err != nil {
		return false, false, err
	}
	hr, _, _ := pRoInitialize.Call(1) // RO_INIT_MULTITHREADED
	if gagalHR(hr) && hr != rpcEChangedMode {
		return false, false, fmt.Errorf("RoInitialize %#x", hr)
	}
	if !gagalHR(hr) {
		defer pRoUninitialize.Call()
	}
	nama, _ := windows.UTF16FromString("Windows.Devices.Radios.Radio")
	var hs uintptr
	if hr, _, _ := pWindowsCreateString.Call(uintptr(unsafe.Pointer(&nama[0])), uintptr(len(nama)-1), uintptr(unsafe.Pointer(&hs))); gagalHR(hr) {
		return false, false, fmt.Errorf("WindowsCreateString %#x", hr)
	}
	defer pWindowsDeleteString.Call(hs)

	var statics uintptr
	if hr, _, _ := pRoGetActivationFactory.Call(hs, uintptr(unsafe.Pointer(&iidRadioStatics)), uintptr(unsafe.Pointer(&statics))); gagalHR(hr) {
		return false, false, fmt.Errorf("RoGetActivationFactory %#x", hr)
	}
	defer lepasCOM(statics)

	var op uintptr // IAsyncOperation<IVectorView<Radio>>
	if hr, _, _ := syscall.SyscallN(metode(statics, 6), statics, uintptr(unsafe.Pointer(&op))); gagalHR(hr) {
		return false, false, fmt.Errorf("GetRadiosAsync %#x", hr)
	}
	defer lepasCOM(op)
	var info uintptr
	if hr, _, _ := syscall.SyscallN(metode(op, 0), op, uintptr(unsafe.Pointer(&iidAsyncInfo)), uintptr(unsafe.Pointer(&info))); gagalHR(hr) {
		return false, false, fmt.Errorf("IAsyncInfo %#x", hr)
	}
	defer lepasCOM(info)
	for i := 0; ; i++ {
		var st int32 // 0 berjalan, 1 selesai, 2 batal, 3 galat
		syscall.SyscallN(metode(info, 7), info, uintptr(unsafe.Pointer(&st)))
		if st == 1 {
			break
		}
		if st > 1 || i > 300 {
			return false, false, fmt.Errorf("GetRadiosAsync status %d", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
	var daftar uintptr // IVectorView<Radio>
	if hr, _, _ := syscall.SyscallN(metode(op, 8), op, uintptr(unsafe.Pointer(&daftar))); gagalHR(hr) {
		return false, false, fmt.Errorf("GetResults %#x", hr)
	}
	defer lepasCOM(daftar)
	var n uint32
	syscall.SyscallN(metode(daftar, 7), daftar, uintptr(unsafe.Pointer(&n)))
	for i := uint32(0); i < n; i++ {
		var r uintptr // IRadio
		if hr, _, _ := syscall.SyscallN(metode(daftar, 6), daftar, uintptr(i), uintptr(unsafe.Pointer(&r))); gagalHR(hr) || r == 0 {
			continue
		}
		var jenis, keadaan int32
		syscall.SyscallN(metode(r, 11), r, uintptr(unsafe.Pointer(&jenis)))
		syscall.SyscallN(metode(r, 9), r, uintptr(unsafe.Pointer(&keadaan)))
		lepasCOM(r)
		if jenis == radioKindBT {
			ada = true
			if keadaan == radioStateOn {
				nyala = true
			}
		}
	}
	return ada, nyala, nil
}

// WiFi melaporkan sambungan WiFi aktif. Sejak Windows 11 24H2 nama jaringan
// (SSID) hanya terbaca bila aplikasi desktop diizinkan mengakses lokasi; bila
// tidak, SSID kosong dan SSIDTerbaca false.
func WiFi() InfoWiFi {
	var w InfoWiFi
	if modWlan.Load() != nil {
		return w
	}
	var ver uint32
	var h windows.Handle
	if r, _, _ := pWlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&ver)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return w // layanan WLAN tidak ada / tidak berjalan = tidak ada WiFi
	}
	defer pWlanCloseHandle.Call(uintptr(h), 0)
	var daftar unsafe.Pointer // WLAN_INTERFACE_INFO_LIST
	if r, _, _ := pWlanEnumInterfaces.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&daftar))); r != 0 || daftar == nil {
		return w
	}
	defer pWlanFreeMemory.Call(uintptr(daftar))
	const ukuranInfo = 16 + 512 + 4 // GUID + WCHAR[256] + WLAN_INTERFACE_STATE
	n := *(*uint32)(daftar)
	for i := uint32(0); i < n && i < 16; i++ {
		item := unsafe.Add(daftar, 8+uintptr(i)*ukuranInfo)
		if *(*uint32)(unsafe.Add(item, 16+512)) != 1 { // wlan_interface_state_connected
			continue
		}
		w.Tersambung = true
		var ukuran uint32
		var data unsafe.Pointer // WLAN_CONNECTION_ATTRIBUTES
		r, _, _ := pWlanQueryInterface.Call(uintptr(h), uintptr(item), 7, 0, uintptr(unsafe.Pointer(&ukuran)), uintptr(unsafe.Pointer(&data)), 0)
		if r != 0 || data == nil {
			continue
		}
		// isState(4) + mode(4) + strProfileName WCHAR[256] (512) + DOT11_SSID{len(4), byte[32]}
		panjang := *(*uint32)(unsafe.Add(data, 520))
		if panjang > 0 && panjang <= 32 {
			w.SSID = string(unsafe.Slice((*byte)(unsafe.Add(data, 524)), panjang))
		}
		if w.SSID == "" {
			w.SSID = strings.TrimSpace(windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Add(data, 8)), 256)))
		}
		pWlanFreeMemory.Call(uintptr(data))
		if w.SSID != "" {
			w.SSIDTerbaca = true
			return w
		}
	}
	return w
}
