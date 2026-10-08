//go:build !windows

package launcher

import "errors"

func associatedScriptCommand(scriptPath, scriptArgs string) (string, string, error) {
	return "", "", errors.New("script file associations are only supported on Windows")
}

func hasScriptArgument(commandLine, scriptPath string) bool {
	return false
}
