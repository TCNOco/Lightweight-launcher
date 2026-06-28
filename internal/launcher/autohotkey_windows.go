//go:build windows

package launcher

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func autoHotkeyRegistryCandidates() []string {
	keys := []struct {
		root syscall.Handle
		path string
	}{
		{syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\App Paths\AutoHotkey.exe`},
		{syscall.HKEY_LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\App Paths\AutoHotkey.exe`},
		{syscall.HKEY_CLASSES_ROOT, `AutoHotkeyScript\Shell\Open\Command`},
		{syscall.HKEY_CURRENT_USER, `Software\Classes\AutoHotkeyScript\Shell\Open\Command`},
		{syscall.HKEY_LOCAL_MACHINE, `Software\Classes\AutoHotkeyScript\Shell\Open\Command`},
	}

	var candidates []string
	for _, key := range keys {
		value := readRegistryDefault(key.root, key.path)
		if value == "" {
			continue
		}
		if candidate := executableFromRegistryValue(value); candidate != "" {
			candidates = append(candidates, candidate)
		}
	}
	return dedupeStrings(candidates)
}

func readRegistryDefault(root syscall.Handle, path string) string {
	var key syscall.Handle
	if err := syscall.RegOpenKeyEx(root, syscall.StringToUTF16Ptr(path), 0, syscall.KEY_READ, &key); err != nil {
		return ""
	}
	defer syscall.RegCloseKey(key)

	var typ uint32
	var size uint32
	if err := syscall.RegQueryValueEx(key, nil, nil, &typ, nil, &size); err != nil || size == 0 {
		return ""
	}
	if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
		return ""
	}

	buffer := make([]uint16, size/2)
	if err := syscall.RegQueryValueEx(
		key,
		nil,
		nil,
		&typ,
		(*byte)(unsafe.Pointer(&buffer[0])),
		&size,
	); err != nil {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(buffer))
}

func executableFromRegistryValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.HasSuffix(strings.ToLower(value), ".exe") && !strings.Contains(value, " ") {
		return value
	}
	if args, err := splitWindowsCommandLine(value); err == nil && len(args) > 0 {
		return args[0]
	}
	if firstQuote := strings.Index(value, `"`); firstQuote >= 0 {
		rest := value[firstQuote+1:]
		if secondQuote := strings.Index(rest, `"`); secondQuote >= 0 {
			return rest[:secondQuote]
		}
	}
	if exe := strings.Index(strings.ToLower(value), ".exe"); exe >= 0 {
		return strings.TrimSpace(value[:exe+len(".exe")])
	}
	return filepath.Clean(value)
}
