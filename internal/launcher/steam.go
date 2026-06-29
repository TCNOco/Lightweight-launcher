package launcher

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

const steamLaunchPrefix = "steam://rungameid/"

func SteamLaunchURI(appID string) string {
	appID = normalizeSteamAppID(appID)
	if appID == "" {
		return ""
	}
	return steamLaunchPrefix + appID
}

func normalizeSteamAppID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, steamLaunchPrefix) {
		value = value[len(steamLaunchPrefix):]
	}
	value = strings.Trim(value, "/")
	if cut := strings.IndexAny(value, "?#&"); cut >= 0 {
		value = value[:cut]
	}
	if value == "" {
		return ""
	}
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return ""
		}
	}
	return value
}

func steamIconTypeForSettings(settings Settings) string {
	iconType := NormalizeIconType(settings.IconType)
	if iconType == IconTypeExecutable {
		if settings.IconType == "" && settings.IconSource != "" {
			return IconTypeImage
		}
	}
	return iconType
}

func resolveSteamSettings(settings Settings) (Settings, error) {
	appID := normalizeSteamAppID(firstNonEmpty(settings.SteamAppID, settings.AppPath))
	if appID == "" {
		return settings, errors.New("choose a Steam app")
	}

	settings.LaunchKind = LaunchKindSteam
	settings.SteamAppID = appID
	settings.AppPath = SteamLaunchURI(appID)
	settings.ResolvedPath = settings.AppPath
	settings.ScriptPath = ""
	settings.SteamInstallDir = normalizePath(settings.SteamInstallDir)
	if !settings.StartInEdited {
		settings.StartIn = settings.SteamInstallDir
	}
	if !settings.ArgumentsEdited {
		settings.Arguments = ""
	}

	iconType := steamIconTypeForSettings(settings)
	return resolveIconSettings(settings, settings.IconSource, settings.IconIndex, iconType), nil
}

func installDirForSettings(settings Settings) string {
	switch NormalizeLaunchKind(settings.LaunchKind) {
	case LaunchKindSteam:
		return normalizePath(settings.SteamInstallDir)
	default:
		target := normalizePath(firstNonEmpty(settings.ResolvedPath, settings.AppPath))
		if target == "" {
			return normalizePath(settings.StartIn)
		}
		if infoPath := normalizePath(settings.StartIn); infoPath != "" {
			return infoPath
		}
		return filepath.Dir(target)
	}
}

func steamAppIDFromEntry(app AppEntry) string {
	return normalizeSteamAppID(firstNonEmpty(app.ID, app.Path))
}

func steamAppIDFromSettings(settings Settings) string {
	return normalizeSteamAppID(firstNonEmpty(settings.SteamAppID, settings.AppPath))
}

func normalizeCatalogPath(kind, path string) string {
	if NormalizeLaunchKind(kind) == LaunchKindSteam {
		return strings.TrimSpace(path)
	}
	return normalizePath(path)
}

func parseSteamStateFlags(value string) int64 {
	flags, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0
	}
	return flags
}

func parseSteamSizeOnDisk(value string) int64 {
	size, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0
	}
	return size
}

func isInstalledSteamManifest(fields map[string]string) bool {
	appID := strings.TrimSpace(steamManifestField(fields, "appid"))
	name := strings.TrimSpace(steamManifestField(fields, "name"))
	installDir := strings.TrimSpace(steamManifestField(fields, "installdir"))
	if appID == "" || name == "" || installDir == "" {
		return false
	}

	stateFlags := parseSteamStateFlags(steamManifestField(fields, "StateFlags"))
	if stateFlags&4 != 0 {
		return true
	}
	return parseSteamSizeOnDisk(steamManifestField(fields, "SizeOnDisk")) > 0
}

func shouldSkipSteamApp(name, installDir string) bool {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return true
	}

	obviousMarkers := []string{
		"redistributable",
		"redistributables",
		"steamworks common redistributables",
		"steam linux runtime",
		"steam linux runtime 1.0",
		"proton ",
		" proton",
		"runtime",
		" dedicated server",
		"server)",
		" server",
		"sdk",
		"benchmark",
		"driver updater",
	}
	for _, marker := range obviousMarkers {
		if strings.Contains(normalized, marker) {
			return true
		}
	}

	dir := strings.ToLower(strings.TrimSpace(installDir))
	return strings.Contains(dir, "redistribut") || strings.Contains(dir, "steamworks shared")
}
