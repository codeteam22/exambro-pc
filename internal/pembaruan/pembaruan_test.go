package pembaruan

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBandingkan(t *testing.T) {
	cases := []struct {
		a, b string
		mau  int
	}{
		{"1.2.0", "1.1.9", 1},
		{"v1.2.0", "1.2.0", 0},
		{"1.10.0", "1.9.0", 1},
		{"1.2.0", "1.2.0-beta", 1},
		{"1.2.0-beta", "1.2.0", -1},
		{"0.0.0-dev", "1.0.0", -1},
		{"2.0", "1.99.99", 1},
	}
	for _, c := range cases {
		if got := Bandingkan(c.a, c.b); got != c.mau {
			t.Errorf("Bandingkan(%s,%s)=%d mau %d", c.a, c.b, got, c.mau)
		}
	}
}

func TestVerifikasiTandaTangan(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	data := []byte(`{"versi":"1.2.0"}`)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data))
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	if err := Verifikasi(pubB64, data, sig); err != nil {
		t.Fatal(err)
	}
	if err := Verifikasi(pubB64, []byte(`{"versi":"9.9.9"}`), sig); err == nil {
		t.Fatal("data yang diubah harus ditolak")
	}
}

// Cermin palsu: versi.json bertanda tangan + file biner.
func cermin(t *testing.T, biner []byte, sha string, priv ed25519.PrivateKey, minimum string) *httptest.Server {
	info := Info{Versi: "1.2.0", Minimum: minimum, Aset: map[string]Aset{
		Platform(): {Nama: "app.bin", SHA256: sha, Ukuran: int64(len(biner))},
	}}
	data, _ := json.Marshal(info)
	mux := http.NewServeMux()
	mux.HandleFunc("/versi.json", func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	mux.HandleFunc("/versi.json.sig", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data))))
	})
	mux.HandleFunc("/app.bin", func(w http.ResponseWriter, r *http.Request) { w.Write(biner) })
	return httptest.NewServer(mux)
}

func TestPeriksaDanUnduh(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	biner := []byte("biner versi baru")
	h := sha256.Sum256(biner)
	srv := cermin(t, biner, hex.EncodeToString(h[:]), priv, "1.1.0")
	defer srv.Close()

	p := &Pembaru{URLCermin: srv.URL, VersiSekarang: "1.0.0", KunciPublik: base64.StdEncoding.EncodeToString(pub)}
	hasil, err := p.Periksa(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !hasil.Ada || !hasil.Wajib || hasil.Aset == nil {
		t.Fatalf("hasil salah: %+v", hasil)
	}
	tujuan := t.TempDir() + "/app.baru"
	if err := p.unduh(context.Background(), p.urlAset(hasil.Info, hasil.Aset.Nama), tujuan, *hasil.Aset, nil); err != nil {
		t.Fatal(err)
	}

	// kunci publik lain → harus ditolak
	pub2, _, _ := ed25519.GenerateKey(rand.Reader)
	p.KunciPublik = base64.StdEncoding.EncodeToString(pub2)
	if _, err := p.Periksa(context.Background()); err == nil {
		t.Fatal("versi.json bertanda tangan kunci lain harus ditolak")
	}
}

func TestUnduhHashSalah(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := cermin(t, []byte("isi asli"), hex.EncodeToString(make([]byte, 32)), priv, "")
	defer srv.Close()
	p := &Pembaru{URLCermin: srv.URL, VersiSekarang: "1.0.0"}
	hasil, err := p.Periksa(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hasil.Wajib {
		t.Fatal("tanpa minimum tidak boleh wajib")
	}
	if err := p.unduh(context.Background(), p.urlAset(hasil.Info, hasil.Aset.Nama), t.TempDir()+"/x", *hasil.Aset, nil); err == nil {
		t.Fatal("SHA-256 salah harus ditolak")
	}
}
