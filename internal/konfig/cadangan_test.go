package konfig

import (
	"strings"
	"testing"
)

func TestCadanganBolakBalik(t *testing.T) {
	k := Bawaan()
	k.NamaSekolah = "SMK Negeri 1 Contoh"
	k.Server = []Server{{Nama: "Ujian XII", URL: "https://cbt.sekolah.sch.id"}}
	k.WajibWebcam = true
	if err := k.AturSandi("rahasia123"); err != nil {
		t.Fatal(err)
	}
	k.Segel = "harus-dibuang"

	data, err := Ekspor(k, "1.2.0", true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "harus-dibuang") {
		t.Error("segel tidak boleh ikut diekspor")
	}
	b, meta, err := Impor(data)
	if err != nil {
		t.Fatal(err)
	}
	if b.NamaSekolah != k.NamaSekolah || len(b.Server) != 1 || !b.WajibWebcam || !b.IzinkanKamera {
		t.Errorf("isi tidak sama: %+v", b)
	}
	if !b.CekSandi("rahasia123") {
		t.Error("hash sandi harus ikut bila disertakan")
	}
	if meta.VersiAplikasi != "1.2.0" {
		t.Errorf("metadata versi = %q", meta.VersiAplikasi)
	}

	tanpa, _ := Ekspor(k, "1.2.0", false)
	b2, _, err := Impor(tanpa)
	if err != nil || b2.SandiDiatur() {
		t.Errorf("tanpa sandi: err=%v diatur=%v", err, b2.SandiDiatur())
	}
}

func TestImporMenolakBerkasAsing(t *testing.T) {
	salah := []string{
		``,
		`{}`,
		`{"nama_aplikasi":"x"}`,
		`{"format":"lain","pengaturan":{}}`,
		`{"format":"ujian-online-pc/pengaturan","versi_format":9,"pengaturan":{}}`,
		`{"format":"ujian-online-pc/pengaturan","pengaturan":{"server":[{"url":"file:///c:/x"}]}}`,
		`{"format":"ujian-online-pc/pengaturan","pengaturan":{"sandi_pengawas":"teks-asli"}}`,
	}
	for _, s := range salah {
		if _, _, err := Impor([]byte(s)); err == nil {
			t.Errorf("Impor(%q) seharusnya gagal", s)
		}
	}
	// berkas sunting tangan dengan BOM & field minimal tetap diterima
	ok := "\uFEFF" + `{"format":"ujian-online-pc/pengaturan","pengaturan":{"nama_sekolah":"A","server":[{"url":"cbt.a.sch.id"}]}}`
	k, _, err := Impor([]byte(ok))
	if err != nil {
		t.Fatal(err)
	}
	if k.Server[0].URL != "http://cbt.a.sch.id" || k.MaksPelanggaran != 3 {
		t.Errorf("nilai bawaan/normalisasi salah: %+v", k)
	}
}
