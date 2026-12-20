// Package inti mengatur alur aplikasi: beranda → pemeriksaan perangkat →
// ujian terkunci → keluar, plus pelanggaran, sandi pengawas, dan pembaruan.
// Seluruh keadaan hanya diubah di thread UI; goroutine latar belakang
// mengirim hasilnya lewat Jendela.Kirim.
package inti

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/codeteam22/exambro-pc/internal/aset"
	"github.com/codeteam22/exambro-pc/internal/jendela"
	"github.com/codeteam22/exambro-pc/internal/konfig"
	"github.com/codeteam22/exambro-pc/internal/pembaruan"
	"github.com/codeteam22/exambro-pc/internal/sistem"
	"github.com/codeteam22/exambro-pc/internal/versi"
)

const (
	namaInstance     = "UjianOnlinePC"
	benderaTerangkat = "--terangkat"
)

type keadaanPembaruan struct {
	Aktif     bool   `json:"aktif"`
	Memeriksa bool   `json:"memeriksa"`
	Ada       bool   `json:"ada"`
	Wajib     bool   `json:"wajib"`
	Memasang  bool   `json:"memasang"`
	Persen    int    `json:"persen"`
	Versi     string `json:"versi"`
	Catatan   string `json:"catatan"`
	Galat     string `json:"galat"`
	hasil     *pembaruan.Hasil
}

// Aplikasi keadaan global aplikasi.
type Aplikasi struct {
	j          *jendela.Jendela
	k          *konfig.Konfig
	statusK    konfig.Status
	galatK     string
	basis      string // http://127.0.0.1:port
	versiMesin string
	mesinTetap bool // WebView2 versi tetap dari folder "runtime"
	namaOS     string

	modeUjian     bool
	urlUjian      string
	urlTerakhir   string
	hostLain      string
	urlLain       string
	pelanggaran   int
	totalLanggar  int
	terkunci      bool
	pesanKunci    string
	appDilapor    map[string]bool
	hentiPantau   chan struct{}
	pamitan       bool // aplikasi sedang ditutup (bunyi keluar diputar)
	tolakTerakhir time.Time

	pembaru *pembaruan.Pembaru
	pemb    keadaanPembaruan

	gagalSandi int
	jedaSandi  time.Time

	// hasil uji di beranda (JavaScript): webcam & ukuran layar
	kamera *statusKamera
	layar  *ukuranLayar
	// pengaturan dari berkas cadangan yang baru diimpor (belum disimpan):
	// sumber hash sandi & kode keluar server.
	imporK *konfig.Konfig
	// kodeTertunda: hasil tombol "Cek" server lamtim (host → hash kode
	// keluar, "" = tanpa kode), disimpan bersama pengaturan.
	kodeTertunda map[string]string
	// perangkatTertunda: izin perangkat dari tombol "Cek" (host → setelan
	// server), diterapkan saat pengaturan disimpan.
	perangkatTertunda map[string]*konfig.PerangkatServer
	// hostUjian: host server ujian yang sedang dibuka (kode keluar lamtim).
	hostUjian string
	// logo data URI untuk /logo; pantau = daftar aplikasi terlarang yang
	// dipantau di beranda (nil = tidak dipantau, misal mode pengembang).
	logo           atomic.Pointer[string]
	gaya           atomic.Pointer[string] // /gaya.css tema kustom
	pantau         atomic.Pointer[[]string]
	terlarangLapor string

	folderLog     string
	mulaiOtomatis string // --mulai=URL: langsung masuk ujian setelah beranda siap
}

// Jalankan titik masuk aplikasi. Harus dipanggil dari goroutine utama yang
// sudah dikunci ke thread OS (runtime.LockOSThread di init main).
func Jalankan() int {
	for _, a := range os.Args[1:] {
		switch a {
		case "--pulihkan":
			if jendela.Pulihkan() {
				sistem.Pesan("Ujian Online", "Pengaturan sistem (Task Manager, dll.) sudah dipulihkan.", false)
			} else {
				sistem.Pesan("Ujian Online", "Tidak ada pengaturan sistem yang perlu dipulihkan.", false)
			}
			return 0
		case "--versi", "-v":
			fmt.Println(versi.Versi)
			return 0
		}
	}

	tunggu := time.Duration(0)
	if slices.Contains(os.Args[1:], pembaruan.BenderaSetelahPembaruan) || slices.Contains(os.Args[1:], benderaTerangkat) {
		tunggu = 20 * time.Second
	}
	// Minta hak Administrator (sekali, lewat UAC) bila diatur pengawas.
	if runtime.GOOS == "windows" && !sistem.Admin() && !slices.Contains(os.Args[1:], benderaTerangkat) {
		if k, _, _ := konfig.Muat(); k.MintaAdmin {
			args := append([]string{benderaTerangkat}, os.Args[1:]...)
			if err := sistem.JalankanSebagaiAdmin(args); err == nil {
				return 0
			}
			// ditolak → lanjut tanpa hak admin (penguncian sebagian)
		}
	}
	if !sistem.KunciInstance(namaInstance, tunggu) {
		sistem.Pesan("Ujian Online", "Aplikasi ujian sudah berjalan.", false)
		return 1
	}
	// Proses lama (sebelum pembaruan) sudah keluar karena kunci instance
	// sudah kita pegang → file .lama kini bisa dihapus.
	pembaruan.BersihkanSisa()

	dataDir := folderData()
	folderLog := siapkanLog(dataDir)
	log.Printf("=== mulai versi %s (%s) ===", versi.Versi, pembaruan.Platform())
	if jendela.Pulihkan() {
		log.Printf("pengaturan sistem dari sesi sebelumnya yang terhenti mendadak telah dipulihkan")
	}

	folderMesin := jendela.FolderMesinTetap()
	versiMesin, err := jendela.Prasyarat(folderMesin)
	if err != nil && folderMesin == "" && runtime.GOOS == "windows" {
		log.Printf("prasyarat: %v", err)
		if !sistem.Tanya("Ujian Online", err.Error()+".\n\nPasang otomatis sekarang? Butuh internet, sekitar 1–3 menit. "+
			"Setelah terpasang, mesin peramban diperbarui otomatis oleh Microsoft.") {
			return 1
		}
		sistem.Pesan("Ujian Online", "Mesin peramban sedang dipasang di latar belakang.\nTekan OK lalu tunggu; aplikasi terbuka sendiri setelah selesai.", false)
		if e := jendela.PasangMesin(context.Background()); e != nil {
			log.Printf("pasang mesin: %v", e)
		}
		versiMesin, err = jendela.Prasyarat("")
	}
	if err != nil {
		log.Printf("prasyarat: %v", err)
		if sistem.Tanya("Ujian Online", err.Error()+".\n\nBuka halaman unduhan sekarang?") {
			sistem.BukaTautan(jendela.TautanPrasyarat)
		}
		return 1
	}
	if folderMesin != "" {
		log.Printf("mesin peramban versi tetap dari %s (%s)", folderMesin, versiMesin)
	}

	a := &Aplikasi{folderLog: folderLog, versiMesin: versiMesin, namaOS: sistem.NamaOS(), mesinTetap: folderMesin != "", kodeTertunda: map[string]string{}, perangkatTertunda: map[string]*konfig.PerangkatServer{}}
	for _, arg := range os.Args[1:] {
		if v, ok := strings.CutPrefix(arg, "--mulai="); ok {
			a.mulaiOtomatis = v
		}
	}
	a.k, a.statusK, err = konfig.Muat()
	if err != nil {
		a.galatK = "Konfigurasi: " + err.Error()
		log.Printf("konfig: %v", err)
	}
	a.aturPembaru()
	a.terapkanBeranda(a.k)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		sistem.Pesan("Ujian Online", "Tidak dapat membuka server lokal: "+err.Error(), true)
		return 1
	}
	a.basis = "http://" + ln.Addr().String()
	mux := http.NewServeMux()
	mux.HandleFunc("/logo", a.layaniLogo)
	mux.HandleFunc("/gaya.css", a.layaniGaya)
	mux.Handle("/", aset.Penangan())
	go func() { _ = (&http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}).Serve(ln) }()

	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	opsi := jendela.Opsi{
		Judul:             a.k.NamaAplikasi,
		UserAgentTambahan: uaTambahan(a.k.UserAgentTambahan),
		DevTools:          a.k.ModePengembang,
		IzinkanZoom:       a.k.IzinkanZoom,
		IzinkanKamera:     a.k.IzinkanKamera,
		IzinkanMikrofon:   a.k.IzinkanMikrofon,
		AsalAman:          asalHTTP(a.k.Server),
		AbaikanSertifikat: a.k.AbaikanSertifikat,
		FolderData:        filepath.Join(dataDir, "peramban"),
		FolderMesin:       folderMesin,
		SkripAwal: aset.SkripSuntik(map[string]string{
			"BASIS": q(a.basis), "VERSI": q(versi.Versi), "PLATFORM": q(runtime.GOOS), "NAMA": q(a.k.NamaAplikasi),
		}),
	}
	j, loop, err := jendela.Jalankan(opsi, a.penanganan())
	if err != nil {
		sistem.Pesan("Ujian Online", "Gagal membuat jendela: "+err.Error(), true)
		return 1
	}
	a.j = j
	if err := loop(); err != nil {
		log.Printf("mesin peramban: %v", err)
		sistem.Pesan("Ujian Online", "Mesin peramban gagal dimuat:\n"+err.Error(), true)
		jendela.Pulihkan()
		return 1
	}
	log.Printf("=== selesai ===")
	return 0
}

// asalHTTP asal (skema://host:port) server http:// untuk izin kamera.
func asalHTTP(daftar []konfig.Server) []string {
	var hasil []string
	for _, s := range daftar {
		u, err := url.Parse(s.URL)
		if err != nil || u.Scheme != "http" {
			continue
		}
		asal := "http://" + u.Host
		if !slices.Contains(hasil, asal) {
			hasil = append(hasil, asal)
		}
	}
	return hasil
}

// uaTambahan: kata-kata penanda User-Agent dipisah spasi (misal
// "UjianOnlinePC exambro cbt-"); "UjianOnlinePC" diberi nomor versi.
func uaTambahan(s string) string {
	var hasil []string
	for _, t := range strings.Fields(s) {
		if t == "UjianOnlinePC" {
			t += "/" + versi.Versi
		}
		hasil = append(hasil, t)
	}
	return strings.Join(hasil, " ")
}

func folderData() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	d := filepath.Join(dir, "UjianOnlinePC")
	_ = os.MkdirAll(d, 0o700)
	return d
}

func (a *Aplikasi) penanganan() jendela.Penanganan {
	return jendela.Penanganan{
		Siap: func() {
			a.j.AturAntiTangkap(!a.k.IzinkanScreenshot && !a.k.ModePengembang)
			a.j.Navigasi(a.basis + "/")
			a.periksaPembaruan()
			go a.pantauBeranda()
		},
		Pesan:           a.terimaPesan,
		IzinkanNavigasi: a.izinkanNavigasi,
		NavigasiSelesai: a.navigasiSelesai,
		Pelanggaran:     a.langgar,
		Info:            func(p string) { a.kirim(map[string]any{"jenis": "toast", "pesan": p, "tipe": "waspada"}) },
		MintaTutup: func() {
			if a.modeUjian {
				a.kirim(map[string]any{"jenis": "minta_sandi_keluar"})
			} else {
				a.kirim(map[string]any{"jenis": "konfirmasi_keluar"})
			}
		},
	}
}

// kirim mengirim objek ke halaman (window.__exambroTerima).
func (a *Aplikasi) kirim(o any) {
	b, err := json.Marshal(o)
	if err != nil {
		return
	}
	a.j.Eval("window.__exambroTerima&&window.__exambroTerima(" + string(b) + ")")
}

// ---- pesan dari halaman -------------------------------------------------------

type pesanMasuk struct {
	Aksi            string          `json:"aksi"`
	URL             string          `json:"url"`
	Sandi           string          `json:"sandi"`
	SandiBaru       string          `json:"sandi_baru"`
	Konfig          json.RawMessage `json:"konfig"`
	Kamera          *statusKamera   `json:"kamera"`
	Layar           *ukuranLayar    `json:"layar"`
	SertakanSandi   bool            `json:"sertakan_sandi"`
	PakaiSandiImpor bool            `json:"pakai_sandi_impor"`
	Status          string          `json:"status"`
	Detail          string          `json:"detail"`
	ID              int             `json:"id"`
	// sandi keluar & darurat (Pengaturan → Sandi)
	SandiKeluarBaru  string `json:"sandi_keluar_baru"`
	HapusSandiKeluar bool   `json:"hapus_sandi_keluar"`
	SandiDaruratBaru string `json:"sandi_darurat_baru"`
	ResetDarurat     bool   `json:"reset_darurat"`
	// Yakin: pengguna sudah menekan tombol konfirmasi keluar.
	Yakin bool `json:"yakin"`
}

type statusKamera struct {
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type ukuranLayar struct {
	Lebar  int `json:"lebar"`
	Tinggi int `json:"tinggi"`
}

func (a *Aplikasi) terimaPesan(sumber, isi string) {
	var m pesanMasuk
	if json.Unmarshal([]byte(isi), &m) != nil {
		return
	}
	lokal := sumber == a.basis || strings.HasPrefix(sumber, a.basis+"/")
	beranda := false
	if u, err := url.Parse(sumber); err == nil && lokal {
		beranda = u.Path == "/" || u.Path == "/beranda.html"
	}
	// Aksi beranda hanya dari halaman beranda lokal & sebelum ujian.
	bolehBeranda := beranda && !a.modeUjian

	switch m.Aksi {
	case "siap":
		if bolehBeranda {
			// pemeriksaan diminta halaman sendiri (aksi "cek") setelah
			// menguji webcam & layar.
			a.kirimKeadaan()
			if u := a.mulaiOtomatis; u != "" {
				a.mulaiOtomatis = ""
				a.mulaiUjian(u)
			}
		} else {
			a.kirimStatus()
		}
	case "cek":
		if bolehBeranda {
			if m.Kamera != nil {
				a.kamera = m.Kamera
			}
			if m.Layar != nil {
				a.layar = m.Layar
			}
			a.kirimPemeriksaan()
		}
	case "buka_log":
		// Hanya dari Pengaturan (sandi pengawas) & sebelum ujian: Explorer
		// tidak boleh jadi jalan keluar siswa.
		if bolehBeranda {
			if ok, pesan := a.cekSandi(m.Sandi); !ok {
				a.kirim(map[string]any{"jenis": "toast", "tipe": "bahaya", "pesan": pesan})
				return
			}
			sistem.BukaTautan(a.folderLog)
		}
	case "cek_server":
		if bolehBeranda {
			a.cekServerAtur(m.URL, m.ID)
		}
	case "tes_koneksi":
		if bolehBeranda {
			a.tesKoneksi(m.URL)
		}
	case "tutup_terlarang":
		if bolehBeranda {
			daftar := a.k.Salin().DaftarTerlarang()
			go func() {
				_, gagal := sistem.TutupTerlarang(daftar)
				time.Sleep(400 * time.Millisecond)
				a.j.Kirim(func() {
					if len(gagal) > 0 {
						a.kirimToastBeranda("Gagal menutup: " + strings.Join(gagal, ", ") + ". Tutup manual atau jalankan sebagai Administrator.")
					}
					a.kirimPemeriksaan()
				})
			}()
		}
	case "mulai":
		if bolehBeranda {
			a.mulaiUjian(m.URL)
		}
	case "pengaturan_buka":
		if bolehBeranda {
			a.bukaPengaturan(m.Sandi)
		}
	case "pengaturan_simpan":
		if bolehBeranda {
			a.simpanPengaturan(m)
		}
	case "pengaturan_ekspor":
		if bolehBeranda {
			a.eksporPengaturan(m)
		}
	case "pengaturan_impor":
		if bolehBeranda {
			a.imporPengaturan(m.Sandi)
		}
	case "kamera":
		// laporan dari pratinjau webcam di halaman ujian
		if a.modeUjian && !lokal && a.k.WajibWebcam {
			switch m.Status {
			case "mati":
				a.langgar("kamera", m.Detail)
			case "tidak_didukung":
				log.Printf("webcam tidak tersedia di %s (alamat http:// di luar daftar server)", m.Detail)
			}
		}
	case "perbarui":
		if bolehBeranda {
			a.pasangPembaruan()
		}
	case "pembaruan_berkas":
		if bolehBeranda {
			a.pembaruanBerkas(m.Sandi)
		}
	case "pasang_komputer":
		if bolehBeranda {
			a.pasangKomputer(m.Sandi)
		}
	case "keluar_beranda": // dikirim beranda setelah tombol konfirmasi ditekan
		if bolehBeranda {
			a.pamit()
		}
	case "keluar":
		if !a.modeUjian {
			if bolehBeranda {
				a.pamit()
			}
			return
		}
		if ok, pesan := a.cekKeluar(m.Sandi); ok {
			log.Printf("keluar ujian dengan sandi keluar (pelanggaran total %d)", a.totalLanggar)
			a.pamit()
		} else {
			a.kirim(map[string]any{"jenis": "keluar", "ok": false, "pesan": pesan})
		}
	case "keluar_web":
		switch {
		case (a.modeUjian && a.k.IzinkanKeluarDariWeb && !lokal || !a.modeUjian && beranda) && !m.Yakin:
			a.kirim(map[string]any{"jenis": "konfirmasi_keluar"})
		case a.modeUjian && a.k.IzinkanKeluarDariWeb && !lokal:
			log.Printf("keluar ujian atas permintaan web %s (pelanggaran total %d)", sumber, a.totalLanggar)
			a.pamit()
		case !a.modeUjian && beranda:
			a.pamit()
		default:
			a.kirim(map[string]any{"jenis": "minta_sandi_keluar"})
		}
	case "buka_kunci":
		if !a.terkunci {
			a.kirimStatus()
			return
		}
		if ok, pesan := a.cekKeluar(m.Sandi); ok {
			log.Printf("kunci dibuka pengawas setelah %d pelanggaran", a.pelanggaran)
			a.terkunci = false
			a.pelanggaran = 0
			a.kirim(map[string]any{"jenis": "buka", "ok": true, "maks": a.k.MaksPelanggaran})
		} else {
			a.kirim(map[string]any{"jenis": "buka", "ok": false, "pesan": pesan})
		}
	case "beranda_ujian":
		if a.modeUjian {
			a.j.Navigasi(a.urlUjian)
		}
	case "coba_lagi":
		if a.modeUjian {
			tujuan := a.urlTerakhir
			if tujuan == "" {
				tujuan = a.urlUjian
			}
			a.j.Navigasi(tujuan)
		}
	}
}

func (a *Aplikasi) kirimToastBeranda(p string) {
	a.kirim(map[string]any{"jenis": "mulai_gagal", "pesan": p})
}

func (a *Aplikasi) kirimKeadaan() {
	k := a.k
	a.kirim(map[string]any{
		"jenis":           "keadaan",
		"aplikasi":        k.NamaAplikasi,
		"tema":            k.Tema,
		"pola":            k.Pola,
		"warna_utama":     k.WarnaUtama,
		"warna_aksen":     k.WarnaAksen,
		"latar_gelap":     k.LatarGelap,
		"sekolah":         k.NamaSekolah,
		"nama_ujian":      k.NamaUjian,
		"logo":            alamatLogo(k.Logo),
		"pengumuman":      k.Pengumuman,
		"versi":           versi.Versi,
		"os":              a.namaOS,
		"mesin":           a.versiMesin,
		"server":          k.Server,
		"kunci_server":    k.KunciServer,
		"sandi_diatur":    k.SandiDiatur(),
		"status_konfig":   a.statusK,
		"galat_konfig":    a.galatK,
		"mode_pengembang": k.ModePengembang,
		"tolak_monitor":   k.TolakMultiMonitor,
		"izinkan_ss":      k.IzinkanScreenshot,
		"maks":            k.MaksPelanggaran,
		"wajib_webcam":    k.WajibWebcam,
		"izinkan_kamera":  k.IzinkanKamera,
		"komputer":        namaKomputer(),
		"ip":              ipKomputer(),
		"url_lain":        a.urlLain,
		"pembaruan":       a.pemb,
	})
}

func (a *Aplikasi) kirimStatus() {
	a.kirim(map[string]any{
		"jenis":       "status",
		"terkunci":    a.terkunci,
		"pesan_kunci": a.pesanKunci,
		"pelanggaran": a.pelanggaran,
		"maks":        a.k.MaksPelanggaran,
		"webcam":      a.modeUjian && a.k.WajibWebcam,
		"tema":        a.k.Tema,
		"gaya":        a.gayaBilah(),
	})
}

// gayaBilah token warna bilah ujian bila tema kustom.
func (a *Aplikasi) gayaBilah() map[string]string {
	if a.k.Tema != "kustom" {
		return nil
	}
	return aset.TokenBilah(a.k.WarnaUtama, a.k.WarnaAksen, a.k.LatarGelap)
}

func namaKomputer() string {
	n, _ := os.Hostname()
	return n
}

func ipKomputer() string {
	ip, _ := sistem.Jaringan()
	return ip
}

// ---- pemeriksaan perangkat -----------------------------------------------------

type itemCek struct {
	Kode   string `json:"kode"`
	Judul  string `json:"judul"`
	Status string `json:"status"` // ok | peringatan | gagal
	Detail string `json:"detail"`
}

type hasilCek struct {
	Jenis      string    `json:"jenis"`
	Item       []itemCek `json:"item"`
	Terlarang  []string  `json:"terlarang"`
	BolehMulai bool      `json:"boleh_mulai"`
}

// infoUji data untuk pemeriksaan: hasil uji halaman beranda (webcam &
// layar diuji JavaScript) + keadaan aplikasi. Aman dibawa ke goroutine.
type infoUji struct {
	kamera     *statusKamera
	layar      *ukuranLayar
	monitor    int
	versiMesin string
	mesinTetap bool
	namaOS     string
	dataDir    string
	klien      klienServer
}

func (a *Aplikasi) infoUji() infoUji {
	return infoUji{a.kamera, a.layar, a.j.JumlahMonitor(), a.versiMesin, a.mesinTetap, a.namaOS, folderData(), a.klien()}
}

func ukuranGB(b uint64) string {
	if b >= 10<<30 {
		return fmt.Sprintf("%.0f GB", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
}

// jamServer membandingkan jam komputer dengan header Date server ujian.
func jamServer(k *konfig.Konfig, kl klienServer) (selisih time.Duration, ok bool) {
	if len(k.Server) == 0 {
		return 0, false
	}
	res, err := kl.get(k.Server[0].URL, 4*time.Second)
	if err != nil {
		return 0, false
	}
	res.Body.Close()
	t, err := http.ParseTime(res.Header.Get("Date"))
	if err != nil {
		return 0, false
	}
	return time.Since(t), true
}

// hitungPemeriksaan aman dijalankan di goroutine (k = salinan).
func hitungPemeriksaan(k *konfig.Konfig, uji infoUji) hasilCek {
	monitor, versiMesin, namaOS := uji.monitor, uji.versiMesin, uji.namaOS
	h := hasilCek{Jenis: "pemeriksaan"}
	tambah := func(kode, judul, status, detail string) {
		h.Item = append(h.Item, itemCek{kode, judul, status, detail})
	}
	tingkat := func(tolak bool) string {
		if tolak {
			return "gagal"
		}
		return "peringatan"
	}

	tambah("os", "Sistem operasi", "ok", namaOS)
	tambah("mesin", "Mesin peramban", "ok", mesinLabel(uji.mesinTetap, versiMesin))

	if nama := sistem.NamaProsesor(); nama != "" {
		tambah("cpu", "Prosesor", "ok", fmt.Sprintf("%s · %d inti", nama, runtime.NumCPU()))
	} else {
		tambah("cpu", "Prosesor", "ok", fmt.Sprintf("%d inti", runtime.NumCPU()))
	}

	if total, sisa := sistem.Memori(); total > 0 {
		d := fmt.Sprintf("%s terpasang, %s tersedia", ukuranGB(total), ukuranGB(sisa))
		switch {
		case sisa < 700<<20:
			tambah("memori", "Memori (RAM)", "peringatan", d+" — tutup aplikasi lain agar ujian tidak lambat")
		case total < 3<<30:
			tambah("memori", "Memori (RAM)", "peringatan", d+" — RAM kecil, ujian bisa terasa lambat")
		default:
			tambah("memori", "Memori (RAM)", "ok", d)
		}
	}

	if bebas := sistem.RuangKosong(uji.dataDir); bebas > 0 {
		if bebas < 1<<30 {
			tambah("disk", "Penyimpanan", "peringatan", ukuranGB(bebas)+" tersisa — kosongkan ruang disk (minimal 1 GB)")
		} else {
			tambah("disk", "Penyimpanan", "ok", ukuranGB(bebas)+" tersisa")
		}
	}

	if ip, _ := sistem.Jaringan(); ip != "" {
		tambah("jaringan", "Jaringan", "ok", "Terhubung — alamat IP "+ip)
	} else {
		tambah("jaringan", "Jaringan", "peringatan", "Tidak terhubung ke jaringan. Periksa kabel LAN atau Wi-Fi.")
	}
	if k.ModeWiFi != "bebas" {
		st, d := nilaiWiFi(k.ModeWiFi, k.WiFiDiizinkan, sistem.WiFi())
		tambah("wifi", "WiFi", st, d)
	}

	if selisih, ok := jamServer(k, uji.klien); ok {
		menit := int(selisih.Abs().Minutes())
		if menit >= 3 {
			arah := "lebih cepat"
			if selisih < 0 {
				arah = "lebih lambat"
			}
			tambah("jam", "Jam komputer", "peringatan", fmt.Sprintf("%d menit %s dari server ujian — cocokkan jam & tanggal Windows", menit, arah))
		} else {
			tambah("jam", "Jam komputer", "ok", "Sesuai dengan jam server ujian")
		}
	}

	if l := uji.layar; l != nil && l.Lebar > 0 {
		tambah("layar", "Resolusi layar", "ok", fmt.Sprintf("%d × %d piksel", l.Lebar, l.Tinggi))
	}

	switch {
	case monitor > 1 && !k.TolakMultiMonitor:
		tambah("monitor", "Monitor", "ok", fmt.Sprintf("%d monitor — diizinkan pengawas; layar tambahan digelapkan selama ujian", monitor))
	case monitor > 1:
		tambah("monitor", "Monitor", "gagal", fmt.Sprintf("%d monitor terdeteksi — lepaskan monitor/proyektor tambahan", monitor))
	default:
		tambah("monitor", "Monitor", "ok", "1 monitor")
	}

	if ada, persen, mengisi := sistem.Baterai(); ada {
		switch {
		case mengisi:
			tambah("baterai", "Daya", "ok", fmt.Sprintf("Baterai %d%%, sedang diisi", persen))
		case k.BateraiMin > 0 && persen < k.BateraiMin:
			tambah("baterai", "Daya", "gagal", fmt.Sprintf("Baterai %d%%, di bawah batas %d%% — colokkan pengisi daya", persen, k.BateraiMin))
		case persen < 30:
			tambah("baterai", "Daya", "peringatan", fmt.Sprintf("Baterai tinggal %d%% dan tidak diisi — colokkan pengisi daya", persen))
		default:
			tambah("baterai", "Daya", "ok", fmt.Sprintf("Baterai %d%% — sebaiknya colokkan pengisi daya", persen))
		}
	} else {
		tambah("baterai", "Daya", "ok", "Listrik langsung (tanpa baterai)")
	}

	switch {
	case !k.WajibWebcam:
		d := "Tidak diwajibkan pengawas"
		if uji.kamera != nil && uji.kamera.Detail != "" {
			d += " — " + uji.kamera.Detail
		}
		tambah("kamera", "Webcam", "ok", d)
	case uji.kamera == nil:
		tambah("kamera", "Webcam", "gagal", "Wajib — belum diperiksa")
	case uji.kamera.OK:
		tambah("kamera", "Webcam", "ok", "Wajib — "+uji.kamera.Detail)
	default:
		tambah("kamera", "Webcam", "gagal", "Wajib — "+uji.kamera.Detail)
	}

	ada, nyala, errBT := sistem.Bluetooth()
	switch {
	case errBT != nil && !k.IzinkanBluetooth:
		tambah("bluetooth", "Bluetooth", "peringatan", "Status Bluetooth tidak terbaca — pastikan Bluetooth mati")
	case errBT != nil || !ada && k.IzinkanBluetooth:
	case !ada:
		tambah("bluetooth", "Bluetooth", "ok", "Komputer tanpa Bluetooth")
	case k.IzinkanBluetooth:
		tambah("bluetooth", "Bluetooth", "ok", "Diizinkan pengawas — "+map[bool]string{true: "menyala", false: "mati"}[nyala])
	case nyala:
		tambah("bluetooth", "Bluetooth", "gagal", "Menyala — matikan Bluetooth (dilarang pengawas selama ujian)")
	default:
		tambah("bluetooth", "Bluetooth", "ok", "Mati — sesuai aturan pengawas")
	}
	izin := map[bool]string{true: "diizinkan", false: "dimatikan"}
	tambah("suara", "Suara & mikrofon", "ok", "Suara halaman ujian "+izin[k.IzinkanSuara]+" · mikrofon "+izin[k.IzinkanMikrofon])

	if sistem.SesiRemote() {
		tambah("remote", "Akses jarak jauh", tingkat(k.TolakRemoteDesktop), "Aplikasi dijalankan lewat Remote Desktop")
	} else {
		tambah("remote", "Akses jarak jauh", "ok", "Tidak ada sesi remote")
	}

	if vm, info := sistem.MesinVirtual(); vm {
		tambah("vm", "Mesin virtual", tingkat(k.TolakMesinVirtual), "Terdeteksi: "+info)
	} else {
		tambah("vm", "Mesin virtual", "ok", "Komputer fisik")
	}

	if runtime.GOOS == "windows" {
		if sistem.Admin() {
			tambah("admin", "Hak akses", "ok", "Administrator — penguncian penuh (Task Manager & layar Ctrl+Alt+Del dimatikan)")
		} else {
			tambah("admin", "Hak akses", "peringatan", "Pengguna biasa — Task Manager dari Ctrl+Alt+Del tidak bisa dimatikan, hanya ditutup paksa. Aktifkan \"Minta hak Administrator\" di Pengaturan.")
		}
	}

	var nama []string
	for _, p := range sistem.CariTerlarang(k.DaftarTerlarang()) {
		if !slices.Contains(nama, p.Nama) {
			nama = append(nama, p.Nama)
		}
	}
	h.Terlarang = nama
	switch {
	case len(nama) == 0:
		tambah("aplikasi", "Aplikasi terlarang", "ok", "Tidak ada yang berjalan")
	case k.ModePengembang:
		tambah("aplikasi", "Aplikasi terlarang", "peringatan", "Berjalan (tidak ditutup karena mode pengembang): "+strings.Join(nama, ", "))
	case k.TutupAplikasiTerlarang:
		tambah("aplikasi", "Aplikasi terlarang", "peringatan", "Akan ditutup otomatis saat ujian dimulai: "+strings.Join(nama, ", "))
	default:
		tambah("aplikasi", "Aplikasi terlarang", "gagal", "Tutup dulu: "+strings.Join(nama, ", "))
	}

	if k.IzinkanScreenshot {
		tambah("ss", "Tangkapan layar", "ok", "Diizinkan pengawas — PrintScreen & Snipping Tool dapat dipakai")
	}

	switch {
	case k.ModePengembang:
		tambah("mode", "Mode pengembang", "peringatan", "Penguncian & penutupan aplikasi dimatikan")
	case !k.SandiDiatur():
		tambah("sandi", "Sandi pengawas", "gagal", "Belum dibuat — buka Pengaturan")
	}

	h.BolehMulai = true
	for _, it := range h.Item {
		if it.Status == "gagal" {
			h.BolehMulai = false
		}
	}
	return h
}

// nilaiWiFi menilai sambungan WiFi terhadap aturan pengawas (status, detail).
func nilaiWiFi(mode string, izin []string, w sistem.InfoWiFi) (string, string) {
	if !w.Tersambung {
		if mode == "kabel" {
			return "ok", "Tidak memakai WiFi — sesuai aturan kabel LAN"
		}
		return "ok", "Tidak memakai WiFi"
	}
	nama := ""
	if w.SSID != "" {
		nama = " \"" + w.SSID + "\""
	}
	switch mode {
	case "kabel":
		return "gagal", "Tersambung ke WiFi" + nama + " — pengawas mewajibkan kabel LAN. Putuskan WiFi lalu pasang kabel LAN."
	case "ssid":
		daftar := strings.Join(izin, ", ")
		if daftar == "" {
			daftar = "(belum diisi pengawas)"
		}
		if !w.SSIDTerbaca {
			return "gagal", "Nama WiFi tidak terbaca. Di Windows buka Pengaturan → Privasi & keamanan → Lokasi, nyalakan \"Izinkan aplikasi desktop mengakses lokasi\", lalu periksa ulang."
		}
		for _, s := range izin {
			if strings.EqualFold(strings.TrimSpace(s), w.SSID) {
				return "ok", "Tersambung ke WiFi" + nama + " — diizinkan pengawas"
			}
		}
		return "gagal", "WiFi" + nama + " tidak diizinkan pengawas — sambungkan ke: " + daftar
	}
	return "ok", "Tersambung ke WiFi" + nama
}

func mesinLabel(tetap bool, v string) string {
	switch {
	case runtime.GOOS != "windows":
		return "WebKitGTK " + v + " · diperbarui lewat pembaruan sistem"
	case tetap:
		return "Chromium (WebView2 versi tetap) " + v + " · dari folder runtime"
	}
	return "Chromium (Microsoft Edge WebView2) " + v + " · diperbarui otomatis oleh Microsoft"
}

func (a *Aplikasi) kirimPemeriksaan() {
	k, uji := a.k.Salin(), a.infoUji()
	go func() {
		// Izin perangkat yang diatur admin di server CBT Ujian Online (server
		// pertama di daftar) berlaku sejak pemeriksaan ini.
		var host string
		var info *infoLamtim
		if len(k.Server) > 0 {
			host = konfig.HostDari(k.Server[0].URL)
			if info = uji.klien.deteksiLamtim(k.Server[0].URL, false); info != nil {
				k.TerapkanPerangkat(host, info.perangkat)
			}
		}
		h := hitungPemeriksaan(k, uji)
		a.j.Kirim(func() {
			if !a.modeUjian {
				a.terapkanInfoServer(host, info)
				a.kirim(h)
			}
		})
	}()
}

// ---- ujian ---------------------------------------------------------------------

// mulaiUjian: alamat tanpa http:// atau https:// dideteksi dulu di latar
// belakang (coba HTTPS, lalu HTTP).
// Kode keluar & izin perangkat terbaru diambil dari server CBT Ujian Online
// lebih dulu, supaya perubahan admin langsung berlaku di ujian ini.
func (a *Aplikasi) mulaiUjian(raw string) {
	if a.modeUjian {
		return
	}
	kl := a.klien()
	go func() {
		u := konfig.NormalisasiURL(raw)
		if tanpaSkema(raw) {
			u = kl.tentukanURL(raw)
		}
		var info *infoLamtim
		if u != "" {
			info = kl.deteksiLamtim(u, false)
		}
		a.j.Kirim(func() { a.mulaiDengan(raw, u, info) })
	}()
}

func (a *Aplikasi) mulaiDengan(raw, u string, info *infoLamtim) {
	gagal := func(p string, cek *hasilCek) {
		a.kirim(map[string]any{"jenis": "mulai_gagal", "pesan": p, "cek": cek})
	}
	if a.modeUjian {
		return
	}
	if u == "" {
		gagal("Alamat server tidak sah.", nil)
		return
	}
	dariDaftar := slices.ContainsFunc(a.k.Server, func(s konfig.Server) bool { return s.URL == u })
	if a.k.KunciServer && !dariDaftar {
		gagal("Server harus dipilih dari daftar.", nil)
		return
	}
	if a.pemb.Ada && a.pemb.Wajib {
		gagal("Pasang pembaruan wajib terlebih dahulu.", nil)
		return
	}
	a.terapkanInfoServer(konfig.HostDari(u), info)
	k := a.k.Salin()
	if k.TutupAplikasiTerlarang && !k.ModePengembang {
		if _, g := sistem.TutupTerlarang(k.DaftarTerlarang()); len(g) > 0 {
			time.Sleep(700 * time.Millisecond)
			// Proses milik layanan/Administrator (misal RustDesk, AnyDesk
			// terpasang sebagai service) tidak bisa ditutup tanpa hak admin.
			if sisa := namaProses(sistem.CariTerlarang(k.DaftarTerlarang())); len(sisa) > 0 {
				gagal("Aplikasi berikut tidak bisa ditutup otomatis: "+strings.Join(sisa, ", ")+
					".\nTutup secara manual (termasuk dari ikon di pojok kanan bawah layar), atau minta pengawas mengaktifkan \"Minta hak Administrator\" di Pengaturan.", nil)
				return
			}
		}
	}
	// Jam server tidak dicek ulang di sini (jaringan) — cukup di pemeriksaan.
	uji := a.infoUji()
	uji.klien = klienServer{}
	kCek := k.Salin()
	kCek.Server = nil
	cek := hitungPemeriksaan(kCek, uji)
	if !cek.BolehMulai {
		var alasan []string
		for _, it := range cek.Item {
			if it.Status == "gagal" {
				alasan = append(alasan, "• "+it.Judul+": "+it.Detail)
			}
		}
		gagal("Ujian belum dapat dimulai:\n"+strings.Join(alasan, "\n"), &cek)
		return
	}

	if !k.ModePengembang {
		if err := a.j.AktifkanKunci(jendela.OpsiKunci{
			BlokirSalinTempel: k.BlokirSalinTempel,
			PantauMonitor:     k.TolakMultiMonitor,
			TutupMonitorLain:  !k.TolakMultiMonitor,
			IzinkanScreenshot: k.IzinkanScreenshot,
		}); err != nil {
			log.Printf("aktifkan kunci: %v", err)
			gagal("Gagal mengunci sistem: "+err.Error(), nil)
			return
		}
	}
	a.modeUjian = true
	a.j.Bisukan(!k.IzinkanSuara)
	a.urlUjian, a.urlTerakhir = u, u
	a.hostUjian = konfig.HostDari(u)
	a.hostLain = ""
	if !dariDaftar {
		a.hostLain = konfig.HostDari(u)
		a.urlLain = raw
	}
	a.pelanggaran, a.totalLanggar, a.terkunci = 0, 0, false
	a.appDilapor = map[string]bool{}
	if !k.ModePengembang {
		a.mulaiPantau(k)
	}
	log.Printf("ujian dimulai: %s (kunci=%v)", u, !k.ModePengembang)
	a.j.Navigasi(u)
}

// mulaiPantau menutup aplikasi terlarang yang dibuka selama ujian.
func (a *Aplikasi) mulaiPantau(k *konfig.Konfig) {
	if a.hentiPantau != nil {
		close(a.hentiPantau)
	}
	henti := make(chan struct{})
	a.hentiPantau = henti
	daftar, tutup := k.DaftarTerlarang(), k.TutupAplikasiTerlarang
	cekBT, modeWiFi, izinWiFi := !k.IzinkanBluetooth, k.ModeWiFi, k.WiFiDiizinkan
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		var putaran int
		var langgarBT, langgarWiFi bool // dilaporkan sekali per kejadian
		for {
			select {
			case <-henti:
				return
			case <-t.C:
			}
			if putaran++; putaran%2 == 0 {
				if cekBT {
					if _, nyala, err := sistem.Bluetooth(); err == nil {
						if nyala && !langgarBT {
							a.j.Kirim(func() { a.langgar("bluetooth", "Bluetooth dinyalakan") })
						}
						langgarBT = nyala
					}
				}
				if modeWiFi != "bebas" {
					st, d := nilaiWiFi(modeWiFi, izinWiFi, sistem.WiFi())
					if st == "gagal" && !langgarWiFi {
						a.j.Kirim(func() { a.langgar("wifi", d) })
					}
					langgarWiFi = st == "gagal"
				}
			}
			ditemukan := sistem.CariTerlarang(daftar)
			if len(ditemukan) == 0 {
				continue
			}
			var nama []string
			if tutup {
				t, g := sistem.TutupTerlarang(daftar)
				nama = append(t, g...)
			} else {
				for _, p := range ditemukan {
					nama = append(nama, p.Nama)
				}
			}
			a.j.Kirim(func() {
				for _, n := range nama {
					kunci := strings.ToLower(n)
					if a.appDilapor[kunci] {
						continue
					}
					a.appDilapor[kunci] = true
					a.langgar("aplikasi", n)
				}
			})
		}
	}()
}

func (a *Aplikasi) langgar(jenis, detail string) {
	if !a.modeUjian {
		return
	}
	a.pelanggaran++
	a.totalLanggar++
	var pesan string
	switch jenis {
	case "fokus":
		pesan = "Pelanggaran: Anda meninggalkan jendela ujian."
	case "monitor":
		pesan = "Pelanggaran: monitor tambahan terdeteksi. Lepaskan monitor tambahan."
	case "aplikasi":
		pesan = "Pelanggaran: aplikasi terlarang dibuka (" + detail + ")."
	case "kamera":
		pesan = "Pelanggaran: webcam terputus atau tertutup. Pastikan webcam menyala."
	case "bluetooth":
		pesan = "Pelanggaran: Bluetooth dinyalakan. Matikan Bluetooth."
	case "wifi":
		pesan = "Pelanggaran: sambungan WiFi tidak diizinkan. " + detail
	default:
		pesan = "Pelanggaran: " + detail
	}
	log.Printf("PELANGGARAN #%d [%s] %s", a.totalLanggar, jenis, detail)
	maks := a.k.MaksPelanggaran
	a.kirim(map[string]any{"jenis": "pelanggaran", "jenis_pelanggaran": jenis, "jumlah": a.pelanggaran, "maks": maks, "pesan": pesan})
	if maks > 0 && a.pelanggaran >= maks && !a.terkunci {
		a.terkunci = true
		a.pesanKunci = fmt.Sprintf("Ujian dikunci karena %d pelanggaran. Panggil pengawas untuk membuka.", a.pelanggaran)
		log.Printf("ujian DIKUNCI setelah %d pelanggaran", a.pelanggaran)
		a.kirim(map[string]any{"jenis": "kunci", "pesan": a.pesanKunci})
	}
}

// cekSandi: sandi pengawas (membuka Pengaturan).
func (a *Aplikasi) cekSandi(s string) (bool, string) {
	if !a.k.SandiDiatur() {
		return true, "" // hanya mungkin di mode pengembang
	}
	return a.cekDengan(s, "pengawas", a.k.CekSandi)
}

// cekKeluar: sandi keluar ujian & membuka layar terkunci — kode keluar server
// lamtim CBT bila ada, selain itu sandi keluar exambro; sandi darurat selalu.
func (a *Aplikasi) cekKeluar(s string) (bool, string) {
	kode := a.k.KodeServer(a.hostUjian)
	return a.cekDengan(s, "keluar", func(x string) bool { return a.k.CekKeluar(x, kode) })
}

func (a *Aplikasi) cekDengan(s, nama string, cocok func(string) bool) (bool, string) {
	if sisa := time.Until(a.jedaSandi); sisa > 0 {
		return false, fmt.Sprintf("Terlalu banyak percobaan. Tunggu %d detik.", int(sisa.Seconds())+1)
	}
	if cocok(s) {
		a.gagalSandi = 0
		return true, ""
	}
	a.gagalSandi++
	log.Printf("sandi %s salah (%d)", nama, a.gagalSandi)
	if a.gagalSandi >= 5 {
		a.gagalSandi = 0
		a.jedaSandi = time.Now().Add(time.Minute)
		return false, "Sandi salah 5 kali. Tunggu 60 detik."
	}
	return false, "Sandi salah."
}

// pamit menutup aplikasi atas permintaan pengguna (sesudah konfirmasi atau
// sandi keluar): bunyi keluar diputar dulu di halaman bila diatur pengawas.
func (a *Aplikasi) pamit() {
	if a.pamitan {
		return
	}
	a.pamitan = true
	if !a.k.SuaraKeluar {
		a.keluarAplikasi()
		return
	}
	a.j.Bisukan(false)
	a.kirim(map[string]any{"jenis": "pamit", "volume": a.k.VolumeKeluar})
	time.AfterFunc(900*time.Millisecond, func() { a.j.Kirim(a.keluarAplikasi) })
}

func (a *Aplikasi) keluarAplikasi() {
	if a.hentiPantau != nil {
		close(a.hentiPantau)
		a.hentiPantau = nil
	}
	a.modeUjian = false
	a.j.NonaktifkanKunci()
	a.j.Tutup()
}

// ---- navigasi --------------------------------------------------------------------

func (a *Aplikasi) izinkanNavigasi(raw string, jendelaBaru bool) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "about":
		return raw == "about:blank" || strings.HasPrefix(raw, "about:srcdoc")
	case "blob", "data":
		return a.modeUjian
	case "http", "https":
	default:
		a.tolak(raw) // file:, ms-settings:, mailto:, zoommtg: ... bisa membuka aplikasi lain
		return false
	}
	if raw == a.basis || strings.HasPrefix(raw, a.basis+"/") {
		if !a.modeUjian {
			return true
		}
		return u.Path == "/galat" || u.Path == "/galat.html"
	}
	if !a.modeUjian {
		return false
	}
	if a.k.HostDiizinkan(u.Hostname(), a.hostLain) {
		return true
	}
	a.tolak(raw)
	return false
}

func (a *Aplikasi) tolak(raw string) {
	log.Printf("navigasi diblokir: %s", raw)
	if !a.modeUjian || time.Since(a.tolakTerakhir) < 2*time.Second {
		return
	}
	a.tolakTerakhir = time.Now()
	host := raw
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		host = u.Host
	}
	a.j.Kirim(func() {
		a.kirim(map[string]any{"jenis": "toast", "tipe": "waspada", "pesan": "Alamat diblokir selama ujian: " + host})
	})
}

func (a *Aplikasi) navigasiSelesai(raw string, sukses bool, kode int) {
	lokal := raw == a.basis || strings.HasPrefix(raw, a.basis+"/")
	if sukses {
		if a.modeUjian && !lokal && strings.HasPrefix(raw, "http") {
			a.urlTerakhir = raw
		}
		return
	}
	const dibatalkan = 14 // COREWEBVIEW2_WEB_ERROR_STATUS_OPERATION_CANCELED
	if !a.modeUjian || lokal || kode == dibatalkan {
		return
	}
	tujuan := raw
	if tujuan == "" || !strings.HasPrefix(tujuan, "http") {
		tujuan = a.urlTerakhir
	}
	a.urlTerakhir = tujuan
	log.Printf("gagal memuat %s (kode %d)", tujuan, kode)
	a.j.Navigasi(a.basis + "/galat?u=" + url.QueryEscape(tujuan) + "&k=" + strconv.Itoa(kode) + "&t=" + a.k.Tema)
}

// ---- pengaturan -------------------------------------------------------------------

func (a *Aplikasi) bukaPengaturan(sandi string) {
	if a.k.SandiDiatur() {
		if ok, pesan := a.cekSandi(sandi); !ok {
			a.kirim(map[string]any{"jenis": "pengaturan", "ok": false, "pesan": pesan})
			return
		}
	}
	a.imporK = nil
	a.kodeTertunda, a.perangkatTertunda = map[string]string{}, map[string]*konfig.PerangkatServer{}
	salin := tanpaRahasia(a.k)
	a.kirim(map[string]any{
		"jenis": "pengaturan", "ok": true, "konfig": salin, "sandi_diatur": a.k.SandiDiatur(),
		"sandi_keluar_diatur": a.k.SandiKeluar != "", "darurat_bawaan": a.k.DaruratBawaan(),
		"kode_server": hostKode(a.k.KodeKeluarServer), "darurat_bawaan_teks": konfig.SandiDaruratBawaan,
		"folder_log":      a.folderLog,
		"pasang":          infoPasang(),
		"aplikasi_bawaan": konfig.AplikasiTerlarangBawaan, "repo_bawaan": versi.Repo, "versi": versi.Versi,
	})
}

// bangunKonfig memvalidasi isi formulir pengaturan dan menggabungkannya
// dengan konfigurasi tersimpan (hash sandi tidak pernah datang dari halaman).
func (a *Aplikasi) bangunKonfig(raw json.RawMessage) (*konfig.Konfig, string) {
	baru := a.k.Salin()
	if err := json.Unmarshal(raw, baru); err != nil {
		return nil, "Data pengaturan tidak sah."
	}
	baru.SandiPengawas, baru.SandiKeluar, baru.SandiDarurat, baru.Segel = a.k.SandiPengawas, a.k.SandiKeluar, a.k.SandiDarurat, ""
	baru.KodeKeluarServer = a.k.Salin().KodeKeluarServer
	// Izin perangkat yang diatur server tidak bisa diubah dari formulir; bila
	// server itu dihapus dari daftar, pengawas kembali mengatur manual.
	baru.PerangkatDariServer = ""
	if h := a.k.PerangkatDariServer; h != "" && slices.ContainsFunc(baru.Server, func(s konfig.Server) bool { return konfig.HostDari(s.URL) == h }) {
		baru.PerangkatDariServer = h
		baru.SalinPerangkat(a.k)
	}
	if !konfig.LogoSah(baru.Logo) {
		return nil, "Logo sekolah tidak sah atau terlalu besar. Unggah ulang gambar PNG/JPG."
	}
	for _, s := range baru.Server {
		if konfig.NormalisasiURL(s.URL) == "" {
			return nil, "Alamat server tidak sah: " + s.URL
		}
	}
	if r := strings.TrimSpace(baru.RepoGitHub); r != "" && strings.Count(r, "/") != 1 {
		return nil, "Repo GitHub harus berformat pemilik/repo."
	}
	if baru.WajibWebcam {
		baru.IzinkanKamera = true
	}
	if baru.ModeWiFi == "ssid" && !slices.ContainsFunc(baru.WiFiDiizinkan, func(s string) bool { return strings.TrimSpace(s) != "" }) {
		return nil, "Isi minimal satu nama WiFi yang diizinkan (Pengaturan → Perangkat & suara)."
	}
	return baru, ""
}

// simpanPengaturan: alamat server tanpa skema dilengkapi dulu (HTTPS bila
// server mendukung, selain itu HTTP) di latar belakang.
func (a *Aplikasi) simpanPengaturan(m pesanMasuk) {
	var isi struct {
		Server []konfig.Server `json:"server"`
	}
	if json.Unmarshal(m.Konfig, &isi) != nil || !slices.ContainsFunc(isi.Server, func(s konfig.Server) bool { return tanpaSkema(s.URL) }) {
		a.simpanPengaturanLanjut(m)
		return
	}
	kl := a.klien()
	go func() {
		var wg sync.WaitGroup
		for i := range isi.Server {
			if tanpaSkema(isi.Server[i].URL) {
				wg.Add(1)
				go func() { defer wg.Done(); isi.Server[i].URL = kl.tentukanURL(isi.Server[i].URL) }()
			}
		}
		wg.Wait()
		var peta map[string]json.RawMessage
		if json.Unmarshal(m.Konfig, &peta) == nil {
			peta["server"], _ = json.Marshal(isi.Server)
			m.Konfig, _ = json.Marshal(peta)
		}
		a.j.Kirim(func() { a.simpanPengaturanLanjut(m) })
	}()
}

func (a *Aplikasi) simpanPengaturanLanjut(m pesanMasuk) {
	balas := func(ok bool, pesan string) {
		a.kirim(map[string]any{"jenis": "pengaturan_tersimpan", "ok": ok, "pesan": pesan})
	}
	if a.k.SandiDiatur() {
		if ok, pesan := a.cekSandi(m.Sandi); !ok {
			balas(false, pesan)
			return
		}
	}
	lama := a.k
	baru, galat := a.bangunKonfig(m.Konfig)
	if baru == nil {
		balas(false, galat)
		return
	}
	if a.imporK != nil {
		if m.PakaiSandiImpor {
			for _, p := range []struct {
				tujuan *string
				dari   string
			}{
				{&baru.SandiPengawas, a.imporK.SandiPengawas}, {&baru.SandiKeluar, a.imporK.SandiKeluar}, {&baru.SandiDarurat, a.imporK.SandiDarurat},
			} {
				if p.dari != "" {
					*p.tujuan = p.dari
				}
			}
		}
		for h, v := range a.imporK.KodeKeluarServer {
			if baru.KodeKeluarServer == nil {
				baru.KodeKeluarServer = map[string]string{}
			}
			baru.KodeKeluarServer[h] = v
		}
	}
	for h, v := range a.kodeTertunda {
		if baru.KodeKeluarServer == nil {
			baru.KodeKeluarServer = map[string]string{}
		}
		if v == "" {
			delete(baru.KodeKeluarServer, h)
		} else {
			baru.KodeKeluarServer[h] = v
		}
	}
	for h, p := range a.perangkatTertunda {
		if slices.ContainsFunc(baru.Server, func(s konfig.Server) bool { return konfig.HostDari(s.URL) == h }) {
			baru.TerapkanPerangkat(h, p)
		}
	}
	switch {
	case m.HapusSandiKeluar:
		baru.SandiKeluar = ""
	case m.SandiKeluarBaru != "":
		h, err := konfig.BuatHash(m.SandiKeluarBaru, "Sandi keluar ujian")
		if err != nil {
			balas(false, err.Error())
			return
		}
		baru.SandiKeluar = h
	}
	switch {
	case m.ResetDarurat:
		baru.SandiDarurat = ""
	case m.SandiDaruratBaru != "":
		h, err := konfig.BuatHash(m.SandiDaruratBaru, "Sandi darurat")
		if err != nil {
			balas(false, err.Error())
			return
		}
		baru.SandiDarurat = h
	}
	if m.SandiBaru != "" {
		if err := baru.AturSandi(m.SandiBaru); err != nil {
			balas(false, err.Error())
			return
		}
	} else if !baru.SandiDiatur() {
		balas(false, "Sandi pengawas wajib dibuat (minimal 6 karakter).")
		return
	}
	if err := konfig.Simpan(baru); err != nil {
		balas(false, "Gagal menyimpan: "+err.Error())
		return
	}
	a.k, a.statusK, a.galatK = baru, konfig.StatusOK, ""
	a.imporK, a.kodeTertunda, a.perangkatTertunda = nil, map[string]string{}, map[string]*konfig.PerangkatServer{}
	a.terapkanBeranda(baru)
	if baru.ModePengembang != lama.ModePengembang {
		a.j.AturDevTools(baru.ModePengembang)
	}
	a.j.AturAntiTangkap(!baru.IzinkanScreenshot && !baru.ModePengembang)
	if baru.IzinkanMikrofon != lama.IzinkanMikrofon {
		a.j.AturMikrofon(baru.IzinkanMikrofon)
	}
	log.Printf("pengaturan disimpan")

	var ulang []string
	if baru.UserAgentTambahan != lama.UserAgentTambahan {
		ulang = append(ulang, "User-Agent")
	}
	if baru.IzinkanZoom != lama.IzinkanZoom || baru.IzinkanKamera != lama.IzinkanKamera ||
		(baru.IzinkanKamera && !slices.Equal(asalHTTP(baru.Server), asalHTTP(lama.Server))) {
		ulang = append(ulang, "zoom/kamera")
	}
	if baru.IzinkanMikrofon && !lama.IzinkanMikrofon && !lama.IzinkanKamera && len(asalHTTP(baru.Server)) > 0 {
		ulang = append(ulang, "mikrofon untuk server http://")
	}
	if baru.AbaikanSertifikat != lama.AbaikanSertifikat {
		ulang = append(ulang, "sertifikat HTTPS")
	}
	if baru.NamaAplikasi != lama.NamaAplikasi {
		ulang = append(ulang, "nama jendela")
	}
	pesan := ""
	if len(ulang) > 0 {
		pesan = "Pengaturan disimpan. Perubahan " + strings.Join(ulang, ", ") + " berlaku setelah aplikasi dibuka ulang."
	}
	balas(true, pesan)

	pembaruBerubah := baru.RepoGitHub != lama.RepoGitHub || baru.PeriksaPembaruan != lama.PeriksaPembaruan
	if pembaruBerubah {
		a.aturPembaru()
		a.pemb.hasil, a.pemb.Ada, a.pemb.Wajib = nil, false, false
		a.periksaPembaruan()
	}
	a.kirimKeadaan() // halaman menjalankan ulang pemeriksaan sendiri
}

// ---- pembaruan ----------------------------------------------------------------------

func (a *Aplikasi) aturPembaru() {
	repo := strings.TrimSpace(a.k.RepoGitHub)
	if repo == "" {
		repo = versi.Repo
	}
	a.pembaru = &pembaruan.Pembaru{
		Repo:          repo,
		VersiSekarang: versi.Versi,
		KunciPublik:   versi.KunciPublik(),
		Klien:         &http.Client{Timeout: 0},
	}
	a.pemb.Aktif = a.k.PeriksaPembaruan && a.pembaru.Aktif()
}

func (a *Aplikasi) periksaPembaruan() {
	if !a.pemb.Aktif || a.pemb.Memeriksa || a.pemb.Memasang {
		return
	}
	a.pemb.Memeriksa = true
	p := *a.pembaru
	go func() {
		ctx, batal := context.WithTimeout(context.Background(), 15*time.Second)
		defer batal()
		h, err := p.Periksa(ctx)
		a.j.Kirim(func() {
			a.pemb.Memeriksa = false
			if err != nil {
				// Lab tanpa internet normal; jangan ganggu siswa, cukup dicatat.
				log.Printf("periksa pembaruan: %v", err)
				if strings.Contains(err.Error(), "tanda tangan") {
					a.pemb.Galat = err.Error()
				}
			} else {
				a.pemb.hasil = h
				a.pemb.Ada = h.Ada && h.Aset != nil
				a.pemb.Wajib = a.pemb.Ada && h.Wajib
				a.pemb.Versi, a.pemb.Catatan, a.pemb.Galat = h.Info.Versi, h.Info.Catatan, ""
				log.Printf("pembaruan: terbaru %s, sekarang %s, ada=%v wajib=%v", h.Info.Versi, versi.Versi, a.pemb.Ada, a.pemb.Wajib)
			}
			if a.modeUjian {
				return
			}
			a.kirimKeadaan()
			if a.pemb.Wajib {
				a.pasangPembaruan()
			}
		})
	}()
}

func (a *Aplikasi) pasangPembaruan() {
	if a.modeUjian || a.pemb.Memasang || a.pemb.hasil == nil || !a.pemb.Ada {
		return
	}
	a.pemb.Memasang, a.pemb.Persen, a.pemb.Galat = true, 0, ""
	a.kirimKeadaan()
	h, p, v := a.pemb.hasil, *a.pembaru, a.pemb.Versi
	log.Printf("memasang pembaruan %s", v)
	go func() {
		ctx, batal := context.WithTimeout(context.Background(), 30*time.Minute)
		defer batal()
		exe, err := p.Pasang(ctx, h, func(sudah, total int64) {
			persen := 0
			if total > 0 {
				persen = int(sudah * 100 / total)
			}
			a.j.Kirim(func() {
				a.pemb.Persen = persen
				a.kirim(map[string]any{"jenis": "pembaruan_kemajuan", "persen": persen, "versi": v})
			})
		})
		a.j.Kirim(func() {
			if err == nil {
				err = pembaruan.MulaiUlang(exe)
			}
			if err != nil {
				log.Printf("pembaruan gagal: %v", err)
				a.pemb.Memasang, a.pemb.Galat = false, err.Error()
				a.kirimKeadaan()
				return
			}
			log.Printf("pembaruan %s terpasang, memulai ulang", v)
			a.keluarAplikasi()
		})
	}()
}

// ---- cadangan pengaturan (ekspor / impor) ------------------------------------------

func (a *Aplikasi) eksporPengaturan(m pesanMasuk) {
	balas := func(ok bool, pesan string) {
		a.kirim(map[string]any{"jenis": "ekspor", "ok": ok, "pesan": pesan})
	}
	if a.k.SandiDiatur() {
		if ok, pesan := a.cekSandi(m.Sandi); !ok {
			balas(false, pesan)
			return
		}
	}
	k, galat := a.bangunKonfig(m.Konfig)
	if k == nil {
		balas(false, galat)
		return
	}
	data, err := konfig.Ekspor(k, versi.Versi, m.SertakanSandi)
	if err != nil {
		balas(false, "Gagal membuat cadangan: "+err.Error())
		return
	}
	// Dialog modal tidak boleh dibuka di dalam event mesin peramban.
	a.j.Kirim(func() {
		a.j.PilihBerkas(jendela.DialogBerkas{Simpan: true, Judul: "Simpan cadangan pengaturan", NamaBawaan: konfig.NamaBerkasCadangan(k)},
			func(path string, ok bool) {
				if !ok {
					balas(false, "")
					return
				}
				if err := os.WriteFile(path, data, 0o600); err != nil {
					balas(false, "Gagal menyimpan berkas: "+err.Error())
					return
				}
				log.Printf("pengaturan diekspor ke %s", path)
				balas(true, "Cadangan tersimpan di "+path)
			})
	})
}

func (a *Aplikasi) imporPengaturan(sandi string) {
	balas := func(o map[string]any) {
		o["jenis"] = "impor"
		a.kirim(o)
	}
	if a.k.SandiDiatur() {
		if ok, pesan := a.cekSandi(sandi); !ok {
			balas(map[string]any{"ok": false, "pesan": pesan})
			return
		}
	}
	a.j.Kirim(func() {
		a.j.PilihBerkas(jendela.DialogBerkas{Judul: "Pilih berkas cadangan pengaturan"}, func(path string, ok bool) {
			if !ok {
				balas(map[string]any{"ok": false, "pesan": ""})
				return
			}
			info, err := os.Stat(path)
			if err != nil || info.Size() > 1<<20 {
				balas(map[string]any{"ok": false, "pesan": "Berkas tidak dapat dibaca atau terlalu besar."})
				return
			}
			data, err := os.ReadFile(path)
			if err != nil {
				balas(map[string]any{"ok": false, "pesan": "Berkas tidak dapat dibaca: " + err.Error()})
				return
			}
			k, meta, err := konfig.Impor(data)
			if err != nil {
				balas(map[string]any{"ok": false, "pesan": "Impor gagal: " + err.Error()})
				return
			}
			a.imporK = k
			adaSandi := k.SandiPengawas != "" || k.SandiKeluar != "" || k.SandiDarurat != ""
			k = tanpaRahasia(k)
			log.Printf("pengaturan diimpor dari %s (belum disimpan)", path)
			balas(map[string]any{
				"ok": true, "konfig": k, "ada_sandi": adaSandi, "berkas": filepath.Base(path),
				"dibuat": meta.Dibuat, "komputer": meta.Komputer, "versi_aplikasi": meta.VersiAplikasi,
			})
		})
	})
}

// ---- bantuan pengaturan & beranda --------------------------------------------------

// tanpaRahasia salinan pengaturan untuk halaman: hash sandi & kode keluar
// server tidak pernah dikirim ke JavaScript.
func tanpaRahasia(k *konfig.Konfig) *konfig.Konfig {
	s := k.Salin()
	s.SandiPengawas, s.SandiKeluar, s.SandiDarurat, s.Segel = "", "", "", ""
	s.KodeKeluarServer = nil
	return s
}

func hostKode(m map[string]string) []string {
	h := make([]string, 0, len(m))
	for k := range m {
		h = append(h, k)
	}
	slices.Sort(h)
	return h
}

// alamatLogo alamat logo di server lokal (berubah bila logo diganti).
func alamatLogo(logo string) string {
	if logo == "" {
		return ""
	}
	h := fnv.New32a()
	h.Write([]byte(logo))
	return "/logo?v=" + strconv.FormatUint(uint64(h.Sum32()), 36)
}

func (a *Aplikasi) layaniLogo(w http.ResponseWriter, r *http.Request) {
	p := a.logo.Load()
	if p == nil || *p == "" {
		http.NotFound(w, r)
		return
	}
	jenis, isi, _ := strings.Cut(strings.TrimPrefix(*p, "data:"), ";base64,")
	data, err := base64.StdEncoding.DecodeString(isi)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", jenis)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

// layaniGaya CSS tema kustom. Parameter u/a/g (warna utama, aksen, gelap)
// untuk pratinjau di pengaturan sebelum disimpan.
func (a *Aplikasi) layaniGaya(w http.ResponseWriter, r *http.Request) {
	css := ""
	if p := a.gaya.Load(); p != nil {
		css = *p
	}
	if q := r.URL.Query(); q.Has("u") {
		css = aset.CSSKustom(q.Get("u"), q.Get("a"), q.Get("g") == "1")
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, css)
}

// terapkanBeranda memperbarui logo, gaya tema kustom & daftar pantau
// aplikasi terlarang.
func (a *Aplikasi) terapkanBeranda(k *konfig.Konfig) {
	logo := k.Logo
	a.logo.Store(&logo)
	gaya := aset.CSSKustom(k.WarnaUtama, k.WarnaAksen, k.LatarGelap)
	a.gaya.Store(&gaya)
	if k.ModePengembang {
		a.pantau.Store(nil)
		return
	}
	d := k.DaftarTerlarang()
	a.pantau.Store(&d)
}

// pantauBeranda memberi tahu siswa bila aplikasi terlarang (RustDesk,
// AnyDesk, Telegram, ...) dibuka sebelum ujian dimulai.
func (a *Aplikasi) pantauBeranda() {
	for range time.Tick(3 * time.Second) {
		d := a.pantau.Load()
		if d == nil {
			continue
		}
		nama := namaProses(sistem.CariTerlarang(*d))
		a.j.Kirim(func() {
			if a.modeUjian || a.pantau.Load() == nil {
				return
			}
			kunci := strings.Join(nama, ",")
			if kunci == a.terlarangLapor {
				return
			}
			baru := slices.ContainsFunc(nama, func(n string) bool { return !slices.Contains(strings.Split(a.terlarangLapor, ","), n) })
			a.terlarangLapor = kunci
			if baru {
				log.Printf("aplikasi terlarang terdeteksi di beranda: %s", kunci)
				a.kirim(map[string]any{"jenis": "terlarang", "nama": nama, "tutup": a.k.TutupAplikasiTerlarang})
			}
		})
	}
}

// namaProses nama unik (tanpa .exe) dari daftar proses.
func namaProses(daftar []sistem.Proses) []string {
	var nama []string
	for _, p := range daftar {
		n := strings.TrimSuffix(p.Nama, ".exe")
		if !slices.Contains(nama, n) {
			nama = append(nama, n)
		}
	}
	return nama
}
