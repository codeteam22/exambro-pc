// Package sistem berisi pemeriksaan perangkat yang tidak bergantung pada
// jendela: proses terlarang, mesin virtual, sesi remote, instance tunggal.
// Implementasi per OS ada di sistem_windows.go dan sistem_linux.go.
package sistem

import (
	"net"
	"path/filepath"
	"strings"
)

// Proses yang sedang berjalan.
type Proses struct {
	PID  int    `json:"pid"`
	Nama string `json:"nama"`
}

// normalNama: huruf kecil tanpa ekstensi .exe supaya "OBS64.EXE" cocok
// dengan entri "obs64".
func normalNama(n string) string {
	n = strings.ToLower(filepath.Base(strings.TrimSpace(n)))
	return strings.TrimSuffix(n, ".exe")
}

func buatDaftar(daftar []string) map[string]bool {
	m := make(map[string]bool, len(daftar))
	for _, d := range daftar {
		if d = normalNama(d); d != "" {
			m[d] = true
		}
	}
	return m
}

// CariTerlarang mengembalikan proses yang namanya ada di daftar.
func CariTerlarang(daftar []string) []Proses {
	m := buatDaftar(daftar)
	if len(m) == 0 {
		return nil
	}
	semua, err := DaftarProses()
	if err != nil {
		return nil
	}
	var hasil []Proses
	for _, p := range semua {
		if m[normalNama(p.Nama)] {
			hasil = append(hasil, p)
		}
	}
	return hasil
}

// TutupTerlarang menghentikan paksa proses terlarang. Mengembalikan nama
// yang berhasil ditutup dan yang gagal (biasanya karena butuh hak admin).
func TutupTerlarang(daftar []string) (tertutup, gagal []string) {
	for _, p := range CariTerlarang(daftar) {
		if err := Hentikan(p.PID); err != nil {
			gagal = append(gagal, p.Nama)
		} else {
			tertutup = append(tertutup, p.Nama)
		}
	}
	return unik(tertutup), unik(gagal)
}

func unik(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range s {
		k := strings.ToLower(v)
		if !seen[k] {
			seen[k] = true
			out = append(out, v)
		}
	}
	return out
}

// polaVM: penanda BIOS/DMI mesin virtual yang umum.
var polaVM = []string{
	"vmware", "virtualbox", "vbox", "innotek", "qemu", "kvm", "xen",
	"parallels", "bochs", "bhyve", "virtual machine", "hyper-v", "proxmox",
}

func cocokVM(teks string) (bool, string) {
	t := strings.ToLower(teks)
	for _, p := range polaVM {
		if strings.Contains(t, p) {
			return true, strings.TrimSpace(teks)
		}
	}
	return false, ""
}

// Jaringan mengembalikan alamat IPv4 utama komputer (antarmuka aktif bukan
// loopback). Kosong bila tidak ada jaringan.
func Jaringan() (ip string, nama string) {
	// Alamat sumber rute bawaan (UDP "dial" tidak mengirim paket apa pun),
	// supaya adaptor virtual (Hyper-V, VirtualBox) tidak terpilih.
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		a := c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
		return a, "rute utama"
	}
	daftar, err := net.Interfaces()
	if err != nil {
		return "", ""
	}
	for _, it := range daftar {
		if it.Flags&net.FlagUp == 0 || it.Flags&net.FlagLoopback != 0 {
			continue
		}
		alamat, _ := it.Addrs()
		for _, a := range alamat {
			if n, ok := a.(*net.IPNet); ok {
				if v4 := n.IP.To4(); v4 != nil && !v4.IsLinkLocalUnicast() {
					return v4.String(), it.Name
				}
			}
		}
	}
	return "", ""
}

// InfoWiFi sambungan WiFi saat ini.
type InfoWiFi struct {
	Tersambung  bool
	SSID        string // nama jaringan; kosong bila tidak terbaca
	SSIDTerbaca bool
}
