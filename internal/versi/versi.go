// Package versi menyimpan identitas build. Nilai-nilai di sini diisi saat
// build lewat -ldflags "-X ..." (lihat build.ps1, build.sh dan workflow
// GitHub Actions), sehingga binary rilis tahu versinya sendiri dan dari
// repositori GitHub mana ia harus mengambil pembaruan.
package versi

import (
	_ "embed"
	"strings"
)

var (
	// Versi aplikasi, contoh "1.2.0". Build lokal tanpa ldflags = "0.0.0-dev".
	Versi = "0.0.0-dev"

	// Repo GitHub publik sumber pembaruan, format "pemilik/nama-repo".
	// Tertanam langsung supaya build lokal pun memeriksa pembaruan di sini;
	// GitHub Actions mengisinya dari ${{ github.repository }}.
	Repo = "codeteam22/exambro-pc"

	// KunciSegel dipakai untuk menyegel config.json (HMAC) supaya file
	// konfigurasi yang diubah di luar aplikasi terdeteksi. Untuk rilis,
	// isi lewat secret KUNCI_SEGEL di GitHub (tidak ikut di kode publik).
	KunciSegel = "ujian-online-pc/segel/v1"

	// Waktu build (RFC3339), informatif saja.
	Dibangun = ""

	// KunciPublikUji menimpa kunci publik tertanam — HANYA untuk build uji
	// lokal (-ldflags -X), supaya paket pembaruan bisa diuji tanpa kunci
	// rahasia rilis. Build rilis tidak pernah mengisinya.
	KunciPublikUji = ""
)

//go:embed kunci_publik.txt
var kunciPublik string

// KunciPublik mengembalikan kunci publik ed25519 (base64) untuk memverifikasi
// tanda tangan versi.json. Kosong = verifikasi tanda tangan dilewati
// (hash SHA-256 file tetap diperiksa).
func KunciPublik() string {
	if KunciPublikUji != "" {
		return KunciPublikUji
	}
	return strings.TrimSpace(kunciPublik)
}

// Dev menandai build lokal (bukan rilis resmi).
func Dev() bool { return strings.Contains(Versi, "dev") }
