package launcher

const (
	LaunchKindProcess = "process"
	LaunchKindUWP     = "uwp"
	LaunchKindSteam   = "steam"
	LaunchKindMulti   = "multi"
	LaunchKindCommand = "command"

	CommandShellCMD        = "cmd"
	CommandShellPowerShell = "powershell"

	IconTypeExecutable = "executable"
	IconTypeImage      = "image"
)

type LaunchStep struct {
	ID           string   `json:"id,omitempty"`
	DelayAfterMs int      `json:"delayAfterMs,omitempty"`
	Settings     Settings `json:"settings,omitempty"`
}

type Settings struct {
	LaunchKind          string       `json:"launchKind,omitempty"`
	DisplayName         string       `json:"displayName,omitempty"`
	AppPath             string       `json:"appPath,omitempty"`
	ResolvedPath        string       `json:"resolvedPath,omitempty"`
	ScriptPath          string       `json:"scriptPath,omitempty"`
	StartIn             string       `json:"startIn,omitempty"`
	Arguments           string       `json:"arguments,omitempty"`
	RunAsAdmin          bool         `json:"runAsAdmin,omitempty"`
	KillExisting        bool         `json:"killExisting,omitempty"`
	StartNoActivate     bool         `json:"startNoActivate,omitempty"`
	StartHidden         bool         `json:"startHidden,omitempty"`
	UseAppIcon          *bool        `json:"useAppIcon,omitempty"`
	IconImage           string       `json:"iconImage,omitempty"`
	IconSource          string       `json:"iconSource,omitempty"`
	IconIndex           int          `json:"iconIndex,omitempty"`
	IconType            string       `json:"iconType,omitempty"`
	PreferredIconSource string       `json:"preferredIconSource,omitempty"`
	PreferredIconIndex  int          `json:"preferredIconIndex,omitempty"`
	LongPressToExit     bool         `json:"longPressToExit,omitempty"`
	StartInEdited       bool         `json:"startInEdited,omitempty"`
	ArgumentsEdited     bool         `json:"argumentsEdited,omitempty"`
	UWPAppID            string       `json:"uwpAppId,omitempty"`
	UWPPackageFamily    string       `json:"uwpPackageFamilyName,omitempty"`
	SteamAppID          string       `json:"steamAppId,omitempty"`
	SteamInstallDir     string       `json:"steamInstallDir,omitempty"`
	Command             string       `json:"command,omitempty"`
	CommandShell        string       `json:"commandShell,omitempty"`
	LaunchSteps         []LaunchStep `json:"launchSteps,omitempty"`
}

func (settings Settings) AppIconEnabled() bool {
	return settings.UseAppIcon == nil || *settings.UseAppIcon
}

func NormalizeLaunchKind(kind string) string {
	switch kind {
	case LaunchKindUWP, LaunchKindSteam, LaunchKindMulti, LaunchKindCommand:
		return kind
	default:
		return LaunchKindProcess
	}
}

func NormalizeCommandShell(shell string) string {
	switch shell {
	case CommandShellPowerShell:
		return CommandShellPowerShell
	default:
		return CommandShellCMD
	}
}

func NormalizeIconType(iconType string) string {
	switch iconType {
	case IconTypeImage:
		return IconTypeImage
	default:
		return IconTypeExecutable
	}
}

func defaultEnabledAppIcon() *bool {
	value := true
	return &value
}
