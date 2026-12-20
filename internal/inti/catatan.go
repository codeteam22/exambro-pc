package inti

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"github.com/codeteam22/exambro-pc/internal/versi"
)

// Berkas log di %LOCALAPPDATA%\UjianOnlinePC\log (Linux: ~/.cache/UjianOnlinePC/log):
//   - YYYY-MM-DD.log : semua catatan harian (30 hari terakhir);
//   - error.log      : hanya galat & crash (panic), supaya masalah mudah dicari
//     dan dikirim ke pengembang.
const batasErrorLog = 1 << 20 // 1 MB, lalu diputar ke error.log.1

var (
	polaGalat  = regexp.MustCompile(`(?i)\[webview2\]|galat|gagal|error|panic|tidak dapat|tidak bisa|prasyarat:|rusak`)
	bukanGalat = regexp.MustCompile(`(?i)environment created successfully`)
)

// penulisLog menulis semua baris ke log harian; baris galat juga ke error.log
// (diawali kepala sesi sekali per sesi agar versi aplikasi tercatat).
type penulisLog struct {
	mu        sync.Mutex
	harian    *os.File
	galat     *os.File
	sudahSesi bool
}

func (p *penulisLog) Write(b []byte) (int, error) {
	n, err := p.harian.Write(b)
	if p.galat != nil && polaGalat.Match(b) && !bukanGalat.Match(b) {
		p.mu.Lock()
		p.kepalaSesi()
		_, _ = p.galat.Write(b)
		p.mu.Unlock()
	}
	return n, err
}

func (p *penulisLog) kepalaSesi() {
	if p.sudahSesi {
		return
	}
	p.sudahSesi = true
	_, _ = fmt.Fprintf(p.galat, "\n=== %s · versi %s (%s/%s) ===\n", time.Now().Format("2006-01-02 15:04:05"), versi.Versi, runtime.GOOS, runtime.GOARCH)
}

// siapkanLog menyiapkan log harian + error.log dan mengembalikan foldernya.
// Crash (panic) ikut tertulis di error.log lewat debug.SetCrashOutput.
func siapkanLog(dataDir string) string {
	dir := filepath.Join(dataDir, "log")
	_ = os.MkdirAll(dir, 0o700)
	// simpan log 30 hari terakhir
	if ent, err := os.ReadDir(dir); err == nil {
		batas := time.Now().AddDate(0, 0, -30)
		for _, e := range ent {
			if info, err := e.Info(); err == nil && info.ModTime().Before(batas) {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	harian, err := os.OpenFile(filepath.Join(dir, time.Now().Format("2006-01-02")+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return dir
	}
	jalur := filepath.Join(dir, "error.log")
	if info, err := os.Stat(jalur); err == nil && info.Size() > batasErrorLog {
		_ = os.Rename(jalur, jalur+".1")
	}
	p := &penulisLog{harian: harian}
	if g, err := os.OpenFile(jalur, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		p.galat = g
		if err := debug.SetCrashOutput(g, debug.CrashOptions{}); err != nil {
			log.Printf("crash output: %v", err)
		}
	}
	log.SetOutput(p)
	return dir
}
