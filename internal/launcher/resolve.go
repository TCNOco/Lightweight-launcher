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
		return settings, nil
	}

	settings.ResolvedPath = appPath
	if !settings.StartInEdited {
		settings.StartIn = filepath.Dir(appPath)
	}
	return settings, nil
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
