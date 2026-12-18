//go:build compact && windows

package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func systemCurl() (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "curl.exe")
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
		return "", errors.New("missing Windows curl.exe. Use the full program with built-in HTTPS")
	}
	return path, nil
}
