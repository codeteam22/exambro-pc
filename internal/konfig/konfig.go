// Package konfig memuat, memvalidasi, dan menyimpan config.json yang
// diletakkan di samping file aplikasi. File disegel dengan HMAC: bila diubah
// di luar aplikasi (misal siswa mengedit dengan Notepad) segel tidak cocok,
// file disingkirkan menjadi config.json.rusak dan aplikasi kembali ke
// pengaturan bawaan yang mewajibkan pengawas mengatur sandi lagi.
package konfig

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/codeteam22/exambro-pc/internal/versi"
	"golang.org/x/crypto/bcrypt"
)

// Server adalah satu alamat ujian yang bisa dipilih siswa di beranda.
type Server struct {
	Nama string `json:"nama"`
	URL  string `json:"url"`
}

// Konfig adalah isi config.json.
type Konfig struct {
	NamaAplikasi string `json:"nama_aplikasi"`
	NamaSekolah  string `json:"nama_sekolah"`
	// NamaUjian misal "PAS Ganjil 2026/2027" — tampil di bawah nama sekolah.
	NamaUjian string `json:"nama_ujian"`
	// Logo sekolah: data URI gambar PNG (dikecilkan halaman pengaturan).
	Logo string `json:"logo"`
	// Pengumuman dari pengawas, tampil di beranda.
	Pengumuman string `json:"pengumuman"`
	// Tema tampilan beranda, pengaturan, dan bilah ujian (lihat DaftarTema).
	Tema string `json:"tema"`
	// Tema "kustom": warna utama (kepala & tombol), warna aksen (#RRGGBB),
	// dan latar gelap/terang.
	WarnaUtama string `json:"warna_utama"`
	WarnaAksen string `json:"warna_aksen"`
	LatarGelap bool   `json:"latar_gelap"`
	// Pola di kepala layar (lihat DaftarPola), berlaku untuk semua tema.
	Pola string `json:"pola"`
	// BateraiMin: ujian tidak bisa dimulai bila baterai di bawah persen ini
	// dan tidak sedang diisi. 0 = hanya peringatan.
	BateraiMin int      `json:"baterai_min"`
	Server     []Server `json:"server"`
	// KunciServer: siswa hanya boleh memilih server dari daftar, tidak boleh
	// mengetik alamat sendiri.
	KunciServer bool `json:"kunci_server"`
	// DomainTambahan: domain lain yang boleh dibuka selama ujian (misal
	// "*.google.com" untuk Google Form). Host server otomatis diizinkan.
	DomainTambahan []string `json:"domain_tambahan"`

	// SandiPengawas: hash PBKDF2 untuk membuka menu Pengaturan.
	SandiPengawas string `json:"sandi_pengawas"`
	// SandiKeluar: hash PBKDF2 sandi keluar ujian & membuka layar terkunci,
	// dipakai bila server ujian bukan lamtim CBT (atau lamtim tanpa kode
	// keluar). Kosong = memakai sandi pengawas.
	SandiKeluar string `json:"sandi_keluar"`
	// SandiDarurat: hash PBKDF2 sandi cadangan yang selalu bisa dipakai keluar
	// & membuka kunci. Kosong = sandi bawaan SandiDaruratBawaan.
	SandiDarurat string `json:"sandi_darurat"`
	// KodeKeluarServer: host server lamtim CBT → hash bcrypt kode keluar yang
	// diatur admin (Aplikasi Android). Diperbarui tiap ujian dimulai.
	KodeKeluarServer map[string]string `json:"kode_keluar_server,omitempty"`

	// IzinkanKeluarDariWeb: halaman ujian boleh menutup aplikasi tanpa sandi
	// lewat ExamBro.keluar() (misal setelah siswa menekan "Selesai").
	IzinkanKeluarDariWeb bool `json:"izinkan_keluar_dari_web"`
	// MaksPelanggaran: setelah sekian pelanggaran layar dikunci dan butuh
	// sandi pengawas. 0 = tidak pernah dikunci (pelanggaran hanya dicatat).
	MaksPelanggaran int `json:"maks_pelanggaran"`

	TolakMesinVirtual      bool     `json:"tolak_mesin_virtual"`
	TolakMultiMonitor      bool     `json:"tolak_multi_monitor"`
	TolakRemoteDesktop     bool     `json:"tolak_remote_desktop"`
	TutupAplikasiTerlarang bool     `json:"tutup_aplikasi_terlarang"`
	AplikasiTerlarang      []string `json:"aplikasi_terlarang"`
	BlokirSalinTempel      bool     `json:"blokir_salin_tempel"`
	// IzinkanKamera: web ujian boleh memakai kamera.
	IzinkanKamera bool `json:"izinkan_kamera"`
	// IzinkanMikrofon: web ujian boleh memakai mikrofon (soal lisan).
	IzinkanMikrofon bool `json:"izinkan_mikrofon"`
	// IzinkanSuara: halaman ujian boleh bersuara (mati = dibisukan).
	IzinkanSuara bool `json:"izinkan_suara"`
	// IzinkanBluetooth: mati = ujian ditolak bila Bluetooth menyala dan
	// menyalakannya saat ujian dicatat sebagai pelanggaran.
	IzinkanBluetooth bool `json:"izinkan_bluetooth"`
	// ModeWiFi (lihat DaftarModeWiFi): bebas, kabel (WiFi ditolak), atau ssid
	// (hanya nama WiFi di WiFiDiizinkan; kabel LAN tetap boleh).
	ModeWiFi      string   `json:"mode_wifi"`
	WiFiDiizinkan []string `json:"wifi_diizinkan"`
	// SuaraKeluar: bunyi saat aplikasi ditutup, VolumeKeluar 1–100.
	SuaraKeluar  bool `json:"suara_keluar"`
	VolumeKeluar int  `json:"volume_keluar"`
	// WajibWebcam: pengawasan webcam — perangkat wajib punya webcam yang
	// berfungsi, pratinjau kamera tampil selama ujian, dan kamera yang
	// dicabut/diblokir dicatat sebagai pelanggaran. Mengaktifkan IzinkanKamera.
	WajibWebcam bool `json:"wajib_webcam"`
	// IzinkanScreenshot: PrintScreen & alat tangkap layar (Snipping Tool,
	// Lightshot, ...) boleh dipakai selama ujian dan tidak ditutup paksa.
	IzinkanScreenshot bool `json:"izinkan_screenshot"`
	// AbaikanSertifikat: terima sertifikat HTTPS buatan sendiri (self-signed),
	// misal server CBT di jaringan lokal sekolah.
	AbaikanSertifikat bool `json:"abaikan_sertifikat"`
	IzinkanZoom       bool `json:"izinkan_zoom"`

	// UserAgentTambahan ditempel di belakang User-Agent bawaan supaya server
	// ujian bisa mengenali aplikasi ini (misal mewajibkan exambro).
	UserAgentTambahan string `json:"user_agent_tambahan"`

	PeriksaPembaruan bool `json:"periksa_pembaruan"`
	// RepoGitHub menimpa repo bawaan hasil build (format "pemilik/repo").
	RepoGitHub string `json:"repo_github"`

	// MintaAdmin: aplikasi meminta hak Administrator (UAC) saat dibuka agar
	// Task Manager, kunci layar, dll. di layar Ctrl+Alt+Del bisa dimatikan.
	MintaAdmin bool `json:"minta_admin"`

	// ModePengembang: DevTools aktif & penguncian sistem dimatikan. Hanya
	// untuk uji coba, JANGAN dipakai saat ujian.
	ModePengembang bool `json:"mode_pengembang"`

	Segel string `json:"segel"`
}

// DaftarTema tema tampilan yang tersedia; TemaBawaan dipakai bila kosong
// atau tidak dikenal.
var DaftarTema = []string{"dinas", "zamrud", "marun", "kustom"}

const TemaBawaan = "dinas"

// DaftarModeWiFi izin WiFi; yang pertama bawaan.
var DaftarModeWiFi = []string{"bebas", "kabel", "ssid"}

// DaftarPola pola kepala layar; PolaBawaan dipakai bila kosong/tidak dikenal.
var DaftarPola = []string{"guilloche", "kawung", "parang", "titik", "garis", "tanpa"}

const (
	PolaBawaan       = "guilloche"
	WarnaUtamaBawaan = "#1E4D8C"
	WarnaAksenBawaan = "#D4A017"
)

var polaWarna = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// WarnaSah melaporkan apakah w berbentuk #RRGGBB.
func WarnaSah(w string) bool { return polaWarna.MatchString(w) }

// Status hasil memuat konfigurasi.
type Status string

const (
	StatusOK      Status = "ok"
	StatusBaru    Status = "baru"    // file belum ada, dibuat dengan nilai bawaan
	StatusDireset Status = "direset" // file rusak / diubah di luar aplikasi
)

// AplikasiTerlarangBawaan: aplikasi remote, perekam/penangkap layar, chat,
// pengelola proses, dan overlay AI yang ditutup paksa selama ujian.
var AplikasiTerlarangBawaan = []string{
	// remote desktop
	"anydesk", "teamviewer", "rustdesk", "ultraviewer", "ultraviewer_desktop",
	"aa_v3", "supremo", "parsec", "remoting_host", "vncviewer", "winvnc",
	"tvnviewer", "mstsc", "remmina", "vinagre", "x11vnc",
	// perekam & penangkap layar
	"obs", "obs32", "obs64", "bdcam", "camtasia", "camrec", "sharex", "lightshot",
	"greenshot", "snippingtool", "screenclippinghost", "screenrec", "apowerrec",
	"flameshot", "simplescreenrecorder", "kazam", "vokoscreen", "spectacle",
	// chat & rapat
	"discord", "zoom", "teams", "ms-teams", "whatsapp", "telegram",
	"telegram-desktop", "skype", "line",
	// pengelola proses
	"taskmgr", "processhacker", "procexp", "procexp64", "systeminformer",
	// asisten AI / overlay
	"chatgpt", "cluely",
}

// AlatScreenshot alat tangkap layar yang dibebaskan dari daftar aplikasi
// terlarang bila IzinkanScreenshot aktif (perekam video tetap dilarang).
var AlatScreenshot = []string{
	"snippingtool", "screenclippinghost", "screensketch", "lightshot",
	"greenshot", "sharex", "flameshot", "spectacle",
}

// DaftarTerlarang aplikasi terlarang yang berlaku (alat screenshot
// dikecualikan bila screenshot diizinkan).
func (k *Konfig) DaftarTerlarang() []string {
	if !k.IzinkanScreenshot {
		return k.AplikasiTerlarang
	}
	var hasil []string
	for _, a := range k.AplikasiTerlarang {
		if !slices.Contains(AlatScreenshot, strings.TrimSuffix(strings.ToLower(strings.TrimSpace(a)), ".exe")) {
			hasil = append(hasil, a)
		}
	}
	return hasil
}

// Bawaan mengembalikan konfigurasi awal.
func Bawaan() *Konfig {
	return &Konfig{
		NamaAplikasi:           "Ujian Online",
		Tema:                   TemaBawaan,
		Pola:                   PolaBawaan,
		WarnaUtama:             WarnaUtamaBawaan,
		WarnaAksen:             WarnaAksenBawaan,
		Server:                 []Server{},
		DomainTambahan:         []string{},
		IzinkanKeluarDariWeb:   true,
		MaksPelanggaran:        3,
		TolakMesinVirtual:      true,
		TolakMultiMonitor:      true,
		TolakRemoteDesktop:     true,
		TutupAplikasiTerlarang: true,
		AplikasiTerlarang:      append([]string(nil), AplikasiTerlarangBawaan...),
		IzinkanZoom:            true,
		IzinkanSuara:           true,
		IzinkanBluetooth:       true,
		ModeWiFi:               "bebas",
		WiFiDiizinkan:          []string{},
		SuaraKeluar:            true,
		VolumeKeluar:           70,
		// "exambro" ada di daftar User-Agent bawaan Proteksi Exambro lamtim CBT.
		UserAgentTambahan: "UjianOnlinePC exambro",
		PeriksaPembaruan:  true,
	}
}

var mu sync.Mutex

// Lokasi path config.json: di samping file aplikasi.
func Lokasi() string {
	exe, err := os.Executable()
	if err == nil {
		if nyata, err := filepath.EvalSymlinks(exe); err == nil {
			exe = nyata
		}
		return filepath.Join(filepath.Dir(exe), "config.json")
	}
	return "config.json"
}

// Muat membaca config.json. Tidak pernah mengembalikan Konfig nil.
func Muat() (*Konfig, Status, error) {
	mu.Lock()
	defer mu.Unlock()
	path := Lokasi()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		k := Bawaan()
		return k, StatusBaru, simpanTanpaKunci(path, k)
	}
	if err != nil {
		return Bawaan(), StatusDireset, err
	}
	k := Bawaan()
	if err := json.Unmarshal(data, k); err != nil || !segelDataCocok(data) {
		_ = os.Rename(path, path+".rusak")
		k = Bawaan()
		return k, StatusDireset, simpanTanpaKunci(path, k)
	}
	k.rapikan()
	return k, StatusOK, nil
}

// Simpan menulis config.json dengan segel baru.
func Simpan(k *Konfig) error {
	mu.Lock()
	defer mu.Unlock()
	return simpanTanpaKunci(Lokasi(), k)
}

func simpanTanpaKunci(path string, k *Konfig) error {
	k.rapikan()
	k.Segel = hitungSegel(k)
	data, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("tidak dapat menulis %s: %w", path, err)
	}
	return os.Rename(tmp, path)
}

// hitungSegel menghitung HMAC atas bentuk kanonik JSON (objek dengan kunci
// terurut, tanpa "segel"). Kanonik dari isi file — bukan dari struct — supaya
// field baru di versi aplikasi berikutnya TIDAK membatalkan segel config.json
// lama setelah pembaruan.
func hitungSegel(k *Konfig) string {
	salinan := *k
	salinan.Segel = ""
	data, _ := json.Marshal(&salinan)
	s, _ := segelDari(data)
	return s
}

func segelDari(data []byte) (string, error) {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return "", err
	}
	delete(m, "segel")
	kanonik, err := json.Marshal(m) // map → kunci terurut
	if err != nil {
		return "", err
	}
	h := hmac.New(sha256.New, []byte(versi.KunciSegel))
	h.Write(kanonik)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func segelDataCocok(data []byte) bool {
	var isi struct {
		Segel string `json:"segel"`
	}
	if json.Unmarshal(data, &isi) != nil || isi.Segel == "" {
		return false
	}
	s, err := segelDari(data)
	return err == nil && hmac.Equal([]byte(isi.Segel), []byte(s))
}

func (k *Konfig) rapikan() {
	if strings.TrimSpace(k.NamaAplikasi) == "" {
		k.NamaAplikasi = "Ujian Online"
	}
	if k.Server == nil {
		k.Server = []Server{}
	}
	if k.DomainTambahan == nil {
		k.DomainTambahan = []string{}
	}
	if k.AplikasiTerlarang == nil {
		k.AplikasiTerlarang = []string{}
	}
	if k.MaksPelanggaran < 0 {
		k.MaksPelanggaran = 0
	}
	if k.WajibWebcam {
		k.IzinkanKamera = true
	}
	k.BateraiMin = max(0, min(90, k.BateraiMin))
	if !slices.Contains(DaftarModeWiFi, k.ModeWiFi) {
		k.ModeWiFi = DaftarModeWiFi[0]
	}
	var ssid []string
	for _, s := range k.WiFiDiizinkan {
		if s = strings.TrimSpace(s); s != "" && len(s) <= 32 && !slices.Contains(ssid, s) && len(ssid) < 20 {
			ssid = append(ssid, s)
		}
	}
	k.WiFiDiizinkan = ssid
	if k.WiFiDiizinkan == nil {
		k.WiFiDiizinkan = []string{}
	}
	k.VolumeKeluar = max(1, min(100, k.VolumeKeluar))
	if !slices.Contains(DaftarTema, k.Tema) {
		k.Tema = TemaBawaan
	}
	if !slices.Contains(DaftarPola, k.Pola) {
		k.Pola = PolaBawaan
	}
	if !polaWarna.MatchString(k.WarnaUtama) {
		k.WarnaUtama = WarnaUtamaBawaan
	}
	if !polaWarna.MatchString(k.WarnaAksen) {
		k.WarnaAksen = WarnaAksenBawaan
	}
	if !LogoSah(k.Logo) {
		k.Logo = ""
	}
	for h, v := range k.KodeKeluarServer {
		if !polaBcrypt.MatchString(v) {
			delete(k.KodeKeluarServer, h)
		}
	}
	bersih := k.Server[:0]
	for _, s := range k.Server {
		s.Nama = strings.TrimSpace(s.Nama)
		s.URL = NormalisasiURL(s.URL)
		if s.URL == "" {
			continue
		}
		if s.Nama == "" {
			s.Nama = HostDari(s.URL)
		}
		bersih = append(bersih, s)
	}
	k.Server = bersih
}

// NormalisasiURL menambahkan skema http:// bila belum ada dan menolak skema
// selain http/https. Mengembalikan "" bila tidak sah.
func NormalisasiURL(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ""
	}
	return u.String()
}

// HostDari mengambil nama host (huruf kecil) dari URL.
func HostDari(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// HostDiizinkan: host server, subdomainnya, domain tambahan, dan host
// tambahan (misal alamat yang diketik siswa) boleh dibuka.
func (k *Konfig) HostDiizinkan(host string, tambahan ...string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" {
		return false
	}
	for _, s := range k.Server {
		if cocokHost(host, HostDari(s.URL)) {
			return true
		}
	}
	for _, d := range k.DomainTambahan {
		if cocokHost(host, strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "*.")) {
			return true
		}
	}
	for _, t := range tambahan {
		if cocokHost(host, t) {
			return true
		}
	}
	return false
}

func cocokHost(host, pola string) bool {
	if pola == "" {
		return false
	}
	return host == pola || strings.HasSuffix(host, "."+pola)
}

// ---- sandi -----------------------------------------------------------------

const iterasiSandi = 120_000

// SandiDaruratBawaan berlaku selama pengawas belum mengganti sandi darurat.
const SandiDaruratBawaan = "lamtim"

// BuatHash membuat hash PBKDF2 sandi (minimal 6 karakter).
func BuatHash(sandi, nama string) (string, error) {
	if len([]rune(sandi)) < 6 {
		return "", fmt.Errorf("%s minimal 6 karakter", nama)
	}
	garam := make([]byte, 16)
	if _, err := rand.Read(garam); err != nil {
		return "", err
	}
	h, err := pbkdf2.Key(sha256.New, sandi, garam, iterasiSandi, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterasiSandi,
		base64.RawStdEncoding.EncodeToString(garam), base64.RawStdEncoding.EncodeToString(h)), nil
}

// AturSandi menyimpan hash sandi pengawas baru (minimal 6 karakter).
func (k *Konfig) AturSandi(sandi string) error {
	h, err := BuatHash(sandi, "sandi pengawas")
	if err == nil {
		k.SandiPengawas = h
	}
	return err
}

// SandiDiatur: pengawas sudah membuat sandi.
func (k *Konfig) SandiDiatur() bool { return k.SandiPengawas != "" }

// CekSandi membandingkan sandi dengan hash sandi pengawas.
func (k *Konfig) CekSandi(sandi string) bool { return CocokHash(k.SandiPengawas, sandi) }

// DaruratBawaan: sandi darurat belum diganti dari "lamtim".
func (k *Konfig) DaruratBawaan() bool { return k.SandiDarurat == "" }

// CekDarurat membandingkan sandi dengan sandi darurat.
func (k *Konfig) CekDarurat(sandi string) bool {
	if k.SandiDarurat == "" {
		return subtle.ConstantTimeCompare([]byte(sandi), []byte(SandiDaruratBawaan)) == 1
	}
	return CocokHash(k.SandiDarurat, sandi)
}

// SumberKeluar menjelaskan sandi yang dipakai untuk keluar ujian di server
// dengan kodeServer (hash bcrypt dari lamtim CBT, "" = tidak ada).
func (k *Konfig) SumberKeluar(kodeServer string) string {
	switch {
	case kodeServer != "":
		return "server"
	case k.SandiKeluar != "":
		return "lokal"
	default:
		return "pengawas"
	}
}

// CekKeluar: sandi untuk keluar ujian & membuka layar terkunci. Kode keluar
// server lamtim CBT bila ada; selain itu sandi keluar exambro (atau sandi
// pengawas bila belum dibuat). Sandi darurat selalu diterima.
func (k *Konfig) CekKeluar(sandi, kodeServer string) bool {
	sandi = strings.TrimSpace(sandi)
	if sandi == "" {
		return false
	}
	var cocok bool
	switch k.SumberKeluar(kodeServer) {
	case "server":
		cocok = bcrypt.CompareHashAndPassword([]byte(kodeServer), []byte(sandi)) == nil
	case "lokal":
		cocok = CocokHash(k.SandiKeluar, sandi)
	default:
		cocok = k.CekSandi(sandi)
	}
	return cocok || k.CekDarurat(sandi)
}

// KodeServer hash kode keluar lamtim untuk host server ujian ("" = tidak ada).
func (k *Konfig) KodeServer(host string) string {
	return k.KodeKeluarServer[strings.ToLower(host)]
}

// CocokHash membandingkan sandi dengan hash PBKDF2 (waktu konstan).
func CocokHash(hash, sandi string) bool {
	bagian := strings.Split(hash, "$")
	if len(bagian) != 4 || bagian[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(bagian[1])
	if err != nil || iter < 1000 {
		return false
	}
	garam, err1 := base64.RawStdEncoding.DecodeString(bagian[2])
	simpan, err2 := base64.RawStdEncoding.DecodeString(bagian[3])
	if err1 != nil || err2 != nil {
		return false
	}
	h, err := pbkdf2.Key(sha256.New, sandi, garam, iter, len(simpan))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(h, simpan) == 1
}

// Salin membuat salinan dalam (deep copy) agar aman dipakai lintas goroutine.
func (k *Konfig) Salin() *Konfig {
	b := *k
	b.Server = append([]Server(nil), k.Server...)
	b.DomainTambahan = append([]string(nil), k.DomainTambahan...)
	b.AplikasiTerlarang = append([]string(nil), k.AplikasiTerlarang...)
	if k.KodeKeluarServer != nil {
		b.KodeKeluarServer = make(map[string]string, len(k.KodeKeluarServer))
		for h, v := range k.KodeKeluarServer {
			b.KodeKeluarServer[h] = v
		}
	}
	return &b
}

// ---- logo & kode server ------------------------------------------------------

// BatasLogo ukuran maksimal data URI logo (halaman mengecilkan ke 256 piksel).
const BatasLogo = 400_000

var (
	polaLogo   = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,[A-Za-z0-9+/]+={0,2}$`)
	polaBcrypt = regexp.MustCompile(`^\$2[aby]\$\d\d\$[./A-Za-z0-9]{53}$`)
)

// LogoSah: kosong, atau data URI gambar PNG/JPEG/WebP yang tidak terlalu besar.
func LogoSah(s string) bool {
	return s == "" || (len(s) <= BatasLogo && polaLogo.MatchString(s))
}

// HashBcryptSah: format hash bcrypt Laravel/PHP ($2y$) maupun Go ($2a$).
func HashBcryptSah(s string) bool { return polaBcrypt.MatchString(s) }
