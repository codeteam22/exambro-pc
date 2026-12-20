package konfig

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// hashLaravel meniru password_hash() PHP: awalan $2y$.
func hashLaravel(t *testing.T, s string) string {
	h, err := bcrypt.GenerateFromPassword([]byte(s), 10)
	if err != nil {
		t.Fatal(err)
	}
	return "$2y$" + string(h[4:])
}

func TestCekKeluar(t *testing.T) {
	k := Bawaan()
	if err := k.AturSandi("pengawas1"); err != nil {
		t.Fatal(err)
	}
	// belum ada sandi keluar & kode server → sandi pengawas + darurat bawaan
	if !k.CekKeluar("pengawas1", "") || !k.CekKeluar(SandiDaruratBawaan, "") || k.CekKeluar("salah", "") {
		t.Fatal("cadangan sandi pengawas / darurat bawaan salah")
	}
	h, err := BuatHash("keluar123", "x")
	if err != nil {
		t.Fatal(err)
	}
	k.SandiKeluar = h
	if !k.CekKeluar("keluar123", "") || k.CekKeluar("pengawas1", "") {
		t.Fatal("sandi keluar lokal harus menggantikan sandi pengawas")
	}
	kode := hashLaravel(t, "kodeSekolah9")
	if !HashBcryptSah(kode) {
		t.Fatal("hash $2y$ harus sah")
	}
	if !k.CekKeluar(" kodeSekolah9 ", kode) || k.CekKeluar("keluar123", kode) {
		t.Fatal("kode server lamtim harus menggantikan sandi keluar lokal")
	}
	if !k.CekKeluar(SandiDaruratBawaan, kode) {
		t.Fatal("sandi darurat selalu diterima")
	}
	d, _ := BuatHash("darurat99", "x")
	k.SandiDarurat = d
	if k.CekKeluar(SandiDaruratBawaan, kode) || !k.CekKeluar("darurat99", kode) {
		t.Fatal("sandi darurat yang diganti")
	}
}

func TestCadanganLogoDanSandi(t *testing.T) {
	k := Bawaan()
	_ = k.AturSandi("pengawas1")
	k.SandiKeluar, _ = BuatHash("keluar123", "x")
	k.Logo = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	k.KodeKeluarServer = map[string]string{"cbt.sekolah.sch.id": hashLaravel(t, "kodeSekolah9")}
	data, err := Ekspor(k, "1.2.0", true)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := Impor(data)
	if err != nil {
		t.Fatal(err)
	}
	if b.Logo != k.Logo || b.SandiKeluar != k.SandiKeluar || b.KodeServer("cbt.sekolah.sch.id") == "" {
		t.Fatal("logo / sandi keluar / kode server tidak ikut cadangan")
	}
	tanpa, _ := Ekspor(k, "1.2.0", false)
	if strings.Contains(string(tanpa), "pbkdf2") {
		t.Fatal("hash sandi bocor ke cadangan tanpa sandi")
	}
	rusak := strings.Replace(string(data), "data:image/png", "data:text/html", 1)
	if _, _, err := Impor([]byte(rusak)); err == nil {
		t.Fatal("logo bukan gambar harus ditolak")
	}
}
