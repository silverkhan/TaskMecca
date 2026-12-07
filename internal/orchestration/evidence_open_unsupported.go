//go:build !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !windows

package orchestration

import (
	"errors"
	"os"
)

func openEvidencePath(_, _ string) (*os.File, error) {
	return nil, errors.New("safe rooted evidence reads are unavailable on this platform")
}
