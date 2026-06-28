//go:build windows

package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	clsctxInprocServer = 0x1

	fosNoChangeDir     = 0x8
	fosPickFolders     = 0x20
	fosForceFileSystem = 0x40
	fosPathMustExist   = 0x800
	fosFileMustExist   = 0x1000

	sigdnFileSysPath = 0x80058000

	hresultCanceled = 0x800704C7
	rpcChangedMode  = 0x80010106
)

var (
	ole32                  = syscall.NewLazyDLL("ole32.dll")
	shell32                = syscall.NewLazyDLL("shell32.dll")
	user32                 = syscall.NewLazyDLL("user32.dll")
	coInitializeEx         = ole32.NewProc("CoInitializeEx")
	coUninitialize         = ole32.NewProc("CoUninitialize")
	coCreateInstance       = ole32.NewProc("CoCreateInstance")
	coTaskMemFree          = ole32.NewProc("CoTaskMemFree")
	shCreateItemFromName   = shell32.NewProc("SHCreateItemFromParsingName")
	getForegroundWindow    = user32.NewProc("GetForegroundWindow")
	clsidFileOpenDialog    = syscall.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog     = syscall.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem          = syscall.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
	appPickerFilterName, _ = syscall.UTF16PtrFromString("Programs and scripts")
	appPickerFilterSpec, _ = syscall.UTF16PtrFromString("*.exe;*.lnk;*.ps1;*.bat;*.cmd;*.ahk")
)

type fileOpenDialog struct {
	vtbl *fileOpenDialogVtbl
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
	vtbl *shellItemVtbl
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

type filterSpec struct {
	Name *uint16
	Spec *uint16
}

func PickAppPath(initial string) (string, error) {
	return showOpenDialog(nativePickerConfig{
		title:       "Choose app, shortcut, or script",
		initial:     initial,
		options:     fosFileMustExist,
		fileFilters: []filterSpec{{Name: appPickerFilterName, Spec: appPickerFilterSpec}},
	})
}

func PickFolder(initial string) (string, error) {
	return showOpenDialog(nativePickerConfig{
		title:   "Choose startup folder",
		initial: initial,
		options: fosPickFolders,
	})
}

type nativePickerConfig struct {
	title       string
	initial     string
	options     uint32
	fileFilters []filterSpec
}

func showOpenDialog(config nativePickerConfig) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := coInitializeEx.Call(0, 0x2)
	if failed(hr) && uint32(hr) != rpcChangedMode {
		return "", hresultError("CoInitializeEx", hr)
	}
	initialized := !failed(hr)
	if initialized {
		defer coUninitialize.Call()
	}

	dialog, err := createFileOpenDialog()
	if err != nil {
		return "", err
	}
	defer dialog.release()

	if err := dialog.configure(config); err != nil {
		return "", err
	}

	owner, _, _ := getForegroundWindow.Call()
	hr, _, _ = syscall.SyscallN(dialog.vtbl.Show, uintptr(unsafe.Pointer(dialog)), owner)
	if uint32(hr) == hresultCanceled {
		return "", nil
	}
	if failed(hr) {
		return "", hresultError("IFileOpenDialog.Show", hr)
	}

	item, err := dialog.result()
	if err != nil {
		return "", err
	}
	defer item.release()

	return item.fileSystemPath()
}

func createFileOpenDialog() (*fileOpenDialog, error) {
	var dialog *fileOpenDialog
	hr, _, _ := coCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
		uintptr(unsafe.Pointer(&dialog)),
	)
	if failed(hr) {
		return nil, hresultError("CoCreateInstance(IFileOpenDialog)", hr)
	}
	if dialog == nil {
		return nil, fmt.Errorf("CoCreateInstance(IFileOpenDialog) returned nil")
	}
	return dialog, nil
}

func (d *fileOpenDialog) configure(config nativePickerConfig) error {
	if config.title != "" {
		title, err := syscall.UTF16PtrFromString(config.title)
		if err != nil {
			return err
		}
		if hr, _, _ := syscall.SyscallN(d.vtbl.SetTitle, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(title))); failed(hr) {
			return hresultError("IFileDialog.SetTitle", hr)
		}
	}

	if len(config.fileFilters) > 0 {
		if hr, _, _ := syscall.SyscallN(
			d.vtbl.SetFileTypes,
			uintptr(unsafe.Pointer(d)),
			uintptr(len(config.fileFilters)),
			uintptr(unsafe.Pointer(&config.fileFilters[0])),
		); failed(hr) {
			return hresultError("IFileDialog.SetFileTypes", hr)
		}
	}

	options := uint32(0)
	if hr, _, _ := syscall.SyscallN(d.vtbl.GetOptions, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&options))); failed(hr) {
		return hresultError("IFileDialog.GetOptions", hr)
	}
	options |= fosNoChangeDir | fosForceFileSystem | fosPathMustExist | config.options
	if hr, _, _ := syscall.SyscallN(d.vtbl.SetOptions, uintptr(unsafe.Pointer(d)), uintptr(options)); failed(hr) {
		return hresultError("IFileDialog.SetOptions", hr)
	}

	return d.applyInitialPath(config.initial)
}

func (d *fileOpenDialog) applyInitialPath(initial string) error {
	folder, filename := initialDialogPaths(initial)
	if folder != "" {
		item, err := shellItemFromPath(folder)
		if err == nil {
			hr, _, _ := syscall.SyscallN(d.vtbl.SetFolder, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(item)))
			item.release()
			if failed(hr) {
				return hresultError("IFileDialog.SetFolder", hr)
			}
		}
	}
	if filename != "" {
		value, err := syscall.UTF16PtrFromString(filename)
		if err != nil {
			return err
		}
		if hr, _, _ := syscall.SyscallN(d.vtbl.SetFileName, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(value))); failed(hr) {
			return hresultError("IFileDialog.SetFileName", hr)
		}
	}
	return nil
}

func initialDialogPaths(initial string) (folder string, filename string) {
	initial = normalizePath(initial)
	if initial == "" {
		return "", ""
	}
	info, err := os.Stat(initial)
	if err == nil && info.IsDir() {
		return initial, ""
	}
	if err == nil {
		return filepath.Dir(initial), filepath.Base(initial)
	}
	if dir := filepath.Dir(initial); dir != "." {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, filepath.Base(initial)
		}
	}
	return "", ""
}

func (d *fileOpenDialog) result() (*shellItem, error) {
	var item *shellItem
	hr, _, _ := syscall.SyscallN(d.vtbl.GetResult, uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&item)))
	if failed(hr) {
		return nil, hresultError("IFileDialog.GetResult", hr)
	}
	if item == nil {
		return nil, fmt.Errorf("IFileDialog.GetResult returned nil")
	}
	return item, nil
}

func shellItemFromPath(path string) (*shellItem, error) {
	value, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	var item *shellItem
	hr, _, _ := shCreateItemFromName.Call(
		uintptr(unsafe.Pointer(value)),
		0,
		uintptr(unsafe.Pointer(&iidIShellItem)),
		uintptr(unsafe.Pointer(&item)),
	)
	if failed(hr) {
		return nil, hresultError("SHCreateItemFromParsingName", hr)
	}
	return item, nil
}

func (i *shellItem) fileSystemPath() (string, error) {
	var path *uint16
	hr, _, _ := syscall.SyscallN(
		i.vtbl.GetDisplayName,
		uintptr(unsafe.Pointer(i)),
		sigdnFileSysPath,
		uintptr(unsafe.Pointer(&path)),
	)
	if failed(hr) {
		return "", hresultError("IShellItem.GetDisplayName", hr)
	}
	defer coTaskMemFree.Call(uintptr(unsafe.Pointer(path)))
	return utf16PtrToString(path), nil
}

func (d *fileOpenDialog) release() {
	syscall.SyscallN(d.vtbl.Release, uintptr(unsafe.Pointer(d)))
}

func (i *shellItem) release() {
	syscall.SyscallN(i.vtbl.Release, uintptr(unsafe.Pointer(i)))
}

func failed(hr uintptr) bool {
	return int32(uint32(hr)) < 0
}

func hresultError(operation string, hr uintptr) error {
	return fmt.Errorf("%s failed with HRESULT 0x%08X", operation, uint32(hr))
}
