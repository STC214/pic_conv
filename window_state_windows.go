//go:build windows

package main

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procMoveWindow               = user32.NewProc("MoveWindow")
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

func captureNativeWindowState() (windowState, bool) {
	hwnd := findMainWindowHandle()
	if hwnd == 0 {
		return windowState{}, false
	}

	var r winRect
	ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if ret == 0 {
		return windowState{}, false
	}

	state := windowState{
		X:           int(r.Left),
		Y:           int(r.Top),
		Width:       int(r.Right - r.Left),
		Height:      int(r.Bottom - r.Top),
		HasPosition: true,
	}
	if !state.validSize() {
		return windowState{}, false
	}
	return state, true
}

func restoreNativeWindowStateAsync(state windowState) {
	if !state.validSize() {
		return
	}
	if !state.HasPosition {
		return
	}

	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			hwnd := findMainWindowHandle()
			if hwnd != 0 {
				procMoveWindow.Call(
					hwnd,
					uintptr(int32(state.X)),
					uintptr(int32(state.Y)),
					uintptr(int32(state.Width)),
					uintptr(int32(state.Height)),
					1,
				)
				return
			}
			time.Sleep(80 * time.Millisecond)
		}
	}()
}

func findMainWindowHandle() uintptr {
	targetPID := uint32(os.Getpid())
	var hwndFound uintptr

	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		if visible == 0 {
			return 1
		}

		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != targetPID {
			return 1
		}

		var r winRect
		ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
		if ret == 0 {
			return 1
		}
		if (r.Right-r.Left) < 200 || (r.Bottom-r.Top) < 150 {
			return 1
		}

		hwndFound = hwnd
		return 0
	})

	procEnumWindows.Call(cb, 0)
	return hwndFound
}
