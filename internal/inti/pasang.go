package inti

// Pembaruan dari berkas (lab tanpa internet) dan "Pasang ke komputer ini".
// Keduanya hanya dari menu Pengaturan (sandi pengawas) dan sebelum ujian.

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/codeteam22/exambro-pc/internal/jendela"
	"github.com/codeteam22/exambro-pc/internal/konfig"
	"github.com/codeteam22/exambro-pc/internal/pembaruan"
	"github.com/codeteam22/exambro-pc/internal/sistem"
	"github.com/codeteam22/exambro-pc/internal/versi"
)

const namaExeTerpasang = "UjianOnline.exe"

// infoPasang keadaan pemasangan untuk halaman Pengaturan.
func infoPasang() map[string]any {
	exe, _ := pembaruan.PathAplikasi()
	folder := sistem.FolderPasang()
	return map[string]any{
		"bisa":      folder != "",
		"folder":    folder,
		"lokasi":    exe,
		"terpasang": folder != "" && strings.EqualFold(filepath.Dir(exe), folder),
	}
}

// pembaruanBerkas: pengawas memilih paket UjianOnline-offline-vX.zip →
// tanda tangan & SHA-256 diperiksa → aplikasi diganti lalu dibuka ulang.
func (a *Aplikasi) pembaruanBerkas(sandi string) {
	balas := func(ok bool, pesan string) {
		a.kirim(map[string]any{"jenis": "pembaruan_berkas", "ok": ok, "pesan": pesan})
	}
	if ok, pesan := a.cekSandi(sandi); !ok {
		balas(false, pesan)
		return
	}
	if a.pemb.Memasang {
		balas(false, "Pembaruan lain sedang dipasang.")
		return
	}
	// dialog modal tidak dibuka di dalam callback pesan WebView2 (sama
	// seperti impor pengaturan)
	a.j.Kirim(func() { a.pilihPaket(balas) })
}

func (a *Aplikasi) pilihPaket(balas func(bool, string)) {
	a.j.PilihBerkas(jendela.DialogBerkas{Judul: "Pilih paket pembaruan UjianOnline-offline", NamaJenis: "Paket pembaruan (*.zip)", Ekstensi: "zip"}, func(path string, ok bool) {
		if !ok {
			balas(false, "")
			return
		}
		p := *a.pembaru
		a.pemb.Memasang = true
		go func() {
			v, err := pasangDariPaket(&p, path)
			a.j.Kirim(func() {
				if err == nil {
					exe, _ := pembaruan.PathAplikasi()
					err = pembaruan.MulaiUlang(exe)
				}
				if err != nil {
					a.pemb.Memasang = false
					log.Printf("pembaruan dari berkas %s gagal: %v", path, err)
					balas(false, "Pembaruan gagal: "+err.Error())
					return
				}
				log.Printf("pembaruan %s terpasang dari berkas %s, memulai ulang", v, path)
				balas(true, "Versi "+v+" terpasang. Aplikasi dibuka ulang…")
				a.keluarAplikasi()
			})
		}()
	})
}

func pasangDariPaket(p *pembaruan.Pembaru, path string) (string, error) {
	z, h, err := p.BacaPaket(path)
	if err != nil {
		return "", err
	}
	defer z.Close()
	exe, err := pembaruan.PathAplikasi()
	if err != nil {
		return "", err
	}
	return h.Info.Versi, pembaruan.PasangPaket(z, h, exe)
}

// pasangKomputer menyalin aplikasi (beserta config.json dan folder runtime
// bila ada) ke C:\UjianOnline, memberi izin tulis untuk semua akun, membuat
// pintasan di Desktop & menu Start, lalu membuka salinan terpasang.
func (a *Aplikasi) pasangKomputer(sandi string) {
	balas := func(ok bool, pesan string) {
		a.kirim(map[string]any{"jenis": "pasang", "ok": ok, "pesan": pesan, "info": infoPasang()})
	}
	if ok, pesan := a.cekSandi(sandi); !ok {
		balas(false, pesan)
		return
	}
	folder := sistem.FolderPasang()
	if folder == "" {
		balas(false, "Pemasangan otomatis belum tersedia di sistem operasi ini.")
		return
	}
	nama := namaPintasan(a.k.NamaAplikasi)
	go func() {
		exe, pindah, err := salinKeFolder(folder)
		catatan := ""
		if err == nil {
			if e := sistem.IzinkanTulisSemua(folder); e != nil {
				log.Printf("pasang: izin folder: %v", e)
				catatan = " Izin tulis untuk semua akun gagal diberikan — pembaruan otomatis mungkin hanya jalan di akun ini."
			}
			desktop, start := sistem.FolderPintasan()
			for _, d := range []string{desktop, start} {
				if d == "" {
					continue
				}
				if e := sistem.BuatPintasan(filepath.Join(d, nama+".lnk"), exe, "Aplikasi ujian berbasis komputer"); e != nil {
					log.Printf("pasang: pintasan di %s: %v", d, e)
					catatan += " Pintasan di " + d + " gagal dibuat."
				}
			}
		}
		a.j.Kirim(func() {
			if err != nil {
				log.Printf("pasang ke %s gagal: %v", folder, err)
				balas(false, "Pemasangan gagal: "+err.Error())
				return
			}
			log.Printf("terpasang di %s (versi %s)", exe, versi.Versi)
			if !pindah {
				balas(true, "Pintasan di Desktop dan menu Start dibuat ulang."+catatan)
				return
			}
			if e := pembaruan.MulaiUlang(exe); e != nil {
				balas(false, "Aplikasi sudah disalin ke "+folder+" tetapi gagal dibuka: "+e.Error()+". Buka lewat pintasan di Desktop.")
				return
			}
			balas(true, "Terpasang di "+folder+". Aplikasi dibuka ulang dari lokasi baru…"+catatan)
			a.keluarAplikasi()
		})
	}()
}

var polaNamaBerkas = regexp.MustCompile(`[\\/:*?"<>|]+`)

func namaPintasan(n string) string {
	n = strings.Join(strings.Fields(polaNamaBerkas.ReplaceAllString(n, " ")), " ")
	if n == "" {
		return "Ujian Online"
	}
	return n
}

// salinKeFolder menyalin aplikasi yang sedang berjalan ke folder tujuan.
// pindah=false bila aplikasi memang sudah berjalan dari folder itu.
func salinKeFolder(folder string) (exe string, pindah bool, err error) {
	asal, err := pembaruan.PathAplikasi()
	if err != nil {
		return "", false, err
	}
	tujuan := filepath.Join(folder, namaExeTerpasang)
	if strings.EqualFold(filepath.Dir(asal), folder) {
		return asal, false, nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", false, errors.New("folder " + folder + " tidak dapat dibuat: " + err.Error())
	}
	// exe lama di tujuan (pemasangan sebelumnya) dipindah dulu: Windows
	// tidak bisa menimpa .exe yang mungkin sedang dibuka akun lain.
	if _, e := os.Stat(tujuan); e == nil {
		_ = os.Remove(tujuan + ".lama")
		if e := os.Rename(tujuan, tujuan+".lama"); e != nil {
			return "", false, errors.New("aplikasi lama di " + folder + " sedang dipakai, tutup dulu: " + e.Error())
		}
	}
	if err := salinBerkas(asal, tujuan); err != nil {
		return "", false, err
	}
	// pengaturan saat ini (sudah tersegel) ikut dibawa
	if _, e := os.Stat(konfig.Lokasi()); e == nil {
		if err := salinBerkas(konfig.Lokasi(), filepath.Join(folder, "config.json")); err != nil {
			return "", false, err
		}
	}
	// mesin peramban versi tetap (folder runtime) bila dipakai
	if rt := filepath.Join(filepath.Dir(asal), "runtime"); adaFolder(rt) {
		if err := salinFolder(rt, filepath.Join(folder, "runtime")); err != nil {
			return "", false, errors.New("folder runtime gagal disalin: " + err.Error())
		}
	}
	return tujuan, true, nil
}

func adaFolder(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func salinBerkas(asal, tujuan string) error {
	src, err := os.Open(asal)
	if err != nil {
		return err
	}
	defer src.Close()
	sementara := tujuan + ".salin"
	dst, err := os.OpenFile(sementara, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(sementara)
		return err
	}
	if err := dst.Close(); err != nil {
		os.Remove(sementara)
		return err
	}
	return os.Rename(sementara, tujuan)
}

func salinFolder(asal, tujuan string) error {
	return filepath.WalkDir(asal, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(asal, p)
		t := filepath.Join(tujuan, rel)
		if d.IsDir() {
			return os.MkdirAll(t, 0o755)
		}
		return salinBerkas(p, t)
	})
}
