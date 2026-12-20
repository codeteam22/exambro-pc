package aset

// Tema "kustom": dari dua warna pilihan pengawas (utama & aksen) plus latar
// terang/gelap, semua token warna halaman diturunkan di sini — satu sumber
// untuk beranda & halaman galat (/gaya.css) dan bilah ujian (pesan status).

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var polaHex = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// WarnaSah: format #RRGGBB.
func WarnaSah(s string) bool { return polaHex.MatchString(s) }

type rgb struct{ r, g, b float64 }

func hex(s string) rgb {
	v, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	return rgb{float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255)}
}

func (c rgb) String() string {
	b := func(x float64) int { return int(math.Round(math.Max(0, math.Min(255, x)))) }
	return fmt.Sprintf("#%02X%02X%02X", b(c.r), b(c.g), b(c.b))
}

// campur: t=0 → a, t=1 → b.
func campur(a, b rgb, t float64) rgb {
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

func (c rgb) alfa(a float64) string {
	return fmt.Sprintf("rgba(%d,%d,%d,%.2f)", int(c.r), int(c.g), int(c.b), a)
}

// luminans relatif WCAG.
func (c rgb) lum() float64 {
	f := func(x float64) float64 {
		x /= 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.r) + 0.7152*f(c.g) + 0.0722*f(c.b)
}

func kontras(a, b rgb) float64 {
	x, y := a.lum(), b.lum()
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

var (
	putih = rgb{255, 255, 255}
	hitam = rgb{0, 0, 0}
	gelap = hex("#101418")
)

// teksDi warna teks yang terbaca di atas latar c.
func teksDi(c rgb) string {
	if kontras(c, putih) >= kontras(c, gelap) {
		return "#FFFFFF"
	}
	return gelap.String()
}

// gelapkan sampai teks putih terbaca (kontras ≥ min).
func gelapkan(c rgb, min float64) rgb {
	for i := 0; i < 20 && kontras(c, putih) < min; i++ {
		c = campur(c, hitam, 0.1)
	}
	return c
}

// tombol warna tombol utama: warna terang (misal kuning) tetap cerah dengan
// teks gelap; selain itu digelapkan sampai teks putih terbaca.
func tombol(c rgb) rgb {
	if kontras(c, gelap) >= 5 {
		return c
	}
	return hex(gelapkan(c, 4.8).String())
}

// TokenKustom token CSS (nama variabel → nilai) untuk tema kustom.
func TokenKustom(utama, aksen string, latarGelap bool) map[string]string {
	if !WarnaSah(utama) {
		utama = "#1E4D8C"
	}
	if !WarnaSah(aksen) {
		aksen = "#D4A017"
	}
	u, a := hex(utama), hex(aksen)
	t := map[string]string{
		"--emas":         a.String(),
		"--kepala-teks":  "#FFFFFF",
		"--kepala-garis": "3px solid " + a.String(),
		"--chip-l":       a.alfa(0.22),
		"--chip-t":       campur(a, putih, 0.55).String(),
		"--pola-op":      "0.16",
	}
	defer func() { t["--pita"] = t["--kepala"] }() // halaman galat
	if !latarGelap {
		kepala2 := hex(gelapkan(campur(u, hitam, 0.15), 7.3).String())
		btn := tombol(u)
		putihTint := func(x float64) string { return campur(putih, u, x).String() }
		for k, v := range map[string]string{
			"color-scheme":   "light",
			"--kepala":       gelapkan(campur(u, hitam, 0.45), 9).String(),
			"--kepala-2":     kepala2.String(),
			"--kepala-redup": campur(putih, u, 0.28).String(),
			"--dinas":        btn.String(),
			"--dinas-2":      campur(btn, putih, 0.14).String(),
			"--dinas-3":      putihTint(0.10),
			"--utama-teks":   teksDi(btn),
			"--emas-l":       campur(putih, a, 0.22).String(),
			"--kertas":       campur(hex("#F2F4F7"), u, 0.035).String(),
			"--putih":        "#FFFFFF",
			"--permukaan-2":  campur(hex("#FAFBFC"), u, 0.02).String(),
			"--pilih":        putihTint(0.05),
			"--garis":        campur(hex("#D9DEE5"), u, 0.08).String(),
			"--garis-2":      campur(hex("#ECEEF2"), u, 0.05).String(),
			"--garis-kuat":   campur(hex("#C6CDD6"), u, 0.12).String(),
			"--garis-hover":  campur(hex("#9FAAB8"), u, 0.30).String(),
			"--tinta":        "#17202B",
			"--redup":        "#5B6672",
			"--samar":        "#89929D",
			"--fokus":        btn.alfa(0.16),
			"--tirai":        kepala2.alfa(0.62),
			"--info-l":       putihTint(0.07),
			"--info-g":       putihTint(0.25),
			"--info-t":       gelapkan(u, 9).String(),
			"--bayang-panel": "0 1px 2px " + kepala2.alfa(0.05) + ",0 12px 32px -14px " + kepala2.alfa(0.2),
			"--k-simbol":     "#FEE2E2",
			"--k-simbol-t":   "#B91C1C",
		} {
			t[k] = v
		}
		return t
	}
	// Latar gelap: netral gelap diwarnai sedikit warna utama, tombol utama
	// memakai warna aksen (seperti Zamrud Malam).
	latar := campur(hex("#0B0E12"), u, 0.12)
	permukaan := campur(hex("#12161C"), u, 0.14)
	btn := a
	for i := 0; i < 20 && kontras(btn, latar) < 4.5; i++ {
		btn = campur(btn, putih, 0.1)
	}
	btn = tombol(hex(btn.String()))
	for k, v := range map[string]string{
		"color-scheme":   "dark",
		"--kepala":       campur(u, hitam, 0.8).String(),
		"--kepala-2":     gelapkan(campur(u, hitam, 0.5), 9.3).String(),
		"--kepala-redup": campur(putih, u, 0.35).String(),
		"--dinas":        btn.String(),
		"--dinas-2":      campur(btn, putih, 0.15).String(),
		"--dinas-3":      campur(permukaan, a, 0.10).String(),
		"--utama-teks":   teksDi(btn),
		"--emas-l":       campur(permukaan, a, 0.28).String(),
		"--kertas":       latar.String(),
		"--putih":        permukaan.String(),
		"--permukaan-2":  campur(hex("#0F1317"), u, 0.12).String(),
		"--pilih":        campur(hex("#181D24"), u, 0.20).String(),
		"--garis":        campur(hex("#252B33"), u, 0.20).String(),
		"--garis-2":      campur(hex("#1B2027"), u, 0.16).String(),
		"--garis-kuat":   campur(hex("#36404B"), u, 0.25).String(),
		"--garis-hover":  campur(hex("#58636F"), u, 0.30).String(),
		"--tinta":        "#ECEAE4",
		"--redup":        "#AAB0B7",
		"--samar":        "#808892",
		"--lulus":        "#62C291", "--lulus-l": "#132E26", "--lulus-g": "#25553F", "--lulus-t": "#A6E3C4", "--lulus-teks": "#0B1512",
		"--waspada": "#E2B65E", "--waspada-l": "#2D2517", "--waspada-g": "#5E4A22", "--waspada-t": "#F2D79C",
		"--gagal": "#EE7D72", "--gagal-l": "#331A19", "--gagal-g": "#6E302C", "--gagal-t": "#F7B8B0",
		"--info-l":       campur(permukaan, u, 0.25).String(),
		"--info-g":       campur(permukaan, u, 0.55).String(),
		"--info-t":       campur(putih, u, 0.25).String(),
		"--fokus":        btn.alfa(0.24),
		"--tirai":        "rgba(2,4,6,0.74)",
		"--bayang-panel": "inset 0 1px 0 rgba(255,255,255,.04),0 22px 44px -20px rgba(0,0,0,.75)",
		"--k-simbol":     "rgba(238,125,114,.16)",
		"--k-simbol-t":   "#F4978C",
	} {
		t[k] = v
	}
	return t
}

// TokenBilah token bilah & dialog ujian (inject.js) untuk tema kustom.
func TokenBilah(utama, aksen string, latarGelap bool) map[string]string {
	t := TokenKustom(utama, aksen, latarGelap)
	a := hex(t["--emas"])
	return map[string]string{
		"--b-latar":      hex(t["--kepala-2"]).alfa(0.94),
		"--b-teks":       campur(putih, hex(t["--kepala-2"]), 0.08).String(),
		"--b-garis":      a.alfa(0.55),
		"--k-latar":      t["--putih"],
		"--k-teks":       t["--tinta"],
		"--k-redup":      t["--redup"],
		"--k-garis":      t["--garis-kuat"],
		"--k-aksen":      t["--emas"],
		"--k-utama":      t["--dinas"],
		"--k-utama-2":    t["--dinas-2"],
		"--k-utama-teks": t["--utama-teks"],
		"--k-kedua":      t["--garis-2"],
		"--k-kedua-2":    t["--garis"],
		"--k-fokus":      t["--fokus"],
		"--kunci":        t["--kepala"],
		"--k-simbol":     t["--k-simbol"],
		"--k-simbol-t":   t["--k-simbol-t"],
		"--f-judul":      `"Bahnschrift","DIN Alternate","Segoe UI",sans-serif`,
		"--j-tebal":      "600",
	}
}

// CSSKustom aturan [data-tema="kustom"] untuk /gaya.css.
func CSSKustom(utama, aksen string, latarGelap bool) string {
	t := TokenKustom(utama, aksen, latarGelap)
	kunci := make([]string, 0, len(t))
	for k := range t {
		kunci = append(kunci, k)
	}
	sort.Strings(kunci)
	var b strings.Builder
	b.WriteString("[data-tema=\"kustom\"]{")
	for _, k := range kunci {
		b.WriteString(k + ":" + t[k] + ";")
	}
	b.WriteString("}\n")
	return b.String()
}
