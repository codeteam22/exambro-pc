// Package pembaruan memeriksa dan memasang versi baru aplikasi dari rilis
// GitHub publik, atau dari paket offline (zip) untuk lab tanpa internet.
//
// Tiap rilis memuat:
//
//	versi.json      daftar versi + SHA-256 tiap file aplikasi
//	versi.json.sig  tanda tangan ed25519 (base64) atas versi.json (opsional)
//	UjianOnline_windows_amd64.exe, UjianOnline_linux_amd64, ...
//
// versi.json diambil lewat https://github.com/<repo>/releases/latest/download/
// (bukan REST API) sehingga tidak terkena batas 60 permintaan/jam per IP —
// penting untuk lab sekolah yang puluhan PC-nya berbagi satu IP publik.
package pembaruan

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Aset satu file aplikasi untuk satu platform.
type Aset struct {
	Nama   string `json:"nama"`
	SHA256 string `json:"sha256"`
	Ukuran int64  `json:"ukuran"`
}

// Info isi versi.json.
type Info struct {
	Versi   string          `json:"versi"`
	Tag     string          `json:"tag"`
	Minimum string          `json:"minimum"`
	Tanggal string          `json:"tanggal"`
	Catatan string          `json:"catatan"`
	Aset    map[string]Aset `json:"aset"`
}

// Hasil pemeriksaan pembaruan.
type Hasil struct {
	Info  Info
	Ada   bool  // ada versi lebih baru
	Wajib bool  // versi sekarang di bawah versi minimum → harus diperbarui
	Aset  *Aset // file untuk platform ini; nil = rilis belum menyediakan
}

// Pembaru mengatur sumber dan verifikasi pembaruan.
type Pembaru struct {
	Repo          string // "pemilik/repo"
	URLCermin     string // menimpa GitHub (dipakai pengujian)
	VersiSekarang string
	KunciPublik   string // ed25519 base64; kosong = tanda tangan tidak diwajibkan
	Klien         *http.Client
	UserAgent     string
}

// Platform kunci aset untuk mesin ini, misal "windows_amd64".
func Platform() string { return runtime.GOOS + "_" + runtime.GOARCH }

// Aktif: ada sumber pembaruan yang bisa dihubungi.
func (p *Pembaru) Aktif() bool { return p.URLCermin != "" || p.Repo != "" }

func (p *Pembaru) klien() *http.Client {
	if p.Klien != nil {
		return p.Klien
	}
	return &http.Client{Timeout: 0}
}

func (p *Pembaru) urlInfo() string {
	if p.URLCermin != "" {
		return strings.TrimRight(p.URLCermin, "/") + "/versi.json"
	}
	return "https://github.com/" + p.Repo + "/releases/latest/download/versi.json"
}

func (p *Pembaru) urlAset(info Info, nama string) string {
	if p.URLCermin != "" {
		return strings.TrimRight(p.URLCermin, "/") + "/" + nama
	}
	tag := info.Tag
	if tag == "" {
		tag = "v" + strings.TrimPrefix(info.Versi, "v")
	}
	return "https://github.com/" + p.Repo + "/releases/download/" + tag + "/" + nama
}

func (p *Pembaru) ambil(ctx context.Context, u string, batas int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", p.ua())
	req.Header.Set("Cache-Control", "no-cache")
	res, err := p.klien().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", u, res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, batas))
}

func (p *Pembaru) ua() string {
	if p.UserAgent != "" {
		return p.UserAgent
	}
	return "UjianOnlinePC-Pembaru/" + p.VersiSekarang
}

// Periksa mengambil versi.json dan membandingkannya dengan versi sekarang.
func (p *Pembaru) Periksa(ctx context.Context) (*Hasil, error) {
	if !p.Aktif() {
		return nil, errors.New("sumber pembaruan belum diatur")
	}
	data, err := p.ambil(ctx, p.urlInfo(), 1<<20)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil info versi: %w", err)
	}
	if p.KunciPublik != "" {
		sig, err := p.ambil(ctx, p.urlInfo()+".sig", 4096)
		if err != nil {
			return nil, fmt.Errorf("tanda tangan versi.json tidak ditemukan: %w", err)
		}
		if err := Verifikasi(p.KunciPublik, data, string(sig)); err != nil {
			return nil, err
		}
	}
	var info Info
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, fmt.Errorf("versi.json tidak sah: %w", err)
	}
	h := &Hasil{Info: info}
	h.Ada = Bandingkan(info.Versi, p.VersiSekarang) > 0
	h.Wajib = h.Ada && info.Minimum != "" && Bandingkan(p.VersiSekarang, info.Minimum) < 0
	if a, ok := info.Aset[Platform()]; ok && a.Nama != "" && len(a.SHA256) == 64 {
		h.Aset = &a
	}
	return h, nil
}

// Verifikasi tanda tangan ed25519 (base64) atas data.
func Verifikasi(kunciPublikB64 string, data []byte, sigB64 string) error {
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(kunciPublikB64))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("kunci publik pembaruan tidak sah")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || !ed25519.Verify(pub, data, sig) {
		return errors.New("tanda tangan versi.json TIDAK cocok — pembaruan ditolak")
	}
	return nil
}

// Pasang mengunduh file baru, memeriksa SHA-256, lalu mengganti file
// aplikasi yang sedang berjalan. Mengembalikan path aplikasi.
func (p *Pembaru) Pasang(ctx context.Context, h *Hasil, kemajuan func(sudah, total int64)) (string, error) {
	if h == nil {
		return "", errors.New("belum ada hasil pemeriksaan pembaruan")
	}
	if h.Aset == nil {
		return "", fmt.Errorf("rilis %s belum menyediakan file untuk %s", h.Info.Versi, Platform())
	}
	exe, err := PathAplikasi()
	if err != nil {
		return "", err
	}
	baru := exe + ".baru"
	if err := p.unduh(ctx, p.urlAset(h.Info, h.Aset.Nama), baru, *h.Aset, kemajuan); err != nil {
		_ = os.Remove(baru)
		return "", err
	}
	if err := ganti(exe, baru); err != nil {
		_ = os.Remove(baru)
		return "", err
	}
	return exe, nil
}

func (p *Pembaru) unduh(ctx context.Context, u, tujuan string, a Aset, kemajuan func(int64, int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", p.ua())
	res, err := p.klien().Do(req)
	if err != nil {
		return fmt.Errorf("gagal mengunduh: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("gagal mengunduh %s: HTTP %d", a.Nama, res.StatusCode)
	}
	total := a.Ukuran
	if total <= 0 {
		total = res.ContentLength
	}
	return salinTerverifikasi(res.Body, tujuan, a, total, kemajuan)
}

// salinTerverifikasi menulis src ke tujuan sambil menghitung SHA-256, lalu
// memastikan ukuran & hash cocok dengan a.
func salinTerverifikasi(src io.Reader, tujuan string, a Aset, total int64, kemajuan func(int64, int64)) error {
	f, err := os.OpenFile(tujuan, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("tidak bisa menulis di folder aplikasi (jalankan sebagai Administrator atau pindahkan aplikasi ke folder biasa): %w", err)
	}
	hash := sha256.New()
	batas := int64(512 << 20)
	if a.Ukuran > 0 {
		batas = a.Ukuran + 1
	}
	var sudah int64
	buf := make([]byte, 64<<10)
	terakhir := time.Time{}
	src = io.LimitReader(src, batas)
	for {
		n, errBaca := src.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			hash.Write(buf[:n])
			sudah += int64(n)
			if kemajuan != nil && time.Since(terakhir) > 150*time.Millisecond {
				kemajuan(sudah, total)
				terakhir = time.Now()
			}
		}
		if errBaca == io.EOF {
			break
		}
		if errBaca != nil {
			f.Close()
			return fmt.Errorf("berkas baru gagal dibaca (unduhan terputus atau paket rusak): %w", errBaca)
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if kemajuan != nil {
		kemajuan(sudah, total)
	}
	if a.Ukuran > 0 && sudah != a.Ukuran {
		return fmt.Errorf("ukuran file tidak cocok (%d dari %d byte)", sudah, a.Ukuran)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); !strings.EqualFold(got, a.SHA256) {
		return errors.New("SHA-256 file tidak cocok — file rusak atau dipalsukan")
	}
	return nil
}

// ---- paket offline --------------------------------------------------------------

// BatasPaket ukuran maksimal berkas paket offline.
const BatasPaket = 512 << 20

// BacaPaket membuka paket pembaruan offline (zip berisi versi.json,
// versi.json.sig, dan berkas aplikasi tiap platform), memverifikasi tanda
// tangan versi.json, dan memastikan versinya lebih baru dari yang terpasang.
// Pemanggil wajib menutup zip.
func (p *Pembaru) BacaPaket(path string) (*zip.ReadCloser, *Hasil, error) {
	if st, err := os.Stat(path); err != nil {
		return nil, nil, fmt.Errorf("berkas tidak dapat dibaca: %w", err)
	} else if st.Size() > BatasPaket {
		return nil, nil, errors.New("berkas terlalu besar untuk paket pembaruan")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, nil, errors.New("berkas bukan paket pembaruan (.zip) yang sah")
	}
	gagal := func(e error) (*zip.ReadCloser, *Hasil, error) { z.Close(); return nil, nil, e }
	data, err := bacaEntri(z, "versi.json", 1<<20)
	if err != nil {
		return gagal(errors.New("versi.json tidak ada di dalam berkas — pastikan yang dipilih berkas UjianOnline-offline-….zip dari halaman rilis"))
	}
	if p.KunciPublik != "" {
		sig, err := bacaEntri(z, "versi.json.sig", 4096)
		if err != nil {
			return gagal(errors.New("tanda tangan versi.json tidak ada di dalam berkas — pembaruan ditolak"))
		}
		if err := Verifikasi(p.KunciPublik, data, string(sig)); err != nil {
			return gagal(err)
		}
	}
	var info Info
	if err := json.Unmarshal(data, &info); err != nil {
		return gagal(fmt.Errorf("versi.json tidak sah: %w", err))
	}
	// Rilis lama juga bertanda tangan sah; jangan izinkan turun versi.
	if Bandingkan(info.Versi, p.VersiSekarang) <= 0 {
		return gagal(fmt.Errorf("versi di berkas (%s) tidak lebih baru dari versi terpasang (%s)", info.Versi, p.VersiSekarang))
	}
	h := &Hasil{Info: info, Ada: true}
	h.Wajib = info.Minimum != "" && Bandingkan(p.VersiSekarang, info.Minimum) < 0
	a, ok := info.Aset[Platform()]
	if !ok || a.Nama == "" || len(a.SHA256) != 64 || cariEntri(z, a.Nama) == nil {
		return gagal(fmt.Errorf("berkas tidak memuat aplikasi untuk %s", Platform()))
	}
	h.Aset = &a
	return z, h, nil
}

// PasangPaket mengganti file aplikasi exe dengan berkas dari paket yang
// sudah dibaca BacaPaket (SHA-256 diperiksa ulang saat disalin).
func PasangPaket(z *zip.ReadCloser, h *Hasil, exe string) error {
	e := cariEntri(z, h.Aset.Nama)
	if e == nil {
		return errors.New("berkas aplikasi tidak ditemukan di paket")
	}
	r, err := e.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	baru := exe + ".baru"
	if err := salinTerverifikasi(r, baru, *h.Aset, h.Aset.Ukuran, nil); err != nil {
		_ = os.Remove(baru)
		return err
	}
	if err := ganti(exe, baru); err != nil {
		_ = os.Remove(baru)
		return err
	}
	return nil
}

// cariEntri mencari berkas berdasarkan nama dasarnya (paket boleh berisi
// satu folder pembungkus).
func cariEntri(z *zip.ReadCloser, nama string) *zip.File {
	for _, f := range z.File {
		if !f.FileInfo().IsDir() && path.Base(f.Name) == nama {
			return f
		}
	}
	return nil
}

func bacaEntri(z *zip.ReadCloser, nama string, batas int64) ([]byte, error) {
	f := cariEntri(z, nama)
	if f == nil {
		return nil, os.ErrNotExist
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, batas))
}

// PathAplikasi path absolut file aplikasi yang sedang berjalan.
func PathAplikasi() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if nyata, err := filepath.EvalSymlinks(exe); err == nil {
		exe = nyata
	}
	return exe, nil
}

// ganti menukar file aplikasi. Windows mengizinkan me-rename .exe yang
// sedang berjalan (tapi tidak menimpanya), jadi file lama dipindah ke .lama
// dulu; Linux cukup rename atomik.
func ganti(exe, baru string) error {
	if runtime.GOOS != "windows" {
		if err := os.Chmod(baru, 0o755); err != nil {
			return err
		}
		return os.Rename(baru, exe)
	}
	lama := exe + ".lama"
	_ = os.Remove(lama)
	if err := os.Rename(exe, lama); err != nil {
		return fmt.Errorf("tidak bisa mengganti file aplikasi: %w", err)
	}
	if err := os.Rename(baru, exe); err != nil {
		_ = os.Rename(lama, exe) // kembalikan
		return fmt.Errorf("tidak bisa memasang file baru: %w", err)
	}
	return nil
}

// BersihkanSisa menghapus file .lama/.baru dari pembaruan sebelumnya.
func BersihkanSisa() {
	if exe, err := PathAplikasi(); err == nil {
		_ = os.Remove(exe + ".lama")
		_ = os.Remove(exe + ".baru")
	}
}

// BenderaSetelahPembaruan argumen yang ditambahkan saat aplikasi menjalankan
// ulang dirinya, agar instance baru menunggu instance lama selesai.
const BenderaSetelahPembaruan = "--setelah-pembaruan"

// MulaiUlang menjalankan aplikasi (versi baru) lalu pemanggil harus keluar.
func MulaiUlang(exe string) error {
	args := []string{BenderaSetelahPembaruan}
	for _, a := range os.Args[1:] {
		if a != BenderaSetelahPembaruan {
			args = append(args, a)
		}
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}

// Bandingkan dua versi semver sederhana ("v1.2.3", "1.2.3-beta").
// Hasil: 1 bila a > b, -1 bila a < b, 0 bila sama.
func Bandingkan(a, b string) int {
	na, pa := urai(a)
	nb, pb := urai(b)
	for i := 0; i < 3; i++ {
		if na[i] != nb[i] {
			if na[i] > nb[i] {
				return 1
			}
			return -1
		}
	}
	switch {
	case pa == pb:
		return 0
	case pa == "": // rilis > pra-rilis
		return 1
	case pb == "":
		return -1
	case pa > pb:
		return 1
	default:
		return -1
	}
}

func urai(v string) ([3]int, string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	pra := ""
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v, pra = v[:i], v[i+1:]
	}
	var n [3]int
	for i, s := range strings.SplitN(v, ".", 3) {
		n[i], _ = strconv.Atoi(s)
	}
	return n, pra
}
