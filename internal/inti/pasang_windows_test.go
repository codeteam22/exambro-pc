//go:build windows

package inti

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/codeteam22/exambro-pc/internal/sistem"
)

// Pemasangan ke folder sementara (bukan C:\UjianOnline) supaya tes tidak
// meninggalkan apa pun di komputer.
func TestPasangKeFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "UjianOnline")
	exe, pindah, err := salinKeFolder(folder)
	if err != nil || !pindah {
		t.Fatalf("salin: %v pindah=%v", err, pindah)
	}
	if st, err := os.Stat(exe); err != nil || st.Size() < 1000 {
		t.Fatalf("exe tidak tersalin: %v", err)
	}
	// pasang ulang: exe lama dipindah ke .lama, tidak gagal
	if _, _, err := salinKeFolder(folder); err != nil {
		t.Fatalf("pasang ulang: %v", err)
	}
	if err := sistem.IzinkanTulisSemua(folder); err != nil {
		t.Fatalf("izin: %v", err)
	}
	lnk := filepath.Join(t.TempDir(), "Ujian Online.lnk")
	if err := sistem.BuatPintasan(lnk, exe, "uji"); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(lnk); err != nil || st.Size() == 0 {
		t.Fatalf("pintasan tidak dibuat: %v", err)
	}
	if namaPintasan(` Ujian: "PAS"/2026 `) != "Ujian PAS 2026" {
		t.Fatalf("nama pintasan: %q", namaPintasan(` Ujian: "PAS"/2026 `))
	}
}
