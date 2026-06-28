package launcher

type Settings struct {
	AppPath         string `json:"appPath,omitempty"`
	ResolvedPath    string `json:"resolvedPath,omitempty"`
	ScriptPath      string `json:"scriptPath,omitempty"`
	StartIn         string `json:"startIn,omitempty"`
	Arguments       string `json:"arguments,omitempty"`
	RunAsAdmin      bool   `json:"runAsAdmin,omitempty"`
	KillExisting    bool   `json:"killExisting,omitempty"`
	StartNoActivate bool   `json:"startNoActivate,omitempty"`
	StartHidden     bool   `json:"startHidden,omitempty"`
	LongPressToExit bool   `json:"longPressToExit,omitempty"`
	StartInEdited   bool   `json:"startInEdited,omitempty"`
	ArgumentsEdited bool   `json:"argumentsEdited,omitempty"`
}
