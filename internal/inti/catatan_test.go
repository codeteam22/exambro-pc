package inti

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPenulisLog(t *testing.T) {
	dir := t.TempDir()
	h, _ := os.Create(filepath.Join(dir, "harian.log"))
	g, _ := os.Create(filepath.Join(dir, "error.log"))
	p := &penulisLog{harian: h, galat: g}
	for _, b := range []string{
		"[WebView2] Environment created successfully\n",
		"pengaturan disimpan\n",
		"[WebView2] The parameter is incorrect.\n",
		"aktifkan kunci: gagal\n",
	} {
		_, _ = p.Write([]byte(b))
	}
	h.Close()
	g.Close()
	isiG, _ := os.ReadFile(filepath.Join(dir, "error.log"))
	isiH, _ := os.ReadFile(filepath.Join(dir, "harian.log"))
	if strings.Count(string(isiH), "\n") != 4 {
		t.Fatalf("log harian harus memuat semua baris: %q", isiH)
	}
	s := string(isiG)
	if !strings.Contains(s, "parameter is incorrect") || !strings.Contains(s, "aktifkan kunci") ||
		strings.Contains(s, "successfully") || strings.Contains(s, "disimpan") || strings.Count(s, "=== ") != 1 {
		t.Fatalf("error.log salah: %q", s)
	}
}
