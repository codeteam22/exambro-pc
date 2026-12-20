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
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/codeteam22/exambro-pc/internal/versi"
)

// Server adalah satu alamat ujian yang bisa dipilih siswa di beranda.
type Server struct {
	Nama string `json:"nama"`
	URL  string `json:"url"`
}

// Konfig adalah isi config.json.
type Konfig struct {
	NamaAplikasi string   `json:"nama_aplikasi"`
	NamaSekolah  string   `json:"nama_sekolah"`
	Server       []Server `json:"server"`
	// KunciServer: siswa hanya boleh memilih server dari daftar, tidak boleh
	// mengetik alamat sendiri.
	KunciServer bool `json:"kunci_server"`
	// DomainTambahan: domain lain yang boleh dibuka selama ujian (misal
	// "*.google.com" untuk Google Form). Host server otomatis diizinkan.
	DomainTambahan []string `json:"domain_tambahan"`

	// SandiPengawas: hash PBKDF2. Dipakai untuk keluar saat ujian, membuka
	// layar terkunci, dan membuka menu Pengaturan.
	SandiPengawas string `json:"sandi_pengawas"`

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
	// IzinkanKamera: web ujian boleh memakai kamera & mikrofon.
	IzinkanKamera bool `json:"izinkan_kamera"`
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
	// URLPembaruan: cermin lokal (misal http://192.168.1.10/exambro) berisi
	// versi.json + file aplikasi, untuk lab tanpa akses GitHub.
	URLPembaruan string `json:"url_pembaruan"`

	// MintaAdmin: aplikasi meminta hak Administrator (UAC) saat dibuka agar
	// Task Manager, kunci layar, dll. di layar Ctrl+Alt+Del bisa dimatikan.
	MintaAdmin bool `json:"minta_admin"`

	// ModePengembang: DevTools aktif & penguncian sistem dimatikan. Hanya
	// untuk uji coba, JANGAN dipakai saat ujian.
	ModePengembang bool `json:"mode_pengembang"`

	Segel string `json:"segel"`
}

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
		UserAgentTambahan:      "UjianOnlinePC",
		PeriksaPembaruan:       true,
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

// AturSandi menyimpan hash sandi baru (minimal 6 karakter).
func (k *Konfig) AturSandi(sandi string) error {
	if len([]rune(sandi)) < 6 {
		return errors.New("sandi pengawas minimal 6 karakter")
	}
	garam := make([]byte, 16)
	if _, err := rand.Read(garam); err != nil {
		return err
	}
	h, err := pbkdf2.Key(sha256.New, sandi, garam, iterasiSandi, 32)
	if err != nil {
		return err
	}
	k.SandiPengawas = fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterasiSandi,
		base64.RawStdEncoding.EncodeToString(garam), base64.RawStdEncoding.EncodeToString(h))
	return nil
}

// SandiDiatur: pengawas sudah membuat sandi.
func (k *Konfig) SandiDiatur() bool { return k.SandiPengawas != "" }

// CekSandi membandingkan sandi dengan hash tersimpan (waktu konstan).
func (k *Konfig) CekSandi(sandi string) bool {
	bagian := strings.Split(k.SandiPengawas, "$")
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
	return &b
}
