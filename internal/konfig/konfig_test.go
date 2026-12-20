package konfig

import (
	"encoding/json"
	"testing"
)

func TestSandi(t *testing.T) {
	k := Bawaan()
	if k.SandiDiatur() || k.CekSandi("") {
		t.Fatal("konfig bawaan tidak boleh punya sandi")
	}
	if err := k.AturSandi("12345"); err == nil {
		t.Fatal("sandi < 6 karakter harus ditolak")
	}
	if err := k.AturSandi("rahasia123"); err != nil {
		t.Fatal(err)
	}
	if !k.CekSandi("rahasia123") || k.CekSandi("rahasia124") || k.CekSandi("") {
		t.Fatal("pemeriksaan sandi salah")
	}
}

func TestSegelMendeteksiPerubahan(t *testing.T) {
	k := Bawaan()
	k.Server = []Server{{Nama: "A", URL: "http://cbt.sekolah.sch.id"}}
	k.Segel = hitungSegel(k)
	data, _ := json.MarshalIndent(k, "", "  ")
	if !segelDataCocok(data) {
		t.Fatal("segel baru harus cocok")
	}
	var ubah Konfig
	_ = json.Unmarshal(data, &ubah)
	ubah.ModePengembang = true // siswa mengedit file
	data2, _ := json.Marshal(&ubah)
	if segelDataCocok(data2) {
		t.Fatal("perubahan di luar aplikasi harus terdeteksi")
	}
}

// Versi aplikasi berikutnya menambah field baru: config.json lama (tanpa
// field itu) harus tetap sah setelah pembaruan.
func TestSegelTahanFieldBaru(t *testing.T) {
	lama := map[string]any{"nama_aplikasi": "Ujian Online", "maks_pelanggaran": 3, "server": []any{}}
	data, _ := json.Marshal(lama)
	s, _ := segelDari(data)
	lama["segel"] = s
	data, _ = json.MarshalIndent(lama, "", "    ")
	if !segelDataCocok(data) {
		t.Fatal("config lama harus tetap sah")
	}
	k := Bawaan() // struct versi sekarang punya lebih banyak field
	if err := json.Unmarshal(data, k); err != nil {
		t.Fatal(err)
	}
	if k.NamaAplikasi != "Ujian Online" || k.MaksPelanggaran != 3 {
		t.Fatal("nilai lama harus terbaca")
	}
}

func TestHostDiizinkan(t *testing.T) {
	k := Bawaan()
	k.Server = []Server{{URL: "https://cbt.sekolah.sch.id/login"}}
	k.DomainTambahan = []string{"*.google.com", "cdn.example.org"}
	cases := map[string]bool{
		"cbt.sekolah.sch.id":      true,
		"api.cbt.sekolah.sch.id":  true,
		"sekolah.sch.id":          false,
		"cbt.sekolah.sch.id.evil": false,
		"evilcbt.sekolah.sch.id":  false,
		"docs.google.com":         true,
		"google.com":              true,
		"notgoogle.com":           false,
		"cdn.example.org":         true,
		"":                        false,
	}
	for h, mau := range cases {
		if got := k.HostDiizinkan(h); got != mau {
			t.Errorf("HostDiizinkan(%q) = %v, mau %v", h, got, mau)
		}
	}
	if !k.HostDiizinkan("192.168.1.10", "192.168.1.10") {
		t.Error("host tambahan harus diizinkan")
	}
}

func TestNormalisasiURL(t *testing.T) {
	cases := map[string]string{
		"cbt.sekolah.sch.id":      "http://cbt.sekolah.sch.id",
		" https://a.b/c ":         "https://a.b/c",
		"192.168.1.10:8000/ujian": "http://192.168.1.10:8000/ujian",
		"file:///C:/Windows":      "",
		"javascript:alert(1)":     "",
		"":                        "",
	}
	for in, mau := range cases {
		if got := NormalisasiURL(in); got != mau {
			t.Errorf("NormalisasiURL(%q) = %q, mau %q", in, got, mau)
		}
	}
}

func TestRapikanTampilan(t *testing.T) {
	k := Bawaan()
	k.Tema, k.Pola, k.WarnaUtama, k.WarnaAksen = "kustom", "kawung", "#0f6e73", "#F2C94C"
	k.rapikan()
	if k.Tema != "kustom" || k.Pola != "kawung" || k.WarnaUtama != "#0f6e73" || k.WarnaAksen != "#F2C94C" {
		t.Fatalf("nilai sah berubah: %+v", []string{k.Tema, k.Pola, k.WarnaUtama, k.WarnaAksen})
	}
	k.Tema, k.Pola, k.WarnaUtama, k.WarnaAksen = "neon", "x", "red", "#12345"
	k.rapikan()
	if k.Tema != TemaBawaan || k.Pola != PolaBawaan || k.WarnaUtama != WarnaUtamaBawaan || k.WarnaAksen != WarnaAksenBawaan {
		t.Fatalf("nilai tidak sah tidak dikembalikan ke bawaan: %+v", []string{k.Tema, k.Pola, k.WarnaUtama, k.WarnaAksen})
	}
}
