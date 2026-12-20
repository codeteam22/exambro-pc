// Package aset menyimpan halaman lokal (beranda, galat) dan skrip yang
// disuntikkan ke setiap halaman ujian. Semuanya ditanam di dalam binary.
package aset

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed web
var berkas embed.FS

// Web sistem berkas halaman lokal.
func Web() fs.FS {
	sub, _ := fs.Sub(berkas, "web")
	return sub
}

// SkripSuntik mengembalikan inject.js dengan nilai-nilai yang sudah diisi.
func SkripSuntik(ganti map[string]string) string {
	b, _ := berkas.ReadFile("web/inject.js")
	s := string(b)
	for k, v := range ganti {
		s = strings.ReplaceAll(s, "{{"+k+"}}", v)
	}
	return s
}

// Penangan HTTP untuk server lokal 127.0.0.1.
func Penangan() http.Handler {
	fsrv := http.FileServer(http.FS(Web()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'none'")
		switch r.URL.Path {
		case "/":
			r.URL.Path = "/beranda.html"
		case "/galat":
			r.URL.Path = "/galat.html"
		}
		if r.URL.Path == "/inject.js" {
			http.NotFound(w, r)
			return
		}
		fsrv.ServeHTTP(w, r)
	})
}
