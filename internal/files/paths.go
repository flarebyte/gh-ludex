package files

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/flarebyte/gh-ludex/internal/session"
)

func normalizedPaths(cwd string, paths []string) (map[string]struct{}, bool) {
	normalized := make(map[string]struct{}, len(paths))
	var unresolved bool
	cwd = session.RecordedDirectory(cwd)
	for _, path := range paths {
		if path == "" || strings.ContainsRune(path, 0) {
			unresolved = true
			continue
		}
		if !filepath.IsAbs(path) {
			if !filepath.IsAbs(cwd) || strings.ContainsRune(cwd, 0) {
				unresolved = true
				continue
			}
			path = filepath.Join(cwd, path)
		}
		normalized[filepath.Clean(path)] = struct{}{}
	}
	return normalized, unresolved
}

func displayPath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err == nil && filepath.IsLocal(relative) {
		return relative
	}
	return path
}

func currentSize(path string) *int64 {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	size := info.Size()
	return &size
}
