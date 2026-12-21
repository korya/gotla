//go:build !unix && !windows

package files

import (
	"errors"
	"os"
)

func openRegular(string) (*os.File, error) {
	return nil, errors.New("safe replacement unavailable on this platform")
}
