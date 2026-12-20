//go:build linux

package sistem

import "errors"

// FolderPasang kosong = "Pasang ke komputer ini" belum didukung di Linux.
func FolderPasang() string { return "" }

func IzinkanTulisSemua(string) error { return nil }

func FolderPintasan() (desktop, start string) { return "", "" }

func BuatPintasan(string, string, string) error {
	return errors.New("pintasan belum didukung di Linux")
}
