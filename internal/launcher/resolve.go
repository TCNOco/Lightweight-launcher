package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var supportedExtensions = map[string]bool{
	".exe": true,
	".lnk": true,
	".ps1": true,
	".bat": true,
	".cmd": true,
}

func ResolveSettings(settings Settings) (Settings, error) {
	previousScriptPath := settings.ScriptPath
	appPath := normalizePath(settings.AppPath)
	if appPath == "" {
		return settings, errors.New("choose an app, shortcut, or script path")
	}

	ext := strings.ToLower(filepath.Ext(appPath))
	if !supportedExtensions[ext] {
		return settings, errors.New("unsupported file type: " + ext)
	}

	settings.AppPath = appPath

	if ext == ".lnk" {
		shortcut, err := ResolveShortcut(appPath)
		if err != nil {
			return settings, err
		}
		if shortcut.TargetPath == "" {
			return settings, errors.New("shortcut does not contain a target path")
		}
		settings.ResolvedPath = normalizePath(shortcut.TargetPath)
		settings.AppPath = settings.ResolvedPath
		if !settings.StartInEdited {
			settings.StartIn = firstNonEmpty(shortcut.WorkingDirectory, filepath.Dir(settings.ResolvedPath))
		}
		if !settings.ArgumentsEdited {
			settings.Arguments = shortcut.Arguments
		}
		if targetExt := strings.ToLower(filepath.Ext(settings.ResolvedPath)); isScriptExtension(targetExt) {
			settings = resolveScriptSettings(settings, targetExt, settings.ResolvedPath, settings.Arguments)
		}
		return settings, nil
	}

	if isScriptExtension(ext) {
		scriptArgs := settings.Arguments
		if previousScriptPath != "" && !settings.ArgumentsEdited {
			scriptArgs = ""
		}
		return resolveScriptSettings(settings, ext, appPath, scriptArgs), nil
	}

	settings.ResolvedPath = appPath
	if isScriptHostPath(appPath) && settings.ScriptPath != "" {
		settings.ScriptPath = normalizePath(settings.ScriptPath)
	} else {
		settings.ScriptPath = ""
		if previousScriptPath != "" && !settings.ArgumentsEdited {
			settings.Arguments = ""
		}
	}
	if !settings.StartInEdited {
		if settings.ScriptPath != "" {
			settings.StartIn = firstNonEmpty(settings.StartIn, filepath.Dir(settings.ScriptPath))
		} else {
			settings.StartIn = filepath.Dir(appPath)
		}
	}
	return settings, nil
}

func resolveScriptSettings(settings Settings, ext, scriptPath, scriptArgs string) Settings {
	scriptPath = normalizePath(scriptPath)
	settings.ScriptPath = scriptPath
	settings.AppPath = scriptHostPath(ext)
	settings.ResolvedPath = settings.AppPath
	settings.Arguments = scriptHostArguments(ext, scriptPath, scriptArgs)
	if !settings.StartInEdited {
		settings.StartIn = filepath.Dir(scriptPath)
	}
	return settings
}

func isScriptExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".ps1", ".bat", ".cmd":
		return true
	default:
		return false
	}
}

func scriptHostPath(ext string) string {
	if strings.EqualFold(ext, ".ps1") {
		return powershellHostPath()
	}
	return commandPromptHostPath()
}

func scriptHostArguments(ext, scriptPath, scriptArgs string) string {
	if strings.EqualFold(ext, ".ps1") {
		return "-NoProfile -ExecutionPolicy Bypass -File " + quoteWindowsArg(scriptPath) + appendArgs(scriptArgs)
	}
	return "/D /C call " + quoteWindowsArg(scriptPath) + appendArgs(scriptArgs)
}

func powershellHostPath() string {
	return filepath.Clean(filepath.Join(windowsRoot(), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"))
}

func commandPromptHostPath() string {
	return filepath.Clean(filepath.Join(windowsRoot(), "System32", "cmd.exe"))
}

func windowsRoot() string {
	return firstNonEmpty(os.Getenv("SystemRoot"), os.Getenv("WINDIR"), `C:\Windows`)
}

func isScriptHostPath(path string) bool {
	switch strings.ToLower(filepath.Base(path)) {
	case "cmd.exe", "powershell.exe", "pwsh.exe":
		return true
	default:
		return false
	}
}

func normalizePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, `"`)
	path = os.ExpandEnv(path)
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func appendArgs(args string) string {
	if strings.TrimSpace(args) == "" {
		return ""
	}
	return " " + strings.TrimSpace(args)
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
