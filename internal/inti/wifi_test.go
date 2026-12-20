package inti

import (
	"strings"
	"testing"

	"github.com/codeteam22/exambro-pc/internal/sistem"
)

func TestNilaiWiFi(t *testing.T) {
	lab := []string{"WiFi-Lab", "Ruang Guru"}
	kasus := []struct {
		mode   string
		w      sistem.InfoWiFi
		status string
		isi    string
	}{
		{"bebas", sistem.InfoWiFi{Tersambung: true, SSID: "HP Andi", SSIDTerbaca: true}, "ok", "HP Andi"},
		{"kabel", sistem.InfoWiFi{}, "ok", "kabel LAN"},
		{"kabel", sistem.InfoWiFi{Tersambung: true, SSID: "WiFi-Lab", SSIDTerbaca: true}, "gagal", "kabel LAN"},
		{"ssid", sistem.InfoWiFi{}, "ok", "Tidak memakai WiFi"},
		{"ssid", sistem.InfoWiFi{Tersambung: true, SSID: "wifi-lab", SSIDTerbaca: true}, "ok", "diizinkan"},
		{"ssid", sistem.InfoWiFi{Tersambung: true, SSID: "HP Andi", SSIDTerbaca: true}, "gagal", "WiFi-Lab, Ruang Guru"},
		{"ssid", sistem.InfoWiFi{Tersambung: true}, "gagal", "lokasi"},
	}
	for _, k := range kasus {
		st, d := nilaiWiFi(k.mode, lab, k.w)
		if st != k.status || !strings.Contains(d, k.isi) {
			t.Errorf("%s %+v → %s %q", k.mode, k.w, st, d)
		}
	}
}
