//go:build windows

package launcher

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	swShowNormal     = 1
	swShowNoActivate = 4
)

var shellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

func Launch(settings Settings) error {
	target := settings.ResolvedPath
	if target == "" {
		target = settings.AppPath
	}
	target = normalizePath(target)
	if target == "" {
		return fmt.Errorf("missing launch target")
	}

	file, params := launchCommand(target, settings.Arguments)
	dir := firstNonEmpty(settings.StartIn, filepath.Dir(target))
	verb := "open"
	if settings.RunAsAdmin {
		verb = "runas"
	}
	show := swShowNormal
	if settings.StartNoActivate {
		show = swShowNoActivate
	}

	return shellExecute(verb, file, params, dir, show)
}

func launchCommand(target, args string) (file string, params string) {
	switch strings.ToLower(filepath.Ext(target)) {
	case ".ps1":
		return "powershell.exe", "-NoProfile -ExecutionPolicy Bypass -File " + quoteWindowsArg(target) + appendArgs(args)
	case ".bat", ".cmd":
		return "cmd.exe", "/c " + quoteWindowsArg(target) + appendArgs(args)
	default:
		return target, args
	}
}

func shellExecute(verb, file, params, dir string, show int) error {
	ret, _, callErr := shellExecuteW.Call(
		0,
		utf16Ptr(verb),
		utf16Ptr(file),
		utf16PtrOrNil(params),
		utf16PtrOrNil(dir),
		uintptr(show),
	)
	if ret <= 32 {
		if callErr != syscall.Errno(0) {
			return callErr
		}
		return fmt.Errorf("ShellExecuteW failed with code %d", ret)
	}
	return nil
}

func utf16Ptr(value string) uintptr {
	ptr, _ := syscall.UTF16PtrFromString(value)
	return uintptr(unsafe.Pointer(ptr))
}

func utf16PtrOrNil(value string) uintptr {
	if strings.TrimSpace(value) == "" {
		return 0
	}
	return utf16Ptr(value)
}

func quoteWindowsArg(value string) string {
	escaped := strings.ReplaceAll(value, `"`, `\"`)
	return `"` + escaped + `"`
}

func appendArgs(args string) string {
	if strings.TrimSpace(args) == "" {
		return ""
	}
	return " " + strings.TrimSpace(args)
}
