package inti

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeteksiLamtim(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 32))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/app-mode/check":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"app_mode":"ujian","exambro_enabled":true,"can_access":` +
				map[bool]string{true: "true", false: "false"}[strings.Contains(r.UserAgent(), "exambro")] +
				`,"cbt_exam_path":"cbtexam","nama_sekolah":"SMK Contoh",
				"apk":{"kode_keluar_hash":"$2y$10$abcdefghijklmnopqrstuuJ0Qw7v4cX1d2mN3bV5cX6zY7aB8cD9e",
				"setelan":{"nama_aplikasi":"Asesmen","nama_sekolah":"","nama_ujian":"PAS Ganjil","pengumuman":"Bawa kartu","logo":"/api/app-mode/apk-aset/logo-0123456789ab.png","baterai_min":20}}}`))
		case "/api/app-mode/apk-aset/logo-0123456789ab.png":
			_, _ = w.Write(png)
		default:
			_, _ = w.Write([]byte("<html>login</html>"))
		}
	}))
	defer srv.Close()

	info := klienServer{ua: "UjianOnlinePC/1.2.0 exambro"}.deteksiLamtim(srv.URL, true)
	if info == nil {
		t.Fatal("server lamtim tidak terdeteksi")
	}
	if info.URLUjian != srv.URL+"/cbtexam" || info.NamaSekolah != "SMK Contoh" || info.NamaAplikasi != "Asesmen" ||
		info.NamaUjian != "PAS Ganjil" || info.BateraiMin == nil || *info.BateraiMin != 20 {
		t.Fatalf("isi salah: %+v", info)
	}
	if !info.KodeKeluar || !info.Proteksi || !info.Diterima || !strings.HasPrefix(info.Logo, "data:image/png;base64,") {
		t.Fatalf("kode/proteksi/logo salah: %+v", info)
	}
	if i := (klienServer{ua: "UjianOnlinePC/1.2.0"}).deteksiLamtim(srv.URL+"/cbtexam", true); i == nil || i.Diterima || i.URLUjian != srv.URL+"/cbtexam" {
		t.Fatalf("UA tanpa exambro harus ditolak & alamat dipertahankan: %+v", i)
	}

	biasa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html></html>")) }))
	defer biasa.Close()
	if (klienServer{}).deteksiLamtim(biasa.URL, true) != nil {
		t.Fatal("server lain tidak boleh dianggap lamtim")
	}
}

func TestAlamatLogoLamtim(t *testing.T) {
	d := "https://cbt.sekolah.sch.id"
	kasus := map[string]string{
		"logo-682ff8b91d70.png":                                d + "/api/app-mode/apk-aset/logo-682ff8b91d70.png",
		"/api/app-mode/apk-aset/logo-682ff8b91d70.png":         d + "/api/app-mode/apk-aset/logo-682ff8b91d70.png",
		"/go-api/api/app-mode/apk-aset/logo-682ff8b91d70.webp": d + "/go-api/api/app-mode/apk-aset/logo-682ff8b91d70.webp",
		d + "/api/app-mode/apk-aset/logo-682ff8b91d70.jpg":     d + "/api/app-mode/apk-aset/logo-682ff8b91d70.jpg",
		"https://jahat.example/logo-682ff8b91d70.png":          "",
		"/api/app-mode/apk-aset/bel-682ff8b91d70.mp3":          "",
		"": "",
	}
	for masuk, harap := range kasus {
		if dapat := alamatLogoLamtim(d, masuk); dapat != harap {
			t.Errorf("%q → %q, harap %q", masuk, dapat, harap)
		}
	}
}

// Kunci pc_* di apk.setelan: diatur admin → Perangkat terisi; tanpa kunci
// (server lama / admin belum menyimpan) → perangkat Atur=false; logo hanya
// diunduh bila diminta.
func TestDeteksiLamtimPerangkat(t *testing.T) {
	setelan := `{"nama_aplikasi":"Asesmen"}`
	unduhLogo := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/app-mode/check":
			_, _ = w.Write([]byte(`{"success":true,"cbt_exam_path":"cbtexam","apk":{"setelan":` + setelan + `}}`))
		default:
			unduhLogo++
			_, _ = w.Write([]byte("x"))
		}
	}))
	defer srv.Close()
	kl := klienServer{ua: "UjianOnlinePC exambro"}

	info := kl.deteksiLamtim(srv.URL, false)
	if info == nil || info.perangkat == nil || info.perangkat.Atur || info.Perangkat != nil {
		t.Fatalf("server tanpa pc_*: %+v", info)
	}

	setelan = `{"logo":"/api/app-mode/apk-aset/logo-0123456789ab.png","pc_atur":true,"pc_izinkan_suara":false,"pc_izinkan_mikrofon":true,
		"pc_izinkan_bluetooth":false,"pc_mode_wifi":"ssid","pc_wifi_diizinkan":["Lab-1"],"pc_suara_keluar":true,"pc_volume_keluar":35}`
	info = kl.deteksiLamtim(srv.URL, false)
	p := info.Perangkat
	if p == nil || !p.Atur || *p.IzinkanSuara || !*p.IzinkanMikrofon || *p.IzinkanBluetooth || *p.ModeWiFi != "ssid" ||
		len(p.WiFiDiizinkan) != 1 || *p.VolumeKeluar != 35 {
		t.Fatalf("pc_* salah dibaca: %+v", p)
	}
	if unduhLogo != 0 {
		t.Fatal("logo tidak boleh diunduh saat pemeriksaan/mulai ujian")
	}
}
