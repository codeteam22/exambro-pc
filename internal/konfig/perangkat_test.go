package konfig

import (
	"slices"
	"testing"
)

func TestTerapkanPerangkat(t *testing.T) {
	salah, benar, vol := false, true, 150
	ssid := "ssid"
	k := Bawaan()
	k.IzinkanMikrofon = false

	if k.TerapkanPerangkat("cbt.sekolah", nil) {
		t.Fatal("server tidak terjangkau tidak boleh mengubah apa pun")
	}
	if k.TerapkanPerangkat("cbt.sekolah", &PerangkatServer{}) || k.PerangkatDariServer != "" {
		t.Fatal("server yang tidak mengatur tidak boleh mengubah apa pun")
	}

	p := &PerangkatServer{Atur: true, IzinkanSuara: &salah, IzinkanMikrofon: &benar, IzinkanBluetooth: &salah,
		ModeWiFi: &ssid, WiFiDiizinkan: []string{" Lab-1 ", "Lab-1", ""}, VolumeKeluar: &vol}
	if !k.TerapkanPerangkat("CBT.Sekolah", p) {
		t.Fatal("harus berubah")
	}
	if k.IzinkanSuara || !k.IzinkanMikrofon || k.IzinkanBluetooth || k.ModeWiFi != "ssid" ||
		!slices.Equal(k.WiFiDiizinkan, []string{"Lab-1"}) || k.VolumeKeluar != 100 || !k.SuaraKeluar ||
		k.PerangkatDariServer != "cbt.sekolah" {
		t.Fatalf("hasil salah: %+v", k)
	}
	if k.TerapkanPerangkat("cbt.sekolah", p) {
		t.Fatal("setelan sama tidak boleh dianggap berubah")
	}

	// Server lain yang tidak mengatur tidak melepas kendali server pertama.
	if k.TerapkanPerangkat("lain.sekolah", &PerangkatServer{}) || k.PerangkatDariServer != "cbt.sekolah" {
		t.Fatal("server lain tidak boleh melepas kendali")
	}
	// Admin mematikan "Atur dari server": nilai terakhir dipertahankan, kembali manual.
	if !k.TerapkanPerangkat("cbt.sekolah", &PerangkatServer{}) || k.PerangkatDariServer != "" || k.IzinkanBluetooth {
		t.Fatalf("lepas kendali salah: %+v", k)
	}

	// Mode ssid tanpa daftar = jaring pengaman ke kabel.
	k2 := Bawaan()
	if !k2.TerapkanPerangkat("x", &PerangkatServer{Atur: true, ModeWiFi: &ssid, WiFiDiizinkan: []string{}}) || k2.ModeWiFi != "kabel" {
		t.Fatalf("ssid kosong: %q", k2.ModeWiFi)
	}
}

func TestSalinTidakBerbagiWiFi(t *testing.T) {
	k := Bawaan()
	k.WiFiDiizinkan = []string{"A"}
	b := k.Salin()
	b.WiFiDiizinkan[0] = "B"
	if k.WiFiDiizinkan[0] != "A" {
		t.Fatal("Salin berbagi slice WiFiDiizinkan")
	}
}
