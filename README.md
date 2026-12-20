# Ujian Online PC — Exam Browser (Go)

Aplikasi *exam browser* (exambro) gratis dari **CODETEAM** untuk komputer **Windows 10/11** (utama) dan **Linux**.

**Unduh:** [Rilis terbaru](https://github.com/codeteam22/exambro-pc/releases/latest) — `UjianOnline_windows_amd64.exe` (Windows 64-bit),
`UjianOnline_windows_386.exe` (Windows 32-bit), `UjianOnline_linux_amd64` (Linux),
`UjianOnline-offline-v….zip` (paket pembaruan untuk lab tanpa internet).

Siswa hanya bisa membuka situs ujian yang diizinkan; komputer dikunci selama ujian;
pelanggaran dicatat; aplikasi memperbarui dirinya sendiri dari **rilis GitHub publik**.

## Fitur

| Kelompok | Fitur |
|---|---|
| Alur siswa | 3 tahap seperti ujian berbasis komputer pemerintah: **1. Pemeriksaan perangkat** (OS, mesin peramban, prosesor, RAM, ruang disk, jaringan, jam komputer vs jam server, resolusi layar, monitor, daya/baterai, webcam, Bluetooth, WiFi, remote desktop, mesin virtual, hak akses, aplikasi terlarang) → **2. Tata tertib** (wajib disetujui) → **3. Masuk ujian** (pilih server + tes koneksi). Nomor komputer & IP tampil di pojok kanan atas |
| Server CBT Ujian Online | Tombol **Cek** di Pengaturan → Server ujian mendeteksi server CBT Ujian Online (`/api/app-mode/check`) lalu **langsung mengisi** alamat login (`/cbtexam`), nama aplikasi, nama sekolah, nama ujian, logo, pengumuman, baterai minimum dari setelan *Aplikasi Android* di server · **izin perangkat & suara** bila admin menyalakan *Exambro PC → Atur dari server* · **kode keluar** yang diatur admin dipakai juga di PC (diperbarui tiap ujian dimulai) · status Proteksi Exambro (User-Agent diterima/ditolak) |
| Server | `https://` maupun `http://`; alamat tanpa awalan dicoba HTTPS dulu lalu HTTP · opsi terima sertifikat HTTPS buatan sendiri (server LAN self-signed) |
| Webcam | Mati / Izinkan (web ujian boleh pakai kamera) / **Wajib (pengawasan)**: webcam diperiksa sebelum ujian, video tampil di pojok layar selama ujian, webcam dicabut atau lensa ditutup → pelanggaran |
| Perangkat & suara | Pengaturan → **Perangkat & suara**: **Izinkan suara halaman ujian** (mati = halaman ujian dibisukan selama ujian) · **Izinkan mikrofon** (terpisah dari webcam) · **Izinkan Bluetooth** (mati = ujian tidak bisa dimulai bila Bluetooth menyala; menyalakannya saat ujian = pelanggaran) · **WiFi**: Bebas / **Wajib kabel LAN** (tersambung WiFi = ditolak) / **Hanya WiFi tertentu** (daftar nama WiFi; kabel LAN tetap boleh). Di Windows 11 terbaru nama WiFi baru terbaca bila *Izinkan aplikasi desktop mengakses lokasi* dinyalakan · **Diatur dari server CBT Ujian Online**: admin web (Ujian → Aplikasi Android → *Exambro PC*) menyalakan *Atur dari server*, lalu semua PC yang memakai server itu mengikuti izin di sana (diperbarui setiap pemeriksaan perangkat & sebelum ujian dimulai; di PC bagian ini terkunci). Server lama atau *Atur dari server* mati = diatur manual di tiap PC |
| Keluar aplikasi | Menutup aplikasi **selalu dikonfirmasi** (tombol Tutup aplikasi, Alt+F4/tombol jendela di beranda, `ExamBro.keluar()`) · **bunyi keluar aplikasi** (bisa dimatikan) dengan **volume** 1–100% dan tombol *Uji bunyi*, sebagai tanda bagi pengawas |
| Monitor & layar | Ukuran layar bebas (tampilan responsif, tidak ada batas resolusi) · **Izinkan 2 monitor atau lebih**: monitor tambahan digelapkan selama ujian · bila mati (bawaan), monitor kedua wajib dilepas dan memasangnya saat ujian = pelanggaran |
| Tangkapan layar | **Izinkan tangkapan layar** bisa dinyalakan/dimatikan pengawas: Mati (bawaan) = PrintScreen diblokir, alat screenshot ditutup, layar ujian hitam di rekaman · Nyala = PrintScreen, Snipping Tool, Lightshot dsb. boleh dipakai |
| Cadangan pengaturan | Ekspor semua pengaturan ke berkas `.json` dan impor kembali (di PC lain, atau setelah pasang ulang) |
| Penguncian (Windows) | Layar penuh & selalu di atas · blokir tombol Windows, Alt+Tab, Alt+F4, Alt+Esc, Ctrl+Esc, Ctrl+Shift+Esc, PrintScreen (kecuali tangkapan layar diizinkan), tombol media · **jendela tidak bisa di-screenshot/direkam** (`WDA_EXCLUDEFROMCAPTURE` sejak aplikasi dibuka, kecuali diizinkan) · penjaga fokus (jendela lain langsung direbut kembali) · pintasan Sticky/Filter/Toggle Keys dimatikan · clipboard dikosongkan · opsional blokir salin-tempel |
| Penguncian (Windows + admin) | Task Manager, Kunci layar, Ganti sandi, Keluar akun di layar **Ctrl+Alt+Del** dimatikan (kebijakan HKCU) |
| Peramban | Hanya domain server (+ subdomain) & domain tambahan · tidak ada jendela popup kedua · unduhan diblokir · klik kanan, DevTools, Ctrl+P/F/U/S dimatikan · skema `file:`, `ms-settings:`, `mailto:` dll. diblokir · cookie sesi siswa sebelumnya dihapus saat dibuka |
| Pelanggaran | Pindah jendela, monitor tambahan, aplikasi terlarang dibuka → dicatat + notifikasi; setelah *N* pelanggaran layar dikunci, butuh **sandi pengawas** |
| Aplikasi terlarang | Dipantau **sejak beranda** (notifikasi langsung), ditutup paksa saat ujian dimulai; bila tidak bisa ditutup (misal RustDesk/AnyDesk sebagai layanan) ujian tidak bisa dimulai · AnyDesk, TeamViewer, RustDesk, OBS, Bandicam, ShareX, Snipping Tool, Discord, Zoom, WhatsApp, Telegram, Task Manager, ChatGPT, dll. → ditutup paksa (daftar bisa diubah) |
| Sandi | **Sandi pengawas** = membuka Pengaturan · **keluar ujian & buka layar terkunci** = kode keluar dari server CBT Ujian Online (bila ada) → selain itu **sandi keluar ujian** exambro → bila belum dibuat, sandi pengawas · **sandi darurat** selalu diterima (bawaannya tertulis di Pengaturan → Sandi, segera ganti) · PBKDF2/bcrypt, batas 5x salah lalu jeda 60 dtk |
| Tema | 4 tema di Pengaturan → **Tampilan**, berlaku di beranda, pengaturan, bilah ujian, dan halaman gangguan: **Biru Dinas** (navy & emas, bawaan) · **Zamrud Malam** (gelap, zamrud & sampanye) · **Marun Keraton** (marun & emas mawar) · **Warna Sekolah** (warna utama & aksen pilihan sendiri, latar terang/gelap; warna yang terlalu terang disesuaikan otomatis supaya tulisan tetap terbaca). Tombol **Cek** server CBT Ujian Online ikut mengambil warna aplikasi Android sebagai warna utama |
| Pola kepala | Guilloche (bawaan) · Kawung · Parang · Titik · Garis · Polos, warnanya mengikuti aksen tema |
| Tampilan sekolah | **Logo sekolah** (unggah PNG/JPG, dikecilkan otomatis) di samping nama ujian · nama ujian · pengumuman di beranda · semuanya ikut **cadangan pengaturan** |
| Layar ujian | Bilah kecil: jam, baterai, muat ulang, **Beranda (dengan konfirmasi)**, keluar |
| Pembaruan | Dari GitHub Releases (`releases/latest/download`, tidak kena batas API 60/jam) · **tanpa internet: Pasang dari berkas** `UjianOnline-offline-v….zip` · SHA-256 + tanda tangan **ed25519** · versi lama ditolak · versi minimum (update wajib) · ganti diri + buka ulang otomatis |
| Pemasangan | **Pasang di komputer** (Windows): salin dari flashdisk/Unduhan ke `C:\UjianOnline` beserta pengaturan & sandi, izin pembaruan untuk semua akun Windows, pintasan Desktop & menu Start |
| Lain-lain | Log di `%LOCALAPPDATA%\UjianOnlinePC\log`: `error.log` (hanya galat & crash, kirim ini ke pengembang bila ada masalah) + log harian `YYYY-MM-DD.log` · tombol **Buka folder log** di Pengaturan → Lanjutan · pemulihan otomatis bila aplikasi mati mendadak · instance tunggal · halaman galat dengan coba-ulang otomatis · User-Agent bisa dipilih: `UjianOnlinePC/<versi>`, `Exambro`, `exambro`, `cbt-`, `safeexambrowser`, `seb`, `edu.exam.seb`, `cbtredis` (boleh lebih dari satu; bawaan `UjianOnlinePC exambro`) · mode pengembang bisa dimatikan tanpa buka ulang |

## Pemakaian di sekolah

1. Unduh `UjianOnline_windows_amd64.exe` (atau `_386` untuk Windows 32-bit), simpan ke flashdisk sebagai
   `UjianOnline.exe`, lalu jalankan.
2. Buka **Pengaturan pengawas** (kanan bawah) → buat **sandi pengawas**, isi **Server ujian**,
   atur **Keamanan**, **Webcam**, **Perangkat & suara**, dan **Tampilan** → **Simpan pengaturan**. `config.json` tersimpan di flashdisk.
3. Di setiap PC lab: jalankan `UjianOnline.exe` dari flashdisk → **Pengaturan pengawas → Pasang di komputer →
   Pasang ke komputer ini**. Aplikasi + pengaturan + sandi disalin ke `C:\UjianOnline`, pintasan dibuat di
   Desktop & menu Start, lalu aplikasi terbuka dari sana. Flashdisk boleh dicabut.
   Cara lain: **Cadangan pengaturan → Ekspor**, lalu **Impor** di PC lain.
4. Siswa menjalankan 3 tahap: pemeriksaan perangkat → setujui tata tertib → pilih server → **MULAI UJIAN**.
   Untuk keluar sebelum selesai, pengawas memasukkan **sandi keluar ujian** (tombol ⏻ di bilah kecil kanan bawah).

Berkas cadangan (`pengaturan-<sekolah>-<tanggal>.json`) boleh disunting dengan Notepad sebelum diimpor
(berbeda dengan `config.json` yang disegel). Hash sandi pengawas ikut tersimpan bila dicentang.

> `config.json` disegel (HMAC). Bila siswa mengeditnya dengan Notepad, aplikasi mendeteksinya,
> menyimpan file itu sebagai `config.json.rusak`, dan kembali ke pengaturan bawaan (wajib atur sandi lagi).
> `config.json.rusak` hanya barang bukti/cadangan — boleh dihapus. Pulihkan pengaturan dengan **Impor** berkas cadangan.

**Penguncian penuh** butuh hak Administrator: centang *Minta hak Administrator saat dibuka* di Pengaturan
(muncul UAC sekali tiap dibuka). Tanpa admin, Windows tidak mengizinkan aplikasi mematikan Task Manager
di layar Ctrl+Alt+Del — Task Manager tetap ditutup paksa oleh pemantau proses dan dicatat sebagai pelanggaran.

Mesin peramban: **Chromium** lewat Microsoft Edge WebView2 (sudah ada di Windows 11 dan hampir semua Windows 10,
diperbarui otomatis oleh Microsoft). Bila belum terpasang, aplikasi menawarkan **pasang otomatis** (unduh ±2 MB
lalu memasang diam-diam). Untuk lab **tanpa internet**, taruh *WebView2 Fixed Version Runtime* (unduh dari
situs Microsoft, ekstrak) di folder `runtime\` di samping `UjianOnline.exe` — aplikasi memakainya lebih dulu;
memperbaruinya cukup dengan mengganti isi folder itu. Linux: `sudo apt install libwebkit2gtk-4.1-0`.

### Opsi baris perintah

| Opsi | Fungsi |
|---|---|
| `--mulai=URL` | Langsung masuk ujian setelah pemeriksaan lolos (untuk shortcut lab) |
| `--pulihkan` | Kembalikan Task Manager dsb. secara manual (biasanya tidak perlu, sudah otomatis) |
| `--versi` | Tampilkan versi |

## Integrasi dengan web ujian (JavaScript)

Skrip berikut tersedia di setiap halaman ujian:

```js
if (window.ExamBro) {
  ExamBro.versi;     // "1.2.0"
  ExamBro.platform;  // "windows" | "linux"
  ExamBro.keluar();  // tutup aplikasi setelah konfirmasi (tanpa sandi bila "Web ujian boleh menutup aplikasi" dicentang)
}
// pelanggaran yang terdeteksi aplikasi
addEventListener('exambro:pelanggaran', (e) => {
  console.log(e.detail); // { jenis: 'fokus'|'monitor'|'aplikasi'|'kamera', jumlah, maks, pesan }
});
```

Di sisi server, wajibkan exambro dengan memeriksa User-Agent mengandung penanda tertentu, misal `UjianOnlinePC/`.
Penanda dipilih di Pengaturan → Lanjutan → *Penanda aplikasi (User-Agent)*: `UjianOnlinePC` (diberi nomor versi),
`Exambro`, `exambro`, `cbt-`, `safeexambrowser`, `seb`, `edu.exam.seb`, `cbtredis`, atau teks sendiri — pisahkan dengan spasi.

## Pembaruan otomatis dari GitHub

Repo pembaruan sudah **tertanam di aplikasi**: `codeteam22/exambro-pc`
(`internal/versi/versi.go`). Aplikasi memeriksa
`https://github.com/codeteam22/exambro-pc/releases/latest/download/versi.json` saat dibuka.
Bila ada versi lebih baru, beranda menampilkan tombol **Perbarui sekarang**; bila versi terpasang
di bawah `minimum`, pembaruan **dipasang otomatis** dan ujian tidak bisa dimulai sebelum diperbarui.

### Kunci rilis (sudah disiapkan)

- Kunci **publik** ed25519 ada di `internal/versi/kunci_publik.txt` (ikut di-commit).
- Secret repo: `KUNCI_RAHASIA_PEMBARUAN` (menandatangani `versi.json`) dan `KUNCI_SEGEL` (segel `config.json`).
  Salinannya disimpan di folder `exambro-pc-RAHASIA` di luar repo — **simpan cadangannya, jangan dibagikan**.
  Kunci rahasia hilang = aplikasi terpasang tidak menerima update lagi; kunci segel diganti = semua
  `config.json` sekolah direset.
- (Opsional) variable `VERSI_MINIMUM`, misal `1.0.0`: versi di bawahnya wajib update sebelum ujian.

### Merilis versi baru

```bash
git tag -a v1.2.0 -m "Perbaikan deteksi monitor"
git push origin v1.2.0
```

Workflow `.github/workflows/rilis.yml` otomatis: build Windows (amd64 + 386) & Linux, membuat
`versi.json` + `versi.json.sig`, lalu menerbitkan GitHub Release. Pesan tag menjadi catatan rilis
yang tampil di beranda. Repo tujuan pembaruan otomatis diisi dari nama repo GitHub saat build.

### Lab tanpa internet (pasang dari berkas)

1. Di komputer yang ada internet, buka [rilis terbaru](https://github.com/codeteam22/exambro-pc/releases/latest)
   dan unduh **`UjianOnline-offline-v….zip`** (berisi aplikasi Windows 64/32-bit, Linux, `versi.json`
   bertanda tangan, dan panduan `BACA-SAYA.txt`).
2. Salin zip ke flashdisk / folder bersama. **Jangan diekstrak.**
3. Di tiap PC: **Pengaturan pengawas → Pembaruan → Pasang dari berkas…** → pilih zip.
   Aplikasi memeriksa tanda tangan & SHA-256, menolak berkas yang diubah atau versi yang lebih lama,
   lalu terbuka ulang dengan versi baru. Pengaturan dan sandi tetap.

### Tanda tangan digital (SmartScreen & antivirus)

Exe tanpa tanda tangan digital memicu peringatan *"Windows protected your PC"* dan kadang dicurigai
antivirus (exambro memang memblokir keyboard dan menutup aplikasi lain). Workflow sudah siap
menandatangani otomatis lewat **SignPath Foundation** (gratis untuk proyek open-source):

1. Repo sudah berlisensi MIT ([LICENSE](LICENSE)) dan memuat *Code signing policy* di bawah. Daftarkan
   proyek di <https://signpath.org> (formulir *Apply*), memakai akun GitHub pemilik repo.
2. Setelah disetujui, isi secret `SIGNPATH_API_TOKEN` dan variable `SIGNPATH_ORGANIZATION_ID`,
   `SIGNPATH_PROJECT_SLUG`, `SIGNPATH_SIGNING_POLICY_SLUG` di repo GitHub.
3. Rilis berikutnya otomatis bertanda tangan (SHA-256 di `versi.json` dihitung dari exe yang sudah ditandatangani).

Sementara belum bertanda tangan: di layar SmartScreen pilih **More info → Run anyway** (cukup sekali per PC
bila aplikasi dipasang lewat *Pasang di komputer*), dan laporkan deteksi palsu antivirus ke
<https://www.microsoft.com/wdsi/filesubmission>.

## Code signing policy

Free code signing on Windows is provided by [SignPath.io](https://about.signpath.io), certificate by
[SignPath Foundation](https://signpath.org) (once the project is approved; until then releases are unsigned).

- Only executables built by the GitHub Actions workflow of this repository (`.github/workflows`) from a
  release tag are submitted for signing. Nothing built on a developer machine is signed.
- Committers and reviewers: members of [codeteam22](https://github.com/codeteam22).
- Approvers: owner of [codeteam22](https://github.com/codeteam22), who approves every signing request
  for a release.

### Privacy policy

This program will not transfer any information to other networked systems unless specifically requested
by the user or the person installing or operating it. In particular, it only connects to:

- the exam servers configured by the exam supervisor (to show the exam and, for CBT Ujian Online servers,
  to read the school's app settings);
- GitHub Releases of this repository (`github.com/codeteam22/exambro-pc/releases`) to check for and download
  updates, or another repository configured by the supervisor;
- Microsoft, only to install the Microsoft Edge WebView2 Runtime when it is missing.

It sends no telemetry, analytics or personal data. Logs stay on the computer
(`%LOCALAPPDATA%\UjianOnlinePC\log`).

## Lisensi

[MIT](LICENSE) © 2026 CODETEAM. Komponen pihak ketiga memakai lisensinya masing-masing
(misalnya `third_party/go-webview2`, MIT).

## Build lokal

```powershell
.\build.ps1 -Versi 1.2.0      # → dist\UjianOnline_windows_amd64.exe & _386.exe
go test ./...
```

Linux (harus dibangun di Linux): `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev` lalu
`./build.sh linux 1.2.0`.

`build.ps1` membaca kunci segel dari `..\exambro-pc-RAHASIA\kunci-segel.txt` bila ada, supaya build lokal
cocok dengan rilis GitHub. Build versi `0.0.0-dev` tetap memeriksa pembaruan (dan akan menawarkan rilis terbaru).

## Batasan yang perlu diketahui

- **Ctrl+Alt+Del** tidak bisa diblokir aplikasi mana pun (fitur keamanan Windows). Yang bisa: mematikan
  pilihan di layarnya (butuh admin) dan mencatat pelanggaran saat siswa kembali.
- Deteksi mesin virtual berbasis informasi BIOS — bisa dikelabui pengguna mahir.
- Segel `config.json` mencegah pengeditan biasa, bukan pengaman kriptografis mutlak: siswa yang punya akses
  penuh ke PC tetap bisa menghapus file (aplikasi lalu menuntut sandi pengawas dibuat ulang).
- Webcam: di Linux, web ujian `http://` tidak bisa memakai webcam (WebKitGTK mewajibkan HTTPS); pratinjau
  pengawasan tetap tampil di beranda. Di Windows, server `http://` harus terdaftar di *Server ujian*.
- Linux: penguncian keyboard memakai *grab* X11; di Wayland sebagian pintasan sistem tetap aktif dan tidak ada
  anti-screenshot. Linux cocok untuk lab yang dikelola, Windows untuk penguncian penuh.
- Bluetooth & WiFi diperiksa dari status radio komputer: dongle/perangkat yang tidak dikenali Windows tidak
  terdeteksi. Hotspot HP yang dinamai sama dengan WiFi sekolah tetap lolos mode *Hanya WiFi tertentu*.

## Struktur

```
main.go                       titik masuk
internal/inti                 alur aplikasi: beranda, ujian, pelanggaran, sandi, pembaruan
internal/jendela              jendela + mesin peramban + penguncian (Windows: Win32/WebView2, Linux: GTK/WebKitGTK)
internal/aset/web             beranda.html, galat.html, inject.js (bilah ujian & API ExamBro)
internal/konfig               config.json bersegel, sandi PBKDF2, daftar domain
internal/pembaruan            cek & pasang pembaruan (GitHub / paket offline zip), SHA-256, ed25519
internal/sistem               proses, VM, remote desktop, instance tunggal, dialog
cmd/rilis                     alat rilis: kunci-baru, buat versi.json + paket offline
winres/                       ikon & manifest Windows
```
