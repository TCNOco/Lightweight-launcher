package launcher

type Settings struct {
	AppPath             string `json:"appPath,omitempty"`
	ResolvedPath        string `json:"resolvedPath,omitempty"`
	ScriptPath          string `json:"scriptPath,omitempty"`
	StartIn             string `json:"startIn,omitempty"`
	Arguments           string `json:"arguments,omitempty"`
	RunAsAdmin          bool   `json:"runAsAdmin,omitempty"`
	KillExisting        bool   `json:"killExisting,omitempty"`
	StartNoActivate     bool   `json:"startNoActivate,omitempty"`
	StartHidden         bool   `json:"startHidden,omitempty"`
	UseAppIcon          *bool  `json:"useAppIcon,omitempty"`
	IconImage           string `json:"iconImage,omitempty"`
	IconSource          string `json:"iconSource,omitempty"`
	IconIndex           int    `json:"iconIndex,omitempty"`
	PreferredIconSource string `json:"preferredIconSource,omitempty"`
	PreferredIconIndex  int    `json:"preferredIconIndex,omitempty"`
	LongPressToExit     bool   `json:"longPressToExit,omitempty"`
	StartInEdited       bool   `json:"startInEdited,omitempty"`
	ArgumentsEdited     bool   `json:"argumentsEdited,omitempty"`
}

func (settings Settings) AppIconEnabled() bool {
	return settings.UseAppIcon == nil || *settings.UseAppIcon
}

func defaultEnabledAppIcon() *bool {
	value := true
	return &value
}
