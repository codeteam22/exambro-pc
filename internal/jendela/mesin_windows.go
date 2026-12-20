//go:build windows

package jendela

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// FolderMesinTetap mencari WebView2 "Fixed Version" (Chromium yang dibawa
// sendiri) di folder "runtime" di samping aplikasi — untuk lab tanpa
// internet atau PC yang tidak bisa memasang Evergreen Runtime. Isi folder
// boleh langsung berisi msedgewebview2.exe atau satu subfolder hasil ekstrak
// paket Microsoft.WebView2.FixedVersionRuntime.*.
func FolderMesinTetap() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dasar := filepath.Join(filepath.Dir(exe), "runtime")
	kandidat := []string{dasar}
	if sub, _ := filepath.Glob(filepath.Join(dasar, "*")); len(sub) > 0 {
		kandidat = append(kandidat, sub...)
	}
	for _, d := range kandidat {
		if _, err := os.Stat(filepath.Join(d, "msedgewebview2.exe")); err == nil {
			izinkanSandbox(d)
			return d
		}
	}
	return ""
}

// izinkanSandbox memberi hak baca ke AppContainer (wajib untuk WebView2
// versi tetap, kalau tidak proses render gagal). Sekali saja per folder.
func izinkanSandbox(d string) {
	tanda := filepath.Join(d, ".izin-sandbox")
	if _, err := os.Stat(tanda); err == nil {
		return
	}
	for _, sid := range []string{"*S-1-15-2-2:(OI)(CI)(RX)", "*S-1-15-2-1:(OI)(CI)(RX)"} {
		c := exec.Command("icacls", d, "/grant", sid, "/T", "/Q", "/C")
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = c.Run()
	}
	_ = os.WriteFile(tanda, []byte("ok"), 0o644)
}

// PasangMesin mengunduh pemasang resmi Microsoft (Evergreen Bootstrapper)
// lalu memasang WebView2 Runtime secara senyap. Setelah terpasang, mesin
// peramban diperbarui otomatis oleh Microsoft seperti Microsoft Edge.
func PasangMesin(ctx context.Context) error {
	ctx, batal := context.WithTimeout(ctx, 15*time.Minute)
	defer batal()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, TautanPrasyarat, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("unduh pemasang gagal (periksa internet): %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unduh pemasang gagal: HTTP %d", res.StatusCode)
	}
	f, err := os.CreateTemp("", "MicrosoftEdgeWebview2Setup-*.exe")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := io.Copy(f, io.LimitReader(res.Body, 50<<20)); err != nil {
		f.Close()
		return err
	}
	f.Close()
	c := exec.CommandContext(ctx, path, "/silent", "/install")
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("pemasang mesin peramban berhenti dengan kode %d", ee.ExitCode())
		}
		return err
	}
	return nil
}
