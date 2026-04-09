//go:build !windows

package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
)

func showFolderPicker(w fyne.Window, initialDir string, onDone func(string, error)) {
	folderDialog := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			onDone("", err)
			return
		}
		if uri == nil {
			onDone("", nil)
			return
		}
		onDone(uri.Path(), nil)
	}, w)
	setFolderDialogLocation(folderDialog, initialDir)
	folderDialog.Show()
}

func setFolderDialogLocation(d *dialog.FileDialog, dir string) {
	if dir == "" {
		return
	}
	uri := storage.NewFileURI(dir)
	lister, err := storage.ListerForURI(uri)
	if err != nil {
		return
	}
	d.SetLocation(lister)
}
