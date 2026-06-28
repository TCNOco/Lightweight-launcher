//go:build !windows

package launcher

import "errors"

func Launch(settings Settings) error {
	return errors.New("launching is only supported on Windows")
}
