//go:build compact && (linux || darwin)

package main

import (
	"errors"
	"os"
)

func systemCurl() (string, error) {
	for _, path := range []string{"/usr/bin/curl", "/bin/curl"} {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			return path, nil
		}
	}
	return "", errors.New("missing system curl. Use the full program with built-in HTTPS")
}
