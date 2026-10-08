package launcher

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var supportedExtensions = map[string]bool{
	".exe": true,
	".lnk": true,
	".ps1": true,
	".bat": true,
	".cmd": true,
	".ahk": true,
}

func ResolveSettings(settings Settings) (Settings, error) {
	settings = expandSettingsEnv(settings)
	settings.LaunchKind = NormalizeLaunchKind(settings.LaunchKind)
	if settings.UseAppIcon == nil {
		settings.UseAppIcon = defaultEnabledAppIcon()
	}
	if strings.TrimSpace(settings.StartIn) != "" {
		settings.StartIn = normalizePath(settings.StartIn)
	}
	if settings.LaunchKind == LaunchKindMulti {
		return resolveMultiSettings(settings)
	}
	if settings.LaunchKind == LaunchKindCommand {
		return resolveCommandSettings(settings)
	}
	if settings.LaunchKind == LaunchKindSteam {
		return resolveSteamSettings(settings)
	}

	previousScriptPath := settings.ScriptPath
	appPath := strings.TrimSpace(settings.AppPath)
	if settings.LaunchKind == LaunchKindUWP && appPath == "" {
		appPath = uwpShellPath(settings.UWPAppID)
	}
	appPath = normalizePath(appPath)
	if appPath == "" {
		return settings, errors.New("choose an app, shortcut, or script path")
	}

	if settings.LaunchKind == LaunchKindUWP || isUWPShellPath(appPath) {
		settings.LaunchKind = LaunchKindUWP
		settings.ScriptPath = ""
		if previousScriptPath != "" && !settings.ArgumentsEdited {
			settings.Arguments = ""
		}

		appID := firstNonEmpty(strings.TrimSpace(settings.UWPAppID), uwpAppIDFromShellPath(appPath))
		if appID == "" {
			return settings, errors.New("choose a UWP app")
		}

		settings.UWPAppID = appID
		if settings.UWPPackageFamily == "" {
			settings.UWPPackageFamily = uwpPackageFamilyFromAppID(appID)
		}
		settings.AppPath = uwpShellPath(appID)
		settings.ResolvedPath = settings.AppPath
		if !settings.StartInEdited {
			settings.StartIn = ""
		}

		iconSource := normalizePath(settings.PreferredIconSource)
		iconIndex := 0
		if iconSource != "" {
			iconIndex = settings.PreferredIconIndex
		}
		return resolveIconSettings(settings, iconSource, iconIndex, IconTypeImage), nil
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
		iconSource, iconIndex := shortcutIconSource(shortcut, settings.ResolvedPath)
		if !settings.StartInEdited {
			settings.StartIn = firstNonEmpty(shortcut.WorkingDirectory, filepath.Dir(settings.ResolvedPath))
		}
		if !settings.ArgumentsEdited {
			settings.Arguments = shortcut.Arguments
		}
		if targetExt := strings.ToLower(filepath.Ext(settings.ResolvedPath)); isScriptExtension(targetExt) {
			var err error
			settings, err = resolveScriptSettings(settings, targetExt, settings.ResolvedPath, settings.Arguments)
			if err != nil {
				return settings, err
			}
		}
		return resolveIconSettings(settings, iconSource, iconIndex, iconTypeForPath(iconSource)), nil
	}

	if isScriptExtension(ext) {
		scriptArgs := settings.Arguments
		if previousScriptPath != "" && !settings.ArgumentsEdited {
			scriptArgs = ""
		}
		settings, err := resolveScriptSettings(settings, ext, appPath, scriptArgs)
		if err != nil {
			return settings, err
		}
		iconSource, iconIndex := iconSourceForPath(settings, appPath)
		return resolveIconSettings(settings, iconSource, iconIndex, iconTypeForPath(iconSource)), nil
	}

	settings.ResolvedPath = appPath
	if isScriptHostPath(appPath, settings.ScriptPath, settings.Arguments) && settings.ScriptPath != "" {
		settings.ScriptPath = normalizePath(settings.ScriptPath)
	} else {
		settings.ScriptPath = ""
		if previousScriptPath != "" && !settings.ArgumentsEdited {
			settings.Arguments = ""
		}
	}
	iconSourcePath := appPath
	if settings.ScriptPath != "" {
		iconSourcePath = settings.ScriptPath
	}
	if !settings.StartInEdited {
		if settings.ScriptPath != "" {
			settings.StartIn = firstNonEmpty(settings.StartIn, filepath.Dir(settings.ScriptPath))
		} else {
			settings.StartIn = filepath.Dir(appPath)
		}
	}
	iconSource, iconIndex := iconSourceForPath(settings, iconSourcePath)
	return resolveIconSettings(settings, iconSource, iconIndex, iconTypeForPath(iconSource)), nil
}

func resolveMultiSettings(settings Settings) (Settings, error) {
	if len(settings.LaunchSteps) == 0 {
		return settings, errors.New("add at least one launch step")
	}

	settings.LaunchKind = LaunchKindMulti
	settings.AppPath = ""
	settings.ResolvedPath = ""
	settings.ScriptPath = ""
	settings.StartIn = ""
	settings.Arguments = ""
	settings.Command = ""
	settings.CommandShell = ""

	steps := make([]LaunchStep, 0, len(settings.LaunchSteps))
	for index, step := range settings.LaunchSteps {
		if step.DelayAfterMs < 0 {
			step.DelayAfterMs = 0
		}
		if step.ID == "" {
			step.ID = fmt.Sprintf("step-%d", index+1)
		}
		step.Settings.LaunchKind = NormalizeLaunchKind(step.Settings.LaunchKind)
		if step.Settings.LaunchKind == LaunchKindMulti {
			return settings, fmt.Errorf("step %d cannot be another multi-launch", index+1)
		}

		resolved, err := ResolveSettings(step.Settings)
		if err != nil {
			return settings, fmt.Errorf("step %d: %w", index+1, err)
		}
		step.Settings = resolved
		steps = append(steps, step)
	}
	settings.LaunchSteps = steps

	if settings.AppIconEnabled() && len(steps) > 0 {
		first := steps[0].Settings
		settings.IconImage = first.IconImage
		settings.IconSource = first.IconSource
		settings.IconIndex = first.IconIndex
		settings.IconType = first.IconType
	} else {
		settings.IconImage = ""
		settings.IconSource = ""
		settings.IconIndex = 0
		settings.IconType = ""
	}
	return settings, nil
}

func resolveCommandSettings(settings Settings) (Settings, error) {
	command := strings.TrimSpace(settings.Command)
	if command == "" {
		return settings, errors.New("enter a command")
	}

	settings.LaunchKind = LaunchKindCommand
	settings.Command = command
	settings.CommandShell = NormalizeCommandShell(settings.CommandShell)
	settings.ScriptPath = ""
	settings.UWPAppID = ""
	settings.UWPPackageFamily = ""
	settings.SteamAppID = ""
	settings.SteamInstallDir = ""

	switch settings.CommandShell {
	case CommandShellPowerShell:
		settings.AppPath = powershellHostPath()
		settings.Arguments = "-NoProfile -ExecutionPolicy Bypass -Command " + quoteWindowsArg(command)
	default:
		settings.AppPath = commandPromptHostPath()
		settings.Arguments = "/S /C " + quoteWindowsArg(command)
	}
	settings.ResolvedPath = settings.AppPath
	return resolveIconSettings(settings, "", 0, ""), nil
}

func resolveScriptSettings(settings Settings, ext, scriptPath, scriptArgs string) (Settings, error) {
	scriptPath = normalizePath(scriptPath)
	var hostPath, arguments string
	var err error
	if strings.EqualFold(ext, ".ahk") {
		hostPath, arguments, err = associatedScriptCommand(scriptPath, scriptArgs)
	} else {
		hostPath, err = scriptHostPath(ext, scriptPath)
		arguments = scriptHostArguments(ext, scriptPath, scriptArgs)
	}
	if err != nil {
		return settings, err
	}

	settings.ScriptPath = scriptPath
	settings.AppPath = hostPath
	settings.ResolvedPath = settings.AppPath
	settings.Arguments = arguments
	if !settings.StartInEdited {
		settings.StartIn = filepath.Dir(scriptPath)
	}
	return settings, nil
}

func isScriptExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".ps1", ".bat", ".cmd", ".ahk":
		return true
	default:
		return false
	}
}

func scriptHostPath(ext, scriptPath string) (string, error) {
	switch strings.ToLower(ext) {
	case ".ps1":
		return powershellHostPath(), nil
	case ".bat", ".cmd":
		return commandPromptHostPath(), nil
	default:
		return "", errors.New("unsupported script file type: " + ext)
	}
}

func scriptHostArguments(ext, scriptPath, scriptArgs string) string {
	switch strings.ToLower(ext) {
	case ".ps1":
		return "-NoProfile -ExecutionPolicy Bypass -File " + quoteWindowsArg(scriptPath) + appendArgs(scriptArgs)
	case ".ahk":
		return quoteWindowsArg(scriptPath) + appendArgs(scriptArgs)
	default:
		return "/D /C call " + quoteWindowsArg(scriptPath) + appendArgs(scriptArgs)
	}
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

func isScriptHostPath(path, scriptPath, args string) bool {
	switch strings.ToLower(filepath.Base(path)) {
	case "cmd.exe", "powershell.exe", "pwsh.exe":
		return true
	default:
		return strings.EqualFold(filepath.Ext(path), ".exe") &&
			strings.EqualFold(filepath.Ext(scriptPath), ".ahk") && hasScriptArgument(args, scriptPath)
	}
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(filepath.Clean(value))
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	return out
}

func normalizePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, `"`)
	path = expandPathEnv(path)
	if path == "" {
		return ""
	}
	if isUWPShellPath(path) {
		return filepath.Clean(path)
	}
	if strings.HasPrefix(strings.ToLower(path), steamLaunchPrefix) {
		return strings.ToLower(path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

func expandSettingsEnv(settings Settings) Settings {
	settings.AppPath = expandPathEnv(settings.AppPath)
	settings.ResolvedPath = expandPathEnv(settings.ResolvedPath)
	settings.ScriptPath = expandPathEnv(settings.ScriptPath)
	settings.StartIn = expandPathEnv(settings.StartIn)
	settings.Arguments = expandEnvText(settings.Arguments)
	settings.IconSource = expandPathEnv(settings.IconSource)
	settings.PreferredIconSource = expandPathEnv(settings.PreferredIconSource)
	settings.SteamInstallDir = expandPathEnv(settings.SteamInstallDir)
	settings.Command = expandEnvText(settings.Command)
	for index := range settings.LaunchSteps {
		settings.LaunchSteps[index].Settings = expandSettingsEnv(settings.LaunchSteps[index].Settings)
	}
	return settings
}

func expandPathEnv(value string) string {
	if value == "" {
		return ""
	}
	return os.ExpandEnv(expandPercentEnv(value))
}

func expandEnvText(value string) string {
	if value == "" {
		return ""
	}
	return expandPercentEnv(value)
}

func expandPercentEnv(value string) string {
	if !strings.Contains(value, "%") {
		return value
	}

	var builder strings.Builder
	for offset := 0; offset < len(value); {
		if value[offset] != '%' {
			builder.WriteByte(value[offset])
			offset++
			continue
		}

		end := strings.IndexByte(value[offset+1:], '%')
		if end < 0 {
			builder.WriteByte(value[offset])
			offset++
			continue
		}
		end += offset + 1
		name := value[offset+1 : end]
		if name == "" {
			builder.WriteString("%%")
			offset = end + 1
			continue
		}
		if replacement, ok := os.LookupEnv(name); ok {
			builder.WriteString(replacement)
		} else {
			builder.WriteString(value[offset : end+1])
		}
		offset = end + 1
	}
	return builder.String()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func resolveIconSettings(settings Settings, iconSource string, iconIndex int, iconType string) Settings {
	if !settings.AppIconEnabled() {
		settings.IconImage = ""
		settings.IconSource = ""
		settings.IconIndex = 0
		settings.IconType = ""
		return settings
	}

	settings.UseAppIcon = defaultEnabledAppIcon()
	iconSource = normalizePath(iconSource)
	iconType = NormalizeIconType(iconType)
	if iconSource == "" {
		settings.IconImage = ""
		settings.IconSource = ""
		settings.IconIndex = 0
		settings.IconType = ""
		return settings
	}

	if reusableIconImage(settings, iconSource, iconIndex, iconType) {
		settings.IconSource = iconSource
		settings.IconType = iconType
		return settings
	}

	var (
		image string
		err   error
	)
	if iconType == IconTypeImage {
		image, err = LoadImageFileDataURL(iconSource)
	} else {
		image, err = ExtractIconImage(iconSource, iconIndex)
	}
	if err != nil {
		settings.IconImage = ""
		settings.IconSource = ""
		settings.IconIndex = 0
		settings.IconType = ""
		return settings
	}

	settings.IconImage = image
	settings.IconSource = iconSource
	settings.IconIndex = iconIndex
	settings.IconType = iconType
	return settings
}

func resolveIconSettingsWithType(settings Settings, iconSource string, iconIndex int, iconType string) Settings {
	return resolveIconSettings(settings, iconSource, iconIndex, iconType)
}

func reusableIconImage(settings Settings, iconSource string, iconIndex int, iconType string) bool {
	if settings.IconImage == "" || !samePath(settings.IconSource, iconSource) || settings.IconIndex != iconIndex || NormalizeIconType(settings.IconType) != iconType {
		return false
	}
	if iconType != IconTypeExecutable {
		return true
	}

	width, height, ok := imageDataURLSize(settings.IconImage)
	if !ok {
		return false
	}
	return width >= streamDeckIconSize && height >= streamDeckIconSize
}

func iconTypeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".png", ".jpg", ".jpeg":
		return IconTypeImage
	default:
		return IconTypeExecutable
	}
}

func iconSourceForPath(settings Settings, fallbackPath string) (string, int) {
	if settings.PreferredIconSource != "" {
		return settings.PreferredIconSource, settings.PreferredIconIndex
	}
	return defaultIconSourceForPath(fallbackPath), 0
}

func defaultIconSourceForPath(path string) string {
	path = normalizePath(path)
	if path == "" {
		return ""
	}
	ext := strings.ToLower(filepath.Ext(path))
	if strings.EqualFold(ext, ".exe") || isScriptExtension(ext) {
		return path
	}
	return ""
}

func shortcutIconSource(shortcut Shortcut, fallbackTarget string) (string, int) {
	if path, index, ok := parseIconLocation(shortcut.IconLocation); ok {
		return path, index
	}
	if source := defaultIconSourceForPath(fallbackTarget); source != "" {
		return source, 0
	}
	return "", 0
}

func parseIconLocation(value string) (string, int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", 0, false
	}

	path := value
	indexText := ""
	if strings.HasPrefix(path, `"`) {
		if end := strings.Index(path[1:], `"`); end >= 0 {
			end++
			indexText = strings.TrimSpace(strings.TrimPrefix(path[end+1:], ","))
			path = path[1:end]
		}
	} else if comma := strings.LastIndex(path, ","); comma >= 0 {
		suffix := strings.TrimSpace(path[comma+1:])
		if _, err := strconv.Atoi(suffix); err == nil {
			indexText = suffix
			path = path[:comma]
		}
	}

	path = normalizePath(path)
	if path == "" {
		return "", 0, false
	}
	index := 0
	if indexText != "" {
		parsed, err := strconv.Atoi(indexText)
		if err == nil {
			index = parsed
		}
	}
	return path, index, true
}

func samePath(left, right string) bool {
	return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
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
