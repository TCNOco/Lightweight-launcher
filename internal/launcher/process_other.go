//go:build !windows

package launcher

import "errors"

func KillExisting(settings Settings) error {
	return errors.New("killing processes is only supported on Windows")
}
