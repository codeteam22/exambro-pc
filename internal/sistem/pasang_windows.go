//go:build windows

package sistem

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// FolderPasang folder tujuan "Pasang ke komputer ini": C:\UjianOnline.
// Sengaja bukan Program Files: folder itu hanya bisa ditulis Administrator
// sehingga pembaruan otomatis akan gagal di akun siswa.
func FolderPasang() string {
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	return drive + `\UjianOnline`
}

// IzinkanTulisSemua memberi grup Users (SID S-1-5-32-545) hak ubah pada
// folder, supaya pembaruan otomatis tetap jalan dari akun Windows mana pun.
func IzinkanTulisSemua(folder string) error {
	cmd := exec.Command("icacls", folder, "/grant", "*S-1-5-32-545:(OI)(CI)M", "/T", "/C", "/Q")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("icacls: %v: %s", err, out)
	}
	return nil
}

// FolderPintasan folder Desktop dan menu Start (Programs) pengguna ini.
func FolderPintasan() (desktop, start string) {
	desktop, _ = windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	start, _ = windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	return desktop, start
}

var (
	ole32               = windows.NewLazySystemDLL("ole32.dll")
	pCoCreateInstance   = ole32.NewProc("CoCreateInstance")
	clsidShellLink      = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW      = windows.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile     = windows.GUID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	errPintasanTakDapat = errors.New("pintasan tidak dapat dibuat")
)

// Indeks vtable (ShObjIdl_core.h / ObjIdl.h).
const (
	idxRelease          = 2
	idxQueryInterface   = 0
	idxSetDescription   = 7
	idxSetWorkingDir    = 9
	idxSetIconLocation  = 17
	idxSetPath          = 20
	idxPersistFileSave  = 6
	clsctxInprocServer  = 0x1
	coinitApartmentThrd = 0x2
)

func vcall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// BuatPintasan membuat berkas .lnk yang menunjuk ke target.
func BuatPintasan(lnk, target, keterangan string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, coinitApartmentThrd); err == nil {
		defer windows.CoUninitialize()
	}
	var psl uintptr
	hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&psl)))
	if int32(hr) < 0 || psl == 0 {
		return fmt.Errorf("%w (CoCreateInstance 0x%x)", errPintasanTakDapat, uint32(hr))
	}
	defer vcall(psl, idxRelease)
	pTarget, _ := windows.UTF16PtrFromString(target)
	pDir, _ := windows.UTF16PtrFromString(filepath.Dir(target))
	pKet, _ := windows.UTF16PtrFromString(keterangan)
	pLnk, _ := windows.UTF16PtrFromString(lnk)
	// pointer disimpan di variabel & KeepAlive di akhir: GC tidak boleh
	// membebaskan string selama dipakai COM.
	defer runtime.KeepAlive([]*uint16{pTarget, pDir, pKet, pLnk})
	vcall(psl, idxSetPath, uintptr(unsafe.Pointer(pTarget)))
	vcall(psl, idxSetWorkingDir, uintptr(unsafe.Pointer(pDir)))
	vcall(psl, idxSetDescription, uintptr(unsafe.Pointer(pKet)))
	vcall(psl, idxSetIconLocation, uintptr(unsafe.Pointer(pTarget)), 0)
	var ppf uintptr
	if hr := vcall(psl, idxQueryInterface, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&ppf))); int32(hr) < 0 || ppf == 0 {
		return fmt.Errorf("%w (IPersistFile 0x%x)", errPintasanTakDapat, uint32(hr))
	}
	defer vcall(ppf, idxRelease)
	if hr := vcall(ppf, idxPersistFileSave, uintptr(unsafe.Pointer(pLnk)), 1); int32(hr) < 0 {
		return fmt.Errorf("%w (Save 0x%x)", errPintasanTakDapat, uint32(hr))
	}
	return nil
}
