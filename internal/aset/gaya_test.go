package aset

import (
	"fmt"
	"strings"
	"testing"
)

// Warna apa pun yang dipilih pengawas, teks tombol & kepala harus terbaca.
func TestTokenKustomKontras(t *testing.T) {
	var warna []string
	for r := 0; r <= 255; r += 51 {
		for g := 0; g <= 255; g += 51 {
			for b := 0; b <= 255; b += 51 {
				warna = append(warna, fmt.Sprintf("#%02X%02X%02X", r, g, b))
			}
		}
	}
	for _, u := range warna {
		for _, a := range []string{"#D4A017", "#FFFFFF", "#000000", "#7BD389", u} {
			for _, gl := range []bool{false, true} {
				tk := TokenKustom(u, a, gl)
				if k := kontras(hex(tk["--dinas"]), hex(tk["--utama-teks"])); k < 4.5 {
					t.Errorf("utama %s aksen %s gelap=%v: teks tombol kontras %.2f", u, a, gl, k)
				}
				if k := kontras(hex(tk["--kepala-2"]), putih); k < 7 {
					t.Errorf("utama %s gelap=%v: teks kepala kontras %.2f", u, gl, k)
				}
				if k := kontras(hex(tk["--tinta"]), hex(tk["--putih"])); k < 7 {
					t.Errorf("utama %s gelap=%v: teks isi kontras %.2f", u, gl, k)
				}
			}
		}
	}
}

func TestCSSKustom(t *testing.T) {
	css := CSSKustom("bukan warna", "#zzzzzz", false)
	if !strings.HasPrefix(css, `[data-tema="kustom"]{`) || !strings.Contains(css, "--kepala:") || strings.ContainsAny(css, "<>") {
		t.Fatalf("css: %s", css)
	}
	if !strings.Contains(CSSKustom("#1F6B45", "#D4A017", true), "color-scheme:dark") {
		t.Fatal("latar gelap harus color-scheme dark")
	}
}
