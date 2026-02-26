package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
)

const windowStateFileName = ".pic_conv_window_state.json"

type windowState struct {
	X           int  `json:"x"`
	Y           int  `json:"y"`
	Width       int  `json:"width"`
	Height      int  `json:"height"`
	HasPosition bool `json:"hasPosition"`
}

func loadWindowState() windowState {
	path := windowStatePath()
	data, err := os.ReadFile(path)
	if err != nil {
		return windowState{}
	}

	var state windowState
	if err := json.Unmarshal(data, &state); err != nil {
		log.Printf("解析窗口状态失败: %v", err)
		return windowState{}
	}
	if !state.validSize() {
		return windowState{}
	}
	return state
}

func saveWindowState(w fyne.Window) {
	state := captureWindowState(w)
	if !state.validSize() {
		return
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		log.Printf("序列化窗口状态失败: %v", err)
		return
	}

	if err := os.WriteFile(windowStatePath(), data, 0o644); err != nil {
		log.Printf("保存窗口状态失败: %v", err)
	}
}

func applyWindowState(w fyne.Window, state windowState) {
	if state.validSize() {
		w.Resize(fyne.NewSize(float32(state.Width), float32(state.Height)))
	}
	restoreNativeWindowStateAsync(state)
}

func captureWindowState(w fyne.Window) windowState {
	if native, ok := captureNativeWindowState(); ok && native.validSize() {
		return native
	}

	size := w.Canvas().Size()
	return windowState{
		X:           0,
		Y:           0,
		Width:       int(size.Width),
		Height:      int(size.Height),
		HasPosition: false,
	}
}

func (s windowState) validSize() bool {
	return s.Width >= 300 && s.Height >= 200
}

func windowStatePath() string {
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	return filepath.Join(wd, windowStateFileName)
}
