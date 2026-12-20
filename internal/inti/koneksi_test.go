package inti

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTentukanURL(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })

	// Server HTTPS bersertifikat buatan sendiri → tetap dipilih HTTPS.
	srvTLS := httptest.NewTLSServer(ok)
	defer srvTLS.Close()
	host := strings.TrimPrefix(srvTLS.URL, "https://")
	if got := (klienServer{}).tentukanURL(host); got != "https://"+host {
		t.Errorf("server HTTPS: dapat %q", got)
	}

	// Server HTTP biasa → jatuh ke HTTP.
	srv := httptest.NewServer(ok)
	defer srv.Close()
	host = strings.TrimPrefix(srv.URL, "http://")
	if got := (klienServer{}).tentukanURL(host); got != "http://"+host {
		t.Errorf("server HTTP: dapat %q", got)
	}

	// Alamat berskema tidak diubah.
	if got := (klienServer{}).tentukanURL("http://contoh.sch.id"); got != "http://contoh.sch.id" {
		t.Errorf("berskema: dapat %q", got)
	}
}

func TestCekSertifikatSendiri(t *testing.T) {
	srvTLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srvTLS.Close()
	if ok, _ := (klienServer{}).cek(srvTLS.URL); ok {
		t.Error("sertifikat buatan sendiri harus ditolak bila tidak diizinkan")
	}
	if ok, pesan := (klienServer{abaikan: true}).cek(srvTLS.URL); !ok || !strings.Contains(pesan, "HTTPS") {
		t.Errorf("diizinkan: ok=%v pesan=%q", ok, pesan)
	}
}
