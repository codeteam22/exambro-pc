//go:build linux

package jendela

import (
	"context"
	"errors"
)

// FolderMesinTetap: Linux selalu memakai WebKitGTK dari sistem.
func FolderMesinTetap() string { return "" }

// PasangMesin: di Linux dipasang lewat pengelola paket.
func PasangMesin(context.Context) error {
	return errors.New("pasang lewat terminal: sudo apt install libwebkit2gtk-4.1-0")
}
