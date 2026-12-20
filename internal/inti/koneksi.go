package inti

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/codeteam22/exambro-pc/internal/konfig"
)

// klienServer menghubungi server ujian dengan User-Agent aplikasi dan,
// bila diizinkan pengawas, menerima sertifikat HTTPS buatan sendiri.
type klienServer struct {
	ua      string
	abaikan bool
}

func (a *Aplikasi) klien() klienServer {
	return klienServer{ua: uaTambahan(a.k.UserAgentTambahan), abaikan: a.k.AbaikanSertifikat}
}

func (k klienServer) http(batas time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if k.abaikan {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // atas izin pengawas (server LAN self-signed)
	}
	return &http.Client{Timeout: batas, Transport: tr}
}

func (k klienServer) get(u string, batas time.Duration) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 "+k.ua)
	return k.http(batas).Do(req)
}

// tanpaSkema: alamat diketik tanpa http:// atau https://.
func tanpaSkema(raw string) bool {
	raw = strings.TrimSpace(raw)
	return raw != "" && !strings.Contains(raw, "://")
}

// tentukanURL melengkapi alamat tanpa skema: HTTPS bila server menjawab
// lewat HTTPS, selain itu HTTP. Alamat yang sudah berskema tidak diubah.
func (k klienServer) tentukanURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !tanpaSkema(raw) {
		return konfig.NormalisasiURL(raw)
	}
	https := konfig.NormalisasiURL("https://" + raw)
	if https == "" {
		return ""
	}
	if res, err := k.get(https, 4*time.Second); err == nil {
		res.Body.Close()
		return https
	} else {
		// Sertifikat buatan sendiri tetap berarti server berbicara HTTPS.
		var ce *tls.CertificateVerificationError
		if errors.As(err, &ce) {
			return https
		}
	}
	return konfig.NormalisasiURL("http://" + raw)
}

// cek menguji koneksi ke u (sudah lengkap dengan skema).
func (k klienServer) cek(u string) (bool, string) {
	if u == "" {
		return false, "Alamat tidak sah"
	}
	lewat := "HTTP"
	if strings.HasPrefix(u, "https://") {
		lewat = "HTTPS"
	}
	t := time.Now()
	res, err := k.get(u, 7*time.Second)
	if err != nil {
		var ce *tls.CertificateVerificationError
		var dnsErr *net.DNSError
		switch {
		case errors.As(err, &ce):
			return false, "Sertifikat HTTPS server tidak dipercaya. Bila server memakai sertifikat buatan sendiri, aktifkan \"Terima sertifikat buatan sendiri\" di Pengaturan pengawas."
		case errors.As(err, &dnsErr):
			return false, "Alamat server tidak ditemukan. Periksa ejaan alamat."
		case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Timeout"):
			return false, "Server tidak merespons (waktu habis)"
		case strings.Contains(err.Error(), "server gave HTTP response to HTTPS client"):
			return false, "Server tidak mendukung HTTPS. Ganti awalan alamat menjadi http://"
		}
		return false, "Tidak dapat terhubung ke server"
	}
	res.Body.Close()
	ms := time.Since(t).Milliseconds()
	if res.StatusCode >= 500 {
		return false, fmt.Sprintf("Server bermasalah (HTTP %d)", res.StatusCode)
	}
	return true, fmt.Sprintf("Terhubung lewat %s (%d ms)", lewat, ms)
}

func (a *Aplikasi) tesKoneksi(raw string) {
	kl := a.klien()
	go func() {
		ok, pesan := kl.cek(kl.tentukanURL(raw))
		a.j.Kirim(func() {
			if !a.modeUjian {
				a.kirim(map[string]any{"jenis": "koneksi", "url": raw, "ok": ok, "pesan": pesan})
			}
		})
	}()
}

// ---- server lamtim CBT ---------------------------------------------------------------

// infoLamtim hasil deteksi server ujian lamtim CBT lewat /api/app-mode/check
// (dijawab sama oleh engine Laravel maupun Go).
type infoLamtim struct {
	URLUjian     string `json:"url_ujian"`
	NamaAplikasi string `json:"nama_aplikasi"`
	NamaSekolah  string `json:"nama_sekolah"`
	NamaUjian    string `json:"nama_ujian"`
	Pengumuman   string `json:"pengumuman"`
	Logo         string `json:"logo"` // data URI, "" bila tidak ada
	BateraiMin   *int   `json:"baterai_min"`
	Warna        string `json:"warna"`    // warna tema APK (#RRGGBB) → warna utama tema kustom
	Proteksi     bool   `json:"proteksi"` // "Proteksi Exambro" aktif di server
	Diterima     bool   `json:"diterima"` // User-Agent aplikasi ini diterima server
	KodeKeluar   bool   `json:"kode_keluar"`
	// Perangkat: izin perangkat & suara yang diatur admin (nil = server
	// tidak mengatur, pengawas mengatur manual).
	Perangkat *konfig.PerangkatServer `json:"perangkat,omitempty"`
	kodeHash  string
	perangkat *konfig.PerangkatServer // selalu ada (Atur=false bila tidak diatur)
}

var polaLogoLamtim = regexp.MustCompile(`^logo-[a-f0-9]{12}\.(png|jpe?g|webp)$`)

// alamatLogoLamtim: server mengirim nama berkas ("logo-xxx.png") atau alamat
// lengkap/relatif ("/api/app-mode/apk-aset/logo-xxx.png", lewat /go-api, dst.).
// Hanya berkas logo di host server yang sama yang diunduh.
func alamatLogoLamtim(dasar, logo string) string {
	logo = strings.TrimSpace(logo)
	if logo == "" {
		return ""
	}
	if !strings.Contains(logo, "/") {
		logo = "/api/app-mode/apk-aset/" + logo
	}
	b, err1 := url.Parse(dasar)
	l, err2 := url.Parse(logo)
	if err1 != nil || err2 != nil {
		return ""
	}
	u := b.ResolveReference(l)
	if u.Host != b.Host || !polaLogoLamtim.MatchString(path.Base(u.Path)) {
		return ""
	}
	return u.String()
}

// dasarURL skema://host[:port] dari u.
func dasarURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return ""
	}
	return p.Scheme + "://" + p.Host
}

// deteksiLamtim mengembalikan nil bila u bukan server lamtim CBT (atau tidak
// terjangkau). Logo hanya diunduh bila denganLogo (tombol Cek di Pengaturan).
func (k klienServer) deteksiLamtim(u string, denganLogo bool) *infoLamtim {
	dasar := dasarURL(u)
	if dasar == "" {
		return nil
	}
	res, err := k.get(dasar+"/api/app-mode/check", 6*time.Second)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	var r struct {
		Success        bool   `json:"success"`
		CbtExamPath    string `json:"cbt_exam_path"`
		NamaSekolah    string `json:"nama_sekolah"`
		ExambroEnabled bool   `json:"exambro_enabled"`
		CanAccess      bool   `json:"can_access"`
		Apk            *struct {
			KodeKeluarHash *string `json:"kode_keluar_hash"`
			Setelan        *struct {
				NamaAplikasi string `json:"nama_aplikasi"`
				NamaSekolah  string `json:"nama_sekolah"`
				NamaUjian    string `json:"nama_ujian"`
				Pengumuman   string `json:"pengumuman"`
				Logo         string `json:"logo"`
				BateraiMin   *int   `json:"baterai_min"`
				Warna        string `json:"warna"`
				konfig.PerangkatServer
			} `json:"setelan"`
		} `json:"apk"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 512<<10)).Decode(&r) != nil || !r.Success || r.CbtExamPath == "" || r.Apk == nil {
		return nil
	}
	info := &infoLamtim{NamaSekolah: strings.TrimSpace(r.NamaSekolah), Proteksi: r.ExambroEnabled, Diterima: r.CanAccess}
	// Alamat ujian: domain saja → halaman login CBT (/cbtexam atau sesuai server).
	if p, err := url.Parse(u); err == nil && (p.Path == "" || p.Path == "/") {
		info.URLUjian = dasar + "/" + strings.Trim(r.CbtExamPath, "/")
	} else {
		info.URLUjian = u
	}
	if h := r.Apk.KodeKeluarHash; h != nil && konfig.HashBcryptSah(*h) {
		info.kodeHash, info.KodeKeluar = *h, true
	}
	info.perangkat = &konfig.PerangkatServer{}
	if s := r.Apk.Setelan; s != nil {
		p := s.PerangkatServer
		info.perangkat = &p
		if p.Atur {
			info.Perangkat = &p
		}
		info.NamaAplikasi = strings.TrimSpace(s.NamaAplikasi)
		if v := strings.TrimSpace(s.NamaSekolah); v != "" {
			info.NamaSekolah = v
		}
		info.NamaUjian = strings.TrimSpace(s.NamaUjian)
		info.Pengumuman = strings.TrimSpace(s.Pengumuman)
		info.BateraiMin = s.BateraiMin
		if w := strings.TrimSpace(s.Warna); konfig.WarnaSah(w) {
			info.Warna = strings.ToUpper(w)
		}
		if u := alamatLogoLamtim(dasar, s.Logo); u != "" && denganLogo {
			info.Logo = k.unduhLogo(u)
		}
	}
	return info
}

// unduhLogo mengunduh gambar (maks. 2 MB) menjadi data URI; halaman pengaturan
// lalu mengecilkannya ke 256 piksel.
func (k klienServer) unduhLogo(u string) string {
	res, err := k.get(u, 8*time.Second)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 2<<20+1))
	if err != nil || len(data) == 0 || len(data) > 2<<20 {
		return ""
	}
	jenis := http.DetectContentType(data)
	switch {
	case strings.HasPrefix(jenis, "image/png"), strings.HasPrefix(jenis, "image/jpeg"), strings.HasPrefix(jenis, "image/webp"):
		jenis = strings.SplitN(jenis, ";", 2)[0]
	default:
		return ""
	}
	return "data:" + jenis + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// cekServerAtur: tombol "Cek" di Pengaturan → Server ujian.
func (a *Aplikasi) cekServerAtur(raw string, id int) {
	kl := a.klien()
	go func() {
		u := kl.tentukanURL(raw)
		ok, pesan := kl.cek(u)
		var info *infoLamtim
		if ok {
			info = kl.deteksiLamtim(u, true)
		}
		a.j.Kirim(func() {
			if a.modeUjian {
				return
			}
			if info != nil {
				a.kodeTertunda[konfig.HostDari(info.URLUjian)] = info.kodeHash
				a.perangkatTertunda[konfig.HostDari(info.URLUjian)] = info.perangkat
			}
			a.kirim(map[string]any{"jenis": "cek_server", "id": id, "url": u, "ok": ok, "pesan": pesan, "lamtim": info})
		})
	}()
}

// terapkanInfoServer menyimpan kode keluar & izin perangkat terbaru dari
// server CBT Ujian Online host (admin bisa menggantinya kapan saja). Dipanggil
// saat pemeriksaan perangkat dan sebelum ujian dimulai. info nil (server tidak
// terjangkau / bukan CBT Ujian Online) = pakai simpanan.
func (a *Aplikasi) terapkanInfoServer(host string, info *infoLamtim) {
	if info == nil || host == "" || a.modeUjian {
		return
	}
	baru := a.k.Salin()
	berubah := baru.TerapkanPerangkat(host, info.perangkat)
	if baru.KodeServer(host) != info.kodeHash {
		if baru.KodeKeluarServer == nil {
			baru.KodeKeluarServer = map[string]string{}
		}
		if info.kodeHash == "" {
			delete(baru.KodeKeluarServer, host)
		} else {
			baru.KodeKeluarServer[host] = info.kodeHash
		}
		berubah = true
	}
	if !berubah {
		return
	}
	if err := konfig.Simpan(baru); err != nil {
		log.Printf("simpan setelan dari server %s: %v", host, err)
		return
	}
	lama := a.k
	a.k = baru
	if baru.IzinkanMikrofon != lama.IzinkanMikrofon {
		a.j.AturMikrofon(baru.IzinkanMikrofon)
	}
	log.Printf("setelan dari server %s diperbarui (kode keluar=%v, perangkat diatur server=%v)", host, info.kodeHash != "", baru.PerangkatDariServer == host)
}
