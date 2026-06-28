//go:build windows

package launcher

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	swShowNormal     = 1
	swShowNoActivate = 4
)

var shellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
var commandLineToArgvW = syscall.NewLazyDLL("shell32.dll").NewProc("CommandLineToArgvW")
var localFree = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")

func Launch(settings Settings) error {
	target := settings.ResolvedPath
	if target == "" {
		target = settings.AppPath
	}
	target = normalizePath(target)
	if target == "" {
		return fmt.Errorf("missing launch target")
	}

	file, params, err := launchCommand(target, settings.Arguments)
	if err != nil {
		return err
	}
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

func launchCommand(target, args string) (file string, params string, err error) {
	switch strings.ToLower(filepath.Ext(target)) {
	case ".ps1":
		parsedArgs, err := quoteWindowsArgs(args)
		if err != nil {
			return "", "", err
		}
		return "powershell.exe", "-NoProfile -ExecutionPolicy Bypass -File " + quoteWindowsArg(target) + appendArgs(parsedArgs), nil
	case ".bat", ".cmd":
		return target, args, nil
	default:
		return target, args, nil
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
	if value == "" {
		return `""`
	}

	var builder strings.Builder
	builder.WriteByte('"')

	backslashes := 0
	for _, item := range value {
		switch item {
		case '\\':
			backslashes++
		case '"':
			builder.WriteString(strings.Repeat(`\`, backslashes*2+1))
			builder.WriteRune(item)
			backslashes = 0
		default:
			if backslashes > 0 {
				builder.WriteString(strings.Repeat(`\`, backslashes))
				backslashes = 0
			}
			builder.WriteRune(item)
		}
	}

	if backslashes > 0 {
		builder.WriteString(strings.Repeat(`\`, backslashes*2))
	}
	builder.WriteByte('"')
	return builder.String()
}

func appendArgs(args string) string {
	if strings.TrimSpace(args) == "" {
		return ""
	}
	return " " + strings.TrimSpace(args)
}

func quoteWindowsArgs(commandLine string) (string, error) {
	if strings.TrimSpace(commandLine) == "" {
		return "", nil
	}

	args, err := splitWindowsCommandLine(commandLine)
	if err != nil {
		return "", err
	}
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		quoted = append(quoted, quoteWindowsArg(arg))
	}
	return strings.Join(quoted, " "), nil
}

func splitWindowsCommandLine(commandLine string) ([]string, error) {
	ptr, err := syscall.UTF16PtrFromString(commandLine)
	if err != nil {
		return nil, err
	}

	var argc int32
	argvPtr, _, callErr := commandLineToArgvW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&argc)),
	)
	if argvPtr == 0 {
		return nil, fmt.Errorf("parse arguments: %w", callErr)
	}
	defer localFree.Call(argvPtr)

	argv := unsafe.Slice((**uint16)(unsafe.Pointer(argvPtr)), int(argc))
	args := make([]string, 0, len(argv))
	for _, item := range argv {
		args = append(args, utf16PtrToString(item))
	}
	return args, nil
}

func utf16PtrToString(ptr *uint16) string {
	if ptr == nil {
		return ""
	}

	var chars []uint16
	for offset := uintptr(0); ; offset += unsafe.Sizeof(*ptr) {
		item := *(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(ptr)) + offset))
		if item == 0 {
			break
		}
		chars = append(chars, item)
	}
	return string(utf16.Decode(chars))
}
