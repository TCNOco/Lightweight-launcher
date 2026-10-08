//go:build windows

package launcher

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var assocQueryStringW = syscall.NewLazyDLL("shlwapi.dll").NewProc("AssocQueryStringW")
var queryAssociationCommand = queryWindowsAssociationCommand

// Query the registered open command, including any fixed host arguments.
func queryWindowsAssociationCommand(ext string) (string, error) {
	association, err := syscall.UTF16PtrFromString(ext)
	if err != nil {
		return "", err
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	const assocStrCommand = 1
	var size uint32
	ret, _, _ := assocQueryStringW.Call(
		0, assocStrCommand,
		uintptr(unsafe.Pointer(association)), uintptr(unsafe.Pointer(verb)),
		0, uintptr(unsafe.Pointer(&size)),
	)
	if int32(ret) < 0 || size == 0 || size > 32768 {
		return "", fmt.Errorf("no open command is registered for %s (HRESULT 0x%08x)", ext, uint32(ret))
	}
	buffer := make([]uint16, size)
	ret, _, _ = assocQueryStringW.Call(
		0, assocStrCommand,
		uintptr(unsafe.Pointer(association)), uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)),
	)
	if ret != 0 {
		return "", fmt.Errorf("read open command for %s: HRESULT 0x%08x", ext, uint32(ret))
	}
	return syscall.UTF16ToString(buffer), nil
}

func associatedScriptCommand(scriptPath, scriptArgs string) (string, string, error) {
	command, err := queryAssociationCommand(strings.ToLower(filepath.Ext(scriptPath)))
	if err != nil {
		return "", "", err
	}
	return associationCommandFromTemplate(command, scriptPath, scriptArgs)
}

func associationCommandFromTemplate(command, scriptPath, scriptArgs string) (string, string, error) {
	command = strings.TrimSpace(command)
	if command == "" {
		return "", "", fmt.Errorf("registered script open command is empty")
	}
	args, err := splitWindowsCommandLine(command)
	if err != nil {
		return "", "", err
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" || hasAssociationPlaceholder(args[0]) {
		return "", "", fmt.Errorf("registered script open command has no executable")
	}
	file := expandPercentEnv(args[0])
	if strings.TrimSpace(file) == "" || !strings.EqualFold(filepath.Ext(file), ".exe") {
		return "", "", fmt.Errorf("registered script open command must specify an executable (.exe)")
	}
	var params []string
	var hasFile, hasArgs bool
	for _, arg := range args[1:] {
		switch arg {
		case "%0", "%1", "%L", "%l":
			params = append(params, quoteWindowsArg(scriptPath))
			hasFile = true
		case "%*":
			if hasArgs {
				return "", "", fmt.Errorf("registered script open command repeats %%*")
			}
			if strings.TrimSpace(scriptArgs) != "" {
				params = append(params, scriptArgs)
			}
			hasArgs = true
		default:
			if hasAssociationPlaceholder(arg) {
				return "", "", fmt.Errorf("unsupported script open command placeholder: %s", arg)
			}
			// Expand environment values per argument so filename placeholders cannot
			// consume the percent signs around an environment variable.
			params = append(params, quoteWindowsArg(expandPercentEnv(arg)))
		}
	}
	if !hasFile {
		return "", "", fmt.Errorf("registered script open command has no filename placeholder")
	}
	if !hasArgs && strings.TrimSpace(scriptArgs) != "" {
		params = append(params, scriptArgs)
	}
	return file, strings.Join(params, " "), nil
}

func hasAssociationPlaceholder(value string) bool {
	for i := 0; i+1 < len(value); i++ {
		if value[i] != '%' {
			continue
		}
		if end := strings.IndexByte(value[i+1:], '%'); end > 0 {
			name := value[i+1 : i+1+end]
			if isAssociationEnvName(name) {
				i += end + 1
				continue
			}
		}
		next := value[i+1]
		if next >= '0' && next <= '9' || next == '*' || next == '~' || next == 'l' || next == 'L' {
			return true
		}
	}
	return false
}

func isAssociationEnvName(name string) bool {
	for i, char := range []byte(name) {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char == '_' {
			continue
		}
		if i > 0 && (char >= '0' && char <= '9' || char == '(' || char == ')') {
			continue
		}
		return false
	}
	return name != ""
}

// Saved script settings may point at a user-selected or registered host. Check
// their script argument instead of maintaining a list of interpreter names.
func hasScriptArgument(commandLine, scriptPath string) bool {
	args, err := splitWindowsCommandLine(commandLine)
	if err != nil {
		return false
	}
	for _, arg := range args {
		if samePath(arg, scriptPath) {
			return true
		}
	}
	return false
}
