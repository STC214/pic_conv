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
	X           int    `json:"x"`
	Y           int    `json:"y"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	HasPosition bool   `json:"hasPosition"`
	SelectedDir string `json:"selectedDir,omitempty"`
}

func loadWindowState() windowState {
	data, err := os.ReadFile(windowStatePath())
	return decodeWindowState(data, err)
}

func decodeWindowState(data []byte, err error) windowState {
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

func saveWindowState(w fyne.Window, selectedDir string) {
	state := captureWindowState(w)
	if !state.validSize() {
		return
	}
	if selectedDir != "" {
		state.SelectedDir = selectedDir
	}

	saveWindowStateToPath(windowStatePath(), state)
}

func saveWindowStateToPath(path string, state windowState) {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		log.Printf("序列化窗口状态失败: %v", err)
		return
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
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
	exeDir, err := exeDirPath()
	if err != nil {
		log.Printf("获取程序目录失败: %v", err)
		return windowStatePathIn(".")
	}
	return windowStatePathIn(exeDir)
}

func windowStatePathIn(dir string) string {
	if dir == "" {
		dir = "."
	}
	return filepath.Join(dir, windowStateFileName)
}

func isValidDirectory(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exeDirPath() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}

	realPath, err := filepath.EvalSymlinks(exePath)
	if err == nil {
		exePath = realPath
	}

	return filepath.Dir(exePath), nil
}
