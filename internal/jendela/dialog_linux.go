//go:build linux

package jendela

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// PilihBerkas membuka dialog berkas lewat zenity/kdialog (tanpa memblokir
// loop GTK). selesai dipanggil di thread UI.
func (j *Jendela) PilihBerkas(d DialogBerkas, selesai func(path string, ok bool)) {
	awal, _ := os.UserHomeDir()
	namaJenis, eks := d.jenis()
	go func() {
		var cmd *exec.Cmd
		if p, err := exec.LookPath("zenity"); err == nil {
			args := []string{"--file-selection", "--title=" + d.Judul, "--file-filter=" + namaJenis + " | *." + eks, "--file-filter=Semua berkas | *"}
			if d.Simpan {
				args = append(args, "--save", "--confirm-overwrite", "--filename="+filepath.Join(awal, d.NamaBawaan))
			} else {
				args = append(args, "--filename="+awal+"/")
			}
			cmd = exec.Command(p, args...)
		} else if p, err := exec.LookPath("kdialog"); err == nil {
			if d.Simpan {
				cmd = exec.Command(p, "--title", d.Judul, "--getsavefilename", filepath.Join(awal, d.NamaBawaan), "*."+eks)
			} else {
				cmd = exec.Command(p, "--title", d.Judul, "--getopenfilename", awal, "*."+eks)
			}
		}
		path, ok := "", false
		if cmd != nil {
			if out, err := cmd.Output(); err == nil {
				path = strings.TrimSpace(string(out))
				ok = path != ""
			}
		}
		j.Kirim(func() { selesai(path, ok) })
	}()
}
