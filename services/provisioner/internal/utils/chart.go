package utils

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveChartPath returns a chart directory based on a base path and a version string.
//
// It supports three strategies (in order):
//  1. If version is empty, return basePath.
//  2. If basePath + version exists (when basePath is a parent directory), use that.
//     Example: basePath=/charts, version=0.2.0 -> /charts/0.2.0
//  3. If basePath has a name (e.g. /charts/medusa-store) and a sibling directory
//     with a "-<version>" suffix exists, use that.
//     Example: basePath=/charts/medusa-store, version=0.2.0 -> /charts/medusa-store-0.2.0
//
// If none of the versioned directories exist, it falls back to basePath.
// This lets you push new charts by creating new directories without breaking existing releases.
func ResolveChartPath(basePath, version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return basePath
	}

	// Strategy 1: basePath/version (treat basePath as a root directory for versions).
	rootCandidate := filepath.Join(basePath, version)
	if dirExists(rootCandidate) {
		return rootCandidate
	}

	// Strategy 2: sibling with suffix "-<version>".
	parent := filepath.Dir(basePath)
	baseName := filepath.Base(basePath)
	suffixCandidate := filepath.Join(parent, fmt.Sprintf("%s-%s", baseName, version))
	if dirExists(suffixCandidate) {
		return suffixCandidate
	}

	return basePath
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}
