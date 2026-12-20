package inti

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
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
