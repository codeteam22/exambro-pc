package sistem

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Bluetooth membaca rfkill: ada = ada radio Bluetooth, nyala = tidak diblokir.
func Bluetooth() (ada, nyala bool, err error) {
	daftar, err := filepath.Glob("/sys/class/rfkill/rfkill*")
	if err != nil {
		return false, false, err
	}
	for _, d := range daftar {
		jenis, _ := os.ReadFile(filepath.Join(d, "type"))
		if strings.TrimSpace(string(jenis)) != "bluetooth" {
			continue
		}
		ada = true
		lunak, _ := os.ReadFile(filepath.Join(d, "soft"))
		keras, _ := os.ReadFile(filepath.Join(d, "hard"))
		if strings.TrimSpace(string(lunak)) == "0" && strings.TrimSpace(string(keras)) == "0" {
			nyala = true
		}
	}
	return ada, nyala, nil
}

// WiFi: antarmuka nirkabel yang aktif; SSID dari iwgetid atau nmcli bila ada.
func WiFi() InfoWiFi {
	var w InfoWiFi
	daftar, _ := filepath.Glob("/sys/class/net/*/wireless")
	for _, d := range daftar {
		ant := filepath.Dir(d)
		st, _ := os.ReadFile(filepath.Join(ant, "operstate"))
		if strings.TrimSpace(string(st)) == "up" {
			w.Tersambung = true
		}
	}
	if !w.Tersambung {
		return w
	}
	jalankan := func(nama string, arg ...string) string {
		ctx, batal := context.WithTimeout(context.Background(), 2*time.Second)
		defer batal()
		out, err := exec.CommandContext(ctx, nama, arg...).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	if s := jalankan("iwgetid", "-r"); s != "" {
		w.SSID = s
	} else {
		for _, baris := range strings.Split(jalankan("nmcli", "-t", "-f", "active,ssid", "dev", "wifi"), "\n") {
			if s, ok := strings.CutPrefix(baris, "yes:"); ok && s != "" {
				w.SSID = s
				break
			}
		}
	}
	w.SSIDTerbaca = w.SSID != ""
	return w
}
