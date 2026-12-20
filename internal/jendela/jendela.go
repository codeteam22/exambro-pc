// Package jendela membuat jendela layar penuh berisi mesin peramban dan
// menerapkan penguncian sistem selama ujian.
//
//   - Windows: jendela Win32 + Microsoft Edge WebView2, kait keyboard tingkat
//     rendah, kebijakan registry (Task Manager dll.), anti tangkapan layar,
//     penjaga fokus.
//   - Linux: GTK3 + WebKitGTK 4.1 (cgo), layar penuh, keep-above, tangkap
//     keyboard (X11), penjaga fokus.
//
// Semua callback Penanganan dipanggil di thread UI. Dari goroutine lain,
// gunakan Jendela.Kirim untuk menjalankan kode di thread UI.
package jendela

// Opsi pembuatan jendela.
type Opsi struct {
	Judul             string
	UserAgentTambahan string
	DevTools          bool
	IzinkanZoom       bool
	IzinkanKamera     bool
	IzinkanMikrofon   bool
	// AsalAman: asal http:// (misal server CBT di LAN) yang diperlakukan
	// sebagai aman supaya web ujian boleh memakai kamera. Hanya Windows.
	AsalAman []string
	// AbaikanSertifikat menerima sertifikat HTTPS yang tidak dipercaya.
	AbaikanSertifikat bool
	FolderData        string // profil mesin peramban
	FolderMesin       string // folder WebView2 versi tetap; kosong = Evergreen bawaan Windows
	SkripAwal         string // JavaScript yang disuntikkan ke setiap halaman
}

// DialogBerkas pengaturan dialog pilih berkas bawaan sistem.
type DialogBerkas struct {
	Simpan     bool   // true = dialog "Simpan sebagai", false = "Buka"
	Judul      string // judul dialog
	NamaBawaan string // nama berkas awal (dialog simpan)
	// Jenis berkas yang ditampilkan; kosong = berkas pengaturan *.json.
	NamaJenis string // misal "Paket pembaruan (*.zip)"
	Ekstensi  string // tanpa titik, misal "zip"
}

func (d DialogBerkas) jenis() (nama, ekstensi string) {
	if d.Ekstensi == "" {
		return "Berkas pengaturan (*.json)", "json"
	}
	return d.NamaJenis, d.Ekstensi
}

// OpsiKunci pengaturan penguncian selama ujian.
type OpsiKunci struct {
	BlokirSalinTempel bool
	PantauMonitor     bool // monitor tambahan = pelanggaran
	// TutupMonitorLain: monitor tambahan diizinkan tetapi ditutup layar gelap.
	TutupMonitorLain bool
	// IzinkanScreenshot: PrintScreen & alat tangkap layar boleh dipakai dan
	// jendela ujian tidak disembunyikan dari tangkapan layar.
	IzinkanScreenshot bool
}

// Penanganan callback dari jendela ke inti aplikasi.
type Penanganan struct {
	// Siap dipanggil sekali setelah mesin peramban siap.
	Siap func()
	// Pesan dari JavaScript (window.ExamBro); sumber = URL halaman.
	Pesan func(sumber, isi string)
	// IzinkanNavigasi memutuskan boleh tidaknya membuka URL.
	IzinkanNavigasi func(url string, jendelaBaru bool) bool
	// NavigasiSelesai: sukses=false bila server tidak bisa dihubungi.
	NavigasiSelesai func(url string, sukses bool, kode int)
	// Pelanggaran terdeteksi oleh penguncian (fokus hilang, monitor, dll).
	Pelanggaran func(jenis, detail string)
	// Info pemberitahuan ringan (misal unduhan diblokir).
	Info func(pesan string)
	// MintaTutup: pengguna mencoba menutup jendela (Alt+F4 dsb).
	MintaTutup func()
}
