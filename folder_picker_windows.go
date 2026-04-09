//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"golang.org/x/sys/windows"
)

const (
	coinitApartmentThreaded = 0x2
	coinitDisableOle1Dde    = 0x4
	clsctxInprocServer      = 0x1

	fosPickFolders     = 0x20
	fosForceFilesystem = 0x40
	fosPathMustExist   = 0x800

	sigdnFileSysPath = 0x80058000

	hresultCancelled = 0x800704C7
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	ole32   = syscall.NewLazyDLL("ole32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")

	procCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	procCoUninitialize              = ole32.NewProc("CoUninitialize")
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree               = ole32.NewProc("CoTaskMemFree")
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")

	clsidFileOpenDialog = guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem       = guid{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

type fileOpenDialog struct {
	lpVtbl *fileOpenDialogVtbl
}

type fileOpenDialogVtbl struct {
	QueryInterface      uintptr
	AddRef              uintptr
	Release             uintptr
	Show                uintptr
	SetFileTypes        uintptr
	SetFileTypeIndex    uintptr
	GetFileTypeIndex    uintptr
	Advise              uintptr
	Unadvise            uintptr
	SetOptions          uintptr
	GetOptions          uintptr
	SetDefaultFolder    uintptr
	SetFolder           uintptr
	GetFolder           uintptr
	GetCurrentSelection uintptr
	SetFileName         uintptr
	GetFileName         uintptr
	SetTitle            uintptr
	SetOkButtonLabel    uintptr
	SetFileNameLabel    uintptr
	GetResult           uintptr
	AddPlace            uintptr
	SetDefaultExtension uintptr
	Close               uintptr
	SetClientGuid       uintptr
	ClearClientData     uintptr
	SetFilter           uintptr
	GetResults          uintptr
	GetSelectedItems    uintptr
}

type shellItem struct {
	lpVtbl *shellItemVtbl
}

type shellItemVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
	BindToHandler  uintptr
	GetParent      uintptr
	GetDisplayName uintptr
	GetAttributes  uintptr
	Compare        uintptr
}

func showFolderPicker(w fyne.Window, initialDir string, onDone func(string, error)) {
	path, selected, err := pickFolderWindows(w, initialDir)
	if err != nil {
		onDone("", err)
		return
	}
	if !selected {
		onDone("", nil)
		return
	}
	onDone(path, nil)
}

func pickFolderWindows(w fyne.Window, initialDir string) (string, bool, error) {
	needsUninit, err := coInitialize()
	if err != nil {
		return "", false, err
	}
	if needsUninit {
		defer procCoUninitialize.Call()
	}

	dialog, err := createFileOpenDialog()
	if err != nil {
		return "", false, err
	}
	defer dialog.Release()

	if isValidDirectory(initialDir) {
		if item, err := shellItemFromPath(initialDir); err == nil && item != nil {
			_ = dialog.SetFolder(item)
			_ = dialog.SetDefaultFolder(item)
			item.Release()
		}
	}

	_ = dialog.SetTitle("选择目录")

	if hr := dialog.SetOptions(fosPickFolders | fosForceFilesystem | fosPathMustExist); failed(hr) {
		return "", false, fmt.Errorf("set folder dialog options failed: 0x%X", uint32(hr))
	}

	hwnd := windowHandle(w)
	if hr := dialog.Show(hwnd); isCancelled(hr) {
		return "", false, nil
	} else if failed(hr) {
		return "", false, fmt.Errorf("show folder dialog failed: 0x%X", uint32(hr))
	}

	var selectedItem *shellItem
	if hr := dialog.GetResult(&selectedItem); isCancelled(hr) {
		return "", false, nil
	} else if failed(hr) {
		return "", false, fmt.Errorf("get folder dialog result failed: 0x%X", uint32(hr))
	}
	defer selectedItem.Release()

	path, err := selectedItem.displayName(sigdnFileSysPath)
	if err != nil {
		return "", false, err
	}
	if path == "" {
		return "", false, nil
	}
	return filepath.Clean(path), true, nil
}

func windowHandle(w fyne.Window) uintptr {
	native, ok := w.(driver.NativeWindow)
	if !ok {
		return 0
	}

	for i := 0; i < 10; i++ {
		var hwnd uintptr
		native.RunNative(func(context any) {
			if ctx, ok := context.(driver.WindowsWindowContext); ok {
				hwnd = ctx.HWND
			}
		})
		if hwnd != 0 {
			return hwnd
		}
		time.Sleep(25 * time.Millisecond)
	}
	return 0
}

func coInitialize() (bool, error) {
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOle1Dde)
	switch uint32(hr) {
	case 0, 1:
		return true, nil
	case 0x80010106:
		return false, nil
	default:
		return false, fmt.Errorf("CoInitializeEx failed: 0x%X", uint32(hr))
	}
}

func createFileOpenDialog() (*fileOpenDialog, error) {
	var dialog *fileOpenDialog
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
		uintptr(unsafe.Pointer(&dialog)),
	)
	if failed(hr) {
		return nil, fmt.Errorf("CoCreateInstance failed: 0x%X", uint32(hr))
	}
	if dialog == nil {
		return nil, fmt.Errorf("CoCreateInstance returned nil dialog")
	}
	return dialog, nil
}

func shellItemFromPath(path string) (*shellItem, error) {
	if !isValidDirectory(path) {
		return nil, nil
	}

	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	var item *shellItem
	hr, _, _ := procSHCreateItemFromParsingName.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		uintptr(unsafe.Pointer(&iidIShellItem)),
		uintptr(unsafe.Pointer(&item)),
	)
	if failed(hr) {
		return nil, fmt.Errorf("SHCreateItemFromParsingName failed: 0x%X", uint32(hr))
	}
	return item, nil
}

func (d *fileOpenDialog) Release() {
	if d == nil || d.lpVtbl == nil {
		return
	}
	syscall.Syscall(d.lpVtbl.Release, 1, uintptr(unsafe.Pointer(d)), 0, 0)
}

func (d *fileOpenDialog) Show(hwnd uintptr) uintptr {
	ret, _, _ := syscall.Syscall(d.lpVtbl.Show, 2, uintptr(unsafe.Pointer(d)), hwnd, 0)
	return ret
}

func (d *fileOpenDialog) SetOptions(options uint32) uintptr {
	ret, _, _ := syscall.Syscall(d.lpVtbl.SetOptions, 2, uintptr(unsafe.Pointer(d)), uintptr(options), 0)
	return ret
}

func (d *fileOpenDialog) SetTitle(title string) uintptr {
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0x80070057
	}
	ret, _, _ := syscall.Syscall(d.lpVtbl.SetTitle, 2, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(titlePtr)), 0)
	return ret
}

func (d *fileOpenDialog) SetFolder(item *shellItem) uintptr {
	ret, _, _ := syscall.Syscall(d.lpVtbl.SetFolder, 2, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(item)), 0)
	return ret
}

func (d *fileOpenDialog) SetDefaultFolder(item *shellItem) uintptr {
	ret, _, _ := syscall.Syscall(d.lpVtbl.SetDefaultFolder, 2, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(item)), 0)
	return ret
}

func (d *fileOpenDialog) GetResult(item **shellItem) uintptr {
	ret, _, _ := syscall.Syscall(d.lpVtbl.GetResult, 2, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(item)), 0)
	return ret
}

func (s *shellItem) Release() {
	if s == nil || s.lpVtbl == nil {
		return
	}
	syscall.Syscall(s.lpVtbl.Release, 1, uintptr(unsafe.Pointer(s)), 0, 0)
}

func (s *shellItem) displayName(sigDN uint32) (string, error) {
	var name *uint16
	ret, _, _ := syscall.Syscall(s.lpVtbl.GetDisplayName, 3, uintptr(unsafe.Pointer(s)), uintptr(sigDN), uintptr(unsafe.Pointer(&name)))
	if failed(ret) {
		return "", fmt.Errorf("GetDisplayName failed: 0x%X", uint32(ret))
	}
	if name == nil {
		return "", nil
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	return windows.UTF16PtrToString(name), nil
}

func failed(hr uintptr) bool {
	return int32(hr) < 0
}

func isCancelled(hr uintptr) bool {
	return uint32(hr) == hresultCancelled
}
