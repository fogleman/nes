package ui

import (
	"os"
	"path/filepath"
	"strings"
)

// ScanROMs returns the .nes files in dir, sorted by name.
func ScanROMs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".nes") {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths
}
