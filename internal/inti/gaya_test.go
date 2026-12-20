package inti

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/codeteam22/exambro-pc/internal/aset"
	"github.com/codeteam22/exambro-pc/internal/konfig"
)

func TestLayaniGaya(t *testing.T) {
	a := &Aplikasi{}
	tersimpan := aset.CSSKustom("#0F6E73", "#F2C94C", false)
	a.gaya.Store(&tersimpan)

	minta := func(u string) (string, string) {
		w := httptest.NewRecorder()
		a.layaniGaya(w, httptest.NewRequest("GET", u, nil))
		return w.Body.String(), w.Header().Get("Content-Type")
	}
	isi, jenis := minta("/gaya.css")
	if isi != tersimpan || !strings.HasPrefix(jenis, "text/css") {
		t.Fatalf("gaya tersimpan tidak dilayani: %q %q", jenis, isi)
	}
	isi, _ = minta("/gaya.css?u=%234B2E83&a=%23C0C7D0&g=1")
	if isi != aset.CSSKustom("#4B2E83", "#C0C7D0", true) || !strings.Contains(isi, "color-scheme:dark") {
		t.Fatalf("pratinjau tidak sesuai: %q", isi)
	}
	// nilai tidak sah → warna bawaan, tidak pernah menyisipkan teks mentah
	isi, _ = minta("/gaya.css?u=red%7Dbody%7Bdisplay:none&a=x")
	if strings.Contains(isi, "display:none") || isi != aset.CSSKustom("", "", false) {
		t.Fatalf("masukan tidak sah lolos: %q", isi)
	}
}

func TestBangunKonfigTampilan(t *testing.T) {
	a := &Aplikasi{k: konfig.Bawaan()}
	baru, galat := a.bangunKonfig([]byte(`{"tema":"kustom","pola":"kawung","warna_utama":"#0F6E73","warna_aksen":"#F2C94C","latar_gelap":true}`))
	if galat != "" {
		t.Fatal(galat)
	}
	if baru.Tema != "kustom" || baru.Pola != "kawung" || baru.WarnaUtama != "#0F6E73" || baru.WarnaAksen != "#F2C94C" || !baru.LatarGelap {
		t.Fatalf("tampilan tidak terbawa: %+v", baru)
	}
}
