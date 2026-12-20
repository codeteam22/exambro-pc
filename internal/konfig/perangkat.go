package konfig

import (
	"slices"
	"strings"
)

// PerangkatServer setelan "Exambro PC" dari server CBT Ujian Online: kunci
// pc_* di apk.setelan /api/app-mode/check (Laravel & Go meneruskan JSON
// setelan apa adanya). Atur=false (atau server lama tanpa kunci ini) =
// server tidak mengatur; pengawas mengatur manual di Pengaturan.
type PerangkatServer struct {
	Atur             bool     `json:"pc_atur"`
	IzinkanSuara     *bool    `json:"pc_izinkan_suara,omitempty"`
	IzinkanMikrofon  *bool    `json:"pc_izinkan_mikrofon,omitempty"`
	IzinkanBluetooth *bool    `json:"pc_izinkan_bluetooth,omitempty"`
	ModeWiFi         *string  `json:"pc_mode_wifi,omitempty"`
	WiFiDiizinkan    []string `json:"pc_wifi_diizinkan,omitempty"`
	SuaraKeluar      *bool    `json:"pc_suara_keluar,omitempty"`
	VolumeKeluar     *int     `json:"pc_volume_keluar,omitempty"`
}

// TerapkanPerangkat menerapkan setelan perangkat dari server host ke k dan
// mengembalikan true bila k berubah. p nil = server tidak terjangkau / bukan
// CBT Ujian Online: tidak ada yang berubah. Server berhenti mengatur
// (Atur=false) = nilai terakhir dipertahankan, pengawas kembali mengatur manual.
func (k *Konfig) TerapkanPerangkat(host string, p *PerangkatServer) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if p == nil || host == "" {
		return false
	}
	lama := *k
	lama.WiFiDiizinkan = slices.Clone(k.WiFiDiizinkan)
	if !p.Atur {
		if k.PerangkatDariServer == host {
			k.PerangkatDariServer = ""
		}
		return k.PerangkatDariServer != lama.PerangkatDariServer
	}
	salinBool := func(tujuan *bool, dari *bool) {
		if dari != nil {
			*tujuan = *dari
		}
	}
	salinBool(&k.IzinkanSuara, p.IzinkanSuara)
	salinBool(&k.IzinkanMikrofon, p.IzinkanMikrofon)
	salinBool(&k.IzinkanBluetooth, p.IzinkanBluetooth)
	salinBool(&k.SuaraKeluar, p.SuaraKeluar)
	if p.ModeWiFi != nil {
		k.ModeWiFi = *p.ModeWiFi
	}
	if p.WiFiDiizinkan != nil {
		k.WiFiDiizinkan = slices.Clone(p.WiFiDiizinkan)
	}
	if p.VolumeKeluar != nil {
		k.VolumeKeluar = *p.VolumeKeluar
	}
	k.PerangkatDariServer = host
	k.rapikanPerangkat()
	// Mode "hanya WiFi tertentu" tanpa daftar akan menolak semua WiFi; server
	// sudah menolaknya saat disimpan, ini hanya jaring pengaman.
	if k.ModeWiFi == "ssid" && len(k.WiFiDiizinkan) == 0 {
		k.ModeWiFi = "kabel"
	}
	return !k.perangkatSama(&lama)
}

// SalinPerangkat menyalin semua izin perangkat & suara dari dari ke k.
func (k *Konfig) SalinPerangkat(dari *Konfig) {
	k.IzinkanSuara, k.IzinkanMikrofon, k.IzinkanBluetooth = dari.IzinkanSuara, dari.IzinkanMikrofon, dari.IzinkanBluetooth
	k.ModeWiFi, k.WiFiDiizinkan = dari.ModeWiFi, slices.Clone(dari.WiFiDiizinkan)
	k.SuaraKeluar, k.VolumeKeluar = dari.SuaraKeluar, dari.VolumeKeluar
}

func (k *Konfig) perangkatSama(b *Konfig) bool {
	return k.IzinkanSuara == b.IzinkanSuara && k.IzinkanMikrofon == b.IzinkanMikrofon &&
		k.IzinkanBluetooth == b.IzinkanBluetooth && k.ModeWiFi == b.ModeWiFi &&
		slices.Equal(k.WiFiDiizinkan, b.WiFiDiizinkan) && k.SuaraKeluar == b.SuaraKeluar &&
		k.VolumeKeluar == b.VolumeKeluar && k.PerangkatDariServer == b.PerangkatDariServer
}

// rapikanPerangkat memvalidasi izin WiFi & volume bunyi keluar.
func (k *Konfig) rapikanPerangkat() {
	if !slices.Contains(DaftarModeWiFi, k.ModeWiFi) {
		k.ModeWiFi = DaftarModeWiFi[0]
	}
	ssid := []string{}
	for _, s := range k.WiFiDiizinkan {
		if s = strings.TrimSpace(s); s != "" && len(s) <= 32 && !slices.Contains(ssid, s) && len(ssid) < 20 {
			ssid = append(ssid, s)
		}
	}
	k.WiFiDiizinkan = ssid
	k.VolumeKeluar = max(1, min(100, k.VolumeKeluar))
	k.PerangkatDariServer = strings.ToLower(strings.TrimSpace(k.PerangkatDariServer))
}
