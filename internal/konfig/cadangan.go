package konfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// FormatCadangan penanda berkas cadangan pengaturan.
const FormatCadangan = "ujian-online-pc/pengaturan"

// Cadangan isi berkas ekspor pengaturan. Berbeda dengan config.json, berkas
// ini TIDAK disegel: pengawas boleh menyuntingnya (misal menambah server)
// sebelum diimpor di komputer lain. Impor hanya bisa dilakukan dari menu
// Pengaturan, yang sudah dilindungi sandi pengawas.
type Cadangan struct {
	Format        string  `json:"format"`
	VersiFormat   int     `json:"versi_format"`
	VersiAplikasi string  `json:"versi_aplikasi"`
	Dibuat        string  `json:"dibuat"`
	Komputer      string  `json:"komputer"`
	Pengaturan    *Konfig `json:"pengaturan"`
}

// Ekspor membuat isi berkas cadangan dari k. Hash sandi pengawas ikut
// disimpan bila sertakanSandi (berupa hash PBKDF2, bukan sandi asli).
func Ekspor(k *Konfig, versiAplikasi string, sertakanSandi bool) ([]byte, error) {
	salin := k.Salin()
	salin.Segel = ""
	if !sertakanSandi {
		salin.SandiPengawas, salin.SandiKeluar, salin.SandiDarurat = "", "", ""
	}
	nama, _ := os.Hostname()
	c := Cadangan{
		Format:        FormatCadangan,
		VersiFormat:   1,
		VersiAplikasi: versiAplikasi,
		Dibuat:        time.Now().Format(time.RFC3339),
		Komputer:      nama,
		Pengaturan:    salin,
	}
	return json.MarshalIndent(c, "", "  ")
}

// Impor membaca berkas cadangan. Field yang tidak ada di berkas memakai
// nilai bawaan. Mengembalikan konfigurasi (dengan hash sandi dari berkas bila
// ada) dan metadata cadangan.
func Impor(data []byte) (*Konfig, *Cadangan, error) {
	data = []byte(strings.TrimPrefix(string(data), "\uFEFF")) // BOM dari Notepad
	var kepala struct {
		Format      string          `json:"format"`
		VersiFormat int             `json:"versi_format"`
		Pengaturan  json.RawMessage `json:"pengaturan"`
	}
	if err := json.Unmarshal(data, &kepala); err != nil {
		return nil, nil, fmt.Errorf("berkas bukan JSON yang sah: %v", err)
	}
	if kepala.Format != FormatCadangan || len(kepala.Pengaturan) == 0 {
		return nil, nil, errors.New("berkas ini bukan cadangan pengaturan Ujian Online")
	}
	if kepala.VersiFormat > 1 {
		return nil, nil, errors.New("berkas dibuat oleh versi aplikasi yang lebih baru; perbarui aplikasi dulu")
	}
	k := Bawaan()
	if err := json.Unmarshal(kepala.Pengaturan, k); err != nil {
		return nil, nil, fmt.Errorf("isi pengaturan tidak sah: %v", err)
	}
	k.Segel = ""
	for _, h := range []string{k.SandiPengawas, k.SandiKeluar, k.SandiDarurat} {
		if h != "" && !polaSandi.MatchString(h) {
			return nil, nil, errors.New("hash sandi di berkas rusak")
		}
	}
	if !LogoSah(k.Logo) {
		return nil, nil, errors.New("logo sekolah di berkas rusak atau terlalu besar")
	}
	for _, s := range k.Server {
		if NormalisasiURL(s.URL) == "" {
			return nil, nil, fmt.Errorf("alamat server tidak sah: %s", s.URL)
		}
	}
	k.rapikan()
	var c Cadangan
	_ = json.Unmarshal(data, &c)
	c.Pengaturan = nil
	return k, &c, nil
}

var polaSandi = regexp.MustCompile(`^pbkdf2-sha256\$\d+\$[A-Za-z0-9+/]+\$[A-Za-z0-9+/]+$`)

// NamaBerkasCadangan nama berkas bawaan saat ekspor.
func NamaBerkasCadangan(k *Konfig) string {
	nama := strings.ToLower(strings.TrimSpace(k.NamaSekolah))
	nama = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(nama, "-")
	nama = strings.Trim(nama, "-")
	if nama == "" {
		nama = "ujian-online"
	}
	if len(nama) > 40 {
		nama = strings.Trim(nama[:40], "-")
	}
	return fmt.Sprintf("pengaturan-%s-%s.json", nama, time.Now().Format("2006-01-02"))
}
