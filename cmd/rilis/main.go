// Alat bantu rilis.
//
//	go run ./cmd/rilis kunci-baru
//	    Membuat pasangan kunci ed25519. Kunci PUBLIK disalin ke
//	    internal/versi/kunci_publik.txt (ikut di-commit), kunci RAHASIA
//	    disimpan sebagai secret GitHub "KUNCI_RAHASIA_PEMBARUAN".
//
//	go run ./cmd/rilis buat -dist dist -versi 1.2.0 [-minimum 1.0.0] [-catatan "..."]
//	    Menghitung SHA-256 setiap file UjianOnline_<os>_<arch>[.exe] di folder
//	    dist lalu menulis dist/versi.json. Bila env KUNCI_RAHASIA_PEMBARUAN
//	    terisi, juga menulis dist/versi.json.sig. Terakhir menulis paket offline
//	    dist/UjianOnline-offline-v<versi>.zip (versi.json + .sig + semua berkas
//	    aplikasi + panduan) untuk lab tanpa internet.
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/codeteam22/exambro-pc/internal/pembaruan"
)

var polaAset = regexp.MustCompile(`^UjianOnline_([a-z0-9]+)_([a-z0-9]+)(\.exe)?$`)

func main() {
	if len(os.Args) < 2 {
		bantuan()
	}
	switch os.Args[1] {
	case "kunci-baru":
		kunciBaru()
	case "buat":
		buat(os.Args[2:])
	default:
		bantuan()
	}
}

func bantuan() {
	fmt.Fprintln(os.Stderr, "pakai: rilis kunci-baru | rilis buat -dist dist -versi X.Y.Z [-minimum X.Y.Z] [-catatan teks]")
	os.Exit(2)
}

func kunciBaru() {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		gagal(err)
	}
	fmt.Println("KUNCI PUBLIK (simpan ke internal/versi/kunci_publik.txt):")
	fmt.Println(base64.StdEncoding.EncodeToString(pub))
	fmt.Println()
	fmt.Println("KUNCI RAHASIA (simpan sebagai secret GitHub KUNCI_RAHASIA_PEMBARUAN, JANGAN di-commit):")
	fmt.Println(base64.StdEncoding.EncodeToString(priv))
}

func buat(args []string) {
	fs := flag.NewFlagSet("buat", flag.ExitOnError)
	dist := fs.String("dist", "dist", "folder berisi file rilis")
	v := fs.String("versi", "", "versi rilis, contoh 1.2.0")
	minimum := fs.String("minimum", "", "versi minimum yang masih boleh dipakai (lebih lama = wajib update)")
	catatan := fs.String("catatan", "", "catatan rilis singkat")
	_ = fs.Parse(args)
	ver := strings.TrimPrefix(strings.TrimSpace(*v), "v")
	if ver == "" {
		gagal(fmt.Errorf("-versi wajib diisi"))
	}

	info := pembaruan.Info{
		Versi:   ver,
		Tag:     "v" + ver,
		Minimum: strings.TrimPrefix(*minimum, "v"),
		Tanggal: time.Now().UTC().Format(time.RFC3339),
		Catatan: *catatan,
		Aset:    map[string]pembaruan.Aset{},
	}
	ent, err := os.ReadDir(*dist)
	if err != nil {
		gagal(err)
	}
	for _, e := range ent {
		m := polaAset.FindStringSubmatch(e.Name())
		if e.IsDir() || m == nil {
			continue
		}
		sum, ukuran, err := hash(filepath.Join(*dist, e.Name()))
		if err != nil {
			gagal(err)
		}
		info.Aset[m[1]+"_"+m[2]] = pembaruan.Aset{Nama: e.Name(), SHA256: sum, Ukuran: ukuran}
		fmt.Printf("  %-14s %s  %s\n", m[1]+"_"+m[2], sum[:16], e.Name())
	}
	if len(info.Aset) == 0 {
		gagal(fmt.Errorf("tidak ada file UjianOnline_<os>_<arch> di %s", *dist))
	}
	data, _ := json.MarshalIndent(info, "", "  ")
	tujuan := filepath.Join(*dist, "versi.json")
	if err := os.WriteFile(tujuan, data, 0o644); err != nil {
		gagal(err)
	}
	fmt.Println("ditulis:", tujuan)

	ditanam := ""
	if b, err := os.ReadFile(filepath.Join("internal", "versi", "kunci_publik.txt")); err == nil {
		ditanam = strings.TrimSpace(string(b))
	}
	rahasia := strings.TrimSpace(os.Getenv("KUNCI_RAHASIA_PEMBARUAN"))
	if rahasia == "" {
		if ditanam != "" {
			gagal(fmt.Errorf("aplikasi mewajibkan tanda tangan (kunci_publik.txt terisi) tetapi KUNCI_RAHASIA_PEMBARUAN kosong"))
		}
		fmt.Println("PERINGATAN: KUNCI_RAHASIA_PEMBARUAN kosong — versi.json tidak ditandatangani.")
		tulisPaket(*dist, info)
		return
	}
	priv, err := base64.StdEncoding.DecodeString(rahasia)
	if err != nil || len(priv) != ed25519.PrivateKeySize {
		gagal(fmt.Errorf("KUNCI_RAHASIA_PEMBARUAN tidak sah"))
	}
	sig := ed25519.Sign(ed25519.PrivateKey(priv), data)
	if err := os.WriteFile(tujuan+".sig", []byte(base64.StdEncoding.EncodeToString(sig)), 0o644); err != nil {
		gagal(err)
	}
	// pastikan tanda tangan bisa diverifikasi dengan kunci publik yang ditanam
	pub := base64.StdEncoding.EncodeToString(ed25519.PrivateKey(priv).Public().(ed25519.PublicKey))
	if ditanam != "" && ditanam != pub {
		gagal(fmt.Errorf("kunci rahasia TIDAK cocok dengan internal/versi/kunci_publik.txt — aplikasi akan menolak pembaruan ini"))
	}
	if err := pembaruan.Verifikasi(pub, data, base64.StdEncoding.EncodeToString(sig)); err != nil {
		gagal(err)
	}
	fmt.Println("ditulis:", tujuan+".sig")
	tulisPaket(*dist, info)
}

const panduanOffline = `PEMBARUAN TANPA INTERNET - Ujian Online PC versi %s
==========================================================

JANGAN diekstrak. Berkas .zip ini dipasang apa adanya.

1. Salin berkas ini ke flashdisk atau folder bersama di jaringan sekolah.
2. Di setiap komputer ujian, buka aplikasi Ujian Online.
3. Tekan "Pengaturan pengawas" (pojok kanan bawah), masukkan sandi pengawas.
4. Buka menu "Pembaruan", tekan "Pasang dari berkas...".
5. Pilih berkas zip ini. Aplikasi memeriksa keaslian berkas, lalu terbuka
   ulang sendiri dengan versi baru. Pengaturan & sandi tidak berubah.

Berkas yang diubah atau tidak asli otomatis ditolak.
Isi paket: aplikasi Windows 64-bit, Windows 32-bit, dan Linux 64-bit.
`

// tulisPaket membuat paket pembaruan offline berisi versi.json(.sig), semua
// berkas aplikasi, dan panduan singkat.
func tulisPaket(dist string, info pembaruan.Info) {
	tujuan := filepath.Join(dist, "UjianOnline-offline-v"+info.Versi+".zip")
	f, err := os.Create(tujuan)
	if err != nil {
		gagal(err)
	}
	w := zip.NewWriter(f)
	tambah := func(nama string, isi io.Reader) {
		h := &zip.FileHeader{Name: nama, Method: zip.Deflate, Modified: time.Now()}
		e, err := w.CreateHeader(h)
		if err == nil {
			_, err = io.Copy(e, isi)
		}
		if err != nil {
			gagal(err)
		}
	}
	tambah("BACA-SAYA.txt", strings.NewReader(strings.ReplaceAll(fmt.Sprintf(panduanOffline, info.Versi), "\n", "\r\n")))
	nama := []string{"versi.json", "versi.json.sig"}
	for _, a := range info.Aset {
		nama = append(nama, a.Nama)
	}
	for _, n := range nama {
		src, err := os.Open(filepath.Join(dist, n))
		if os.IsNotExist(err) && n == "versi.json.sig" {
			continue
		}
		if err != nil {
			gagal(err)
		}
		tambah(n, src)
		src.Close()
	}
	if err := w.Close(); err != nil {
		gagal(err)
	}
	if err := f.Close(); err != nil {
		gagal(err)
	}
	fmt.Println("ditulis:", tujuan)
}

func hash(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func gagal(err error) {
	fmt.Fprintln(os.Stderr, "galat:", err)
	os.Exit(1)
}
