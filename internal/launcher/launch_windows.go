//go:build windows

package launcher

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	swHide            = 0
	swShowNormal      = 1
	swShowMinimized   = 2
	swShowNoActivate  = 4
	swShowMinNoActive = 7
	createNoWindow    = 0x08000000
)

var shellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
var commandLineToArgvW = syscall.NewLazyDLL("shell32.dll").NewProc("CommandLineToArgvW")
var localFree = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")

func Launch(settings Settings) error {
	if settings.LaunchKind == LaunchKindMulti {
		return fmt.Errorf("multi-launch schedules must be run by the plugin")
	}
	if settings.LaunchKind == LaunchKindSteam {
		appID := steamAppIDFromSettings(settings)
		if appID == "" {
			return fmt.Errorf("missing Steam app id")
		}
		return shellExecute("open", SteamLaunchURI(appID), "", "", swShowNormal)
	}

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
	dir := launchWorkingDirectory(settings, target, file)
	scriptLaunch := isScriptLaunch(settings, target)
	if settings.StartHidden && scriptLaunch && !settings.RunAsAdmin {
		return createProcessNoWindow(file, params, dir)
	}

	verb := "open"
	if settings.RunAsAdmin {
		verb = "runas"
	}

	return shellExecute(verb, file, params, dir, showCommand(settings, scriptLaunch))
}

func OpenInstallDir(settings Settings) error {
	dir := installDirForSettings(settings)
	if dir == "" {
		return fmt.Errorf("missing install directory")
	}
	return shellExecute("open", dir, "", "", swShowNormal)
}

func launchCommand(target, args string) (file string, params string, err error) {
	switch strings.ToLower(filepath.Ext(target)) {
	case ".ps1":
		parsedArgs, err := quoteWindowsArgs(args)
		if err != nil {
			return "", "", err
		}
		return powershellHostPath(), scriptHostArguments(".ps1", target, parsedArgs), nil
	case ".bat", ".cmd":
		return commandPromptHostPath(), scriptHostArguments(filepath.Ext(target), target, args), nil
	case ".ahk":
		hostPath, err := autoHotkeyHostPath(target)
		if err != nil {
			return "", "", err
		}
		return hostPath, scriptHostArguments(".ahk", target, args), nil
	default:
		return target, args, nil
	}
}

func isScriptLaunch(settings Settings, target string) bool {
	return settings.LaunchKind == LaunchKindCommand || settings.ScriptPath != "" || isScriptExtension(filepath.Ext(target))
}

func launchWorkingDirectory(settings Settings, target, file string) string {
	if settings.LaunchKind == LaunchKindUWP || isUWPShellPath(file) {
		return ""
	}
	if settings.LaunchKind == LaunchKindCommand {
		return settings.StartIn
	}
	return firstNonEmpty(settings.StartIn, filepath.Dir(target))
}

func showCommand(settings Settings, scriptLaunch bool) int {
	if settings.StartHidden {
		if scriptLaunch {
			return swHide
		}
		if settings.StartNoActivate {
			return swShowMinNoActive
		}
		return swShowMinimized
	}
	if settings.StartNoActivate {
		return swShowNoActivate
	}
	return swShowNormal
}

func createProcessNoWindow(file, params, dir string) error {
	var args []string
	if strings.TrimSpace(params) != "" {
		var err error
		args, err = splitWindowsCommandLine(params)
		if err != nil {
			return err
		}
	}

	cmd := exec.Command(file, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Release()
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
