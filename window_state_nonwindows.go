//go:build !windows

package main

func captureNativeWindowState() (windowState, bool) {
	return windowState{}, false
}

func restoreNativeWindowStateAsync(state windowState) {
}
