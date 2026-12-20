// Ujian Online PC — exam browser (exambro) untuk Windows & Linux.
//
// Lihat README.md untuk cara build, konfigurasi, dan rilis pembaruan.
package main

import (
	"log"
	"os"
	"runtime"

	"github.com/codeteam22/exambro-pc/internal/inti"
	"github.com/codeteam22/exambro-pc/internal/jendela"
)

// Jendela & mesin peramban wajib dijalankan di satu thread OS yang sama.
func init() { runtime.LockOSThread() }

func main() {
	defer func() {
		if r := recover(); r != nil {
			// Jangan tinggalkan Task Manager dsb. dalam keadaan mati.
			jendela.Pulihkan()
			log.Printf("PANIK: %v", r)
			panic(r)
		}
	}()
	os.Exit(inti.Jalankan())
}
