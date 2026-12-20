# go-webview2 v1.0.23 (tambalan exambro-pc)

Salinan github.com/wailsapp/go-webview2 v1.0.23 (lisensi MIT, lihat LICENSE),
dipakai lewat `replace` di go.mod.

Satu perubahan, di `pkg/edge/chromium.go` → `errorCallback`: aslinya memanggil
`os.Exit(1)` untuk galat APA PUN, termasuk galat kecil dari event yang dipanggil
WebView2 (MessageReceived, AcceleratorKeyPressed, ...), sehingga aplikasi ujian
bisa tertutup mendadak (contoh: "The group or resource is not in the correct
state"). Setelah `webview` siap, galat kini hanya dicatat.
