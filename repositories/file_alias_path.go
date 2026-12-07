package repositories

import (
	"os"
	"path/filepath"
	"strings"
)

var fileAliasRootMarkers = []string{
	"/dashboard_files/",
	"/dashboard/files/",
	"/data/files/",
}

func forwardSlashPath(p string) string {
	n := strings.ReplaceAll(strings.TrimSpace(p), `\`, `/`)
	for strings.Contains(n, "//") {
		n = strings.ReplaceAll(n, "//", "/")
	}
	return strings.TrimPrefix(n, "./")
}

// normalizeFileAliasPath lowercases, uses forward slashes, and strips a trailing .bin.
func normalizeFileAliasPath(p string) string {
	n := strings.ToLower(forwardSlashPath(p))
	return strings.TrimSuffix(n, ".bin")
}

// LogicalFileRelPath extracts a logical relative path under the files root when possible.
// Case of path segments is preserved from the input (matching/lookup still uses normalizeFileAliasPath).
func LogicalFileRelPath(p string) string {
	return logicalFileRelPath(p)
}

// logicalFileRelPath extracts a logical relative path under the files root when possible.
func logicalFileRelPath(p string) string {
	forward := forwardSlashPath(p)
	if strings.HasSuffix(strings.ToLower(forward), ".bin") {
		forward = forward[:len(forward)-4]
	}
	n := strings.ToLower(forward)
	if n == "" || n == "." {
		return ""
	}

	for _, marker := range fileAliasRootMarkers {
		if idx := strings.LastIndex(n, marker); idx >= 0 {
			return strings.TrimPrefix(forward[idx+len(marker):], "/")
		}
	}

	if idx := strings.LastIndex(n, "/files/"); idx >= 0 {
		return strings.TrimPrefix(forward[idx+len("/files/"):], "/")
	}

	// Already relative (no drive / leading slash).
	if !strings.HasPrefix(n, "/") && !hasWindowsDrivePrefix(n) {
		return strings.TrimPrefix(forward, "/")
	}

	// Absolute but under an unknown root: keep path after first segment that looks like a files top dir.
	parts := strings.Split(strings.TrimPrefix(forward, "/"), "/")
	if len(parts) > 0 && hasWindowsDrivePrefix(strings.ToLower(parts[0])+"/") {
		// "C:/users/..." → drop "C:"
		parts = parts[1:]
	}
	for i, part := range parts {
		if isFilesTopDir(strings.ToLower(part)) {
			return strings.Join(parts[i:], "/")
		}
	}

	return ""
}

// ResolveFileAliasLocalPath maps a stored file-alias path (often a Windows absolute path
// from another machine) onto filesDir using the logical relative suffix.
// If the stored path already exists locally, it is returned unchanged.
func ResolveFileAliasLocalPath(stored, filesDir string) string {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return ""
	}
	if _, err := os.Stat(stored); err == nil {
		return stored
	}
	rel := logicalFileRelPath(stored)
	if rel == "" || filesDir == "" {
		return stored
	}
	return filepath.Join(filesDir, filepath.FromSlash(rel))
}

func hasWindowsDrivePrefix(n string) bool {
	return len(n) >= 2 && n[1] == ':' && n[0] >= 'a' && n[0] <= 'z'
}

func isFilesTopDir(name string) bool {
	switch name {
	case "tasks", "problems", "questions", "actions", "definitions",
		"knowledge-bits", "knowledge-nodes", "stories", "epics",
		"scheduled-tasks", "states":
		return true
	default:
		return false
	}
}

func equalLogicalRel(a, b string) bool {
	return strings.EqualFold(normalizeFileAliasPath(a), normalizeFileAliasPath(b))
}

// fileAliasPathMatches reports whether a stored alias path refers to the same logical file
// as target (absolute or relative). Handles Windows/Unix separators, case, and optional .bin.
func fileAliasPathMatches(stored, target string) bool {
	storedNorm := normalizeFileAliasPath(stored)
	targetNorm := normalizeFileAliasPath(target)
	if storedNorm == "" || targetNorm == "" {
		return false
	}
	if storedNorm == targetNorm {
		return true
	}

	storedRel := logicalFileRelPath(stored)
	targetRel := logicalFileRelPath(target)
	if storedRel != "" && targetRel != "" && equalLogicalRel(storedRel, targetRel) {
		return true
	}

	// Target is a logical relative path; stored is absolute (or vice versa).
	if targetRel == "" && !filepath.IsAbs(target) && !hasWindowsDrivePrefix(targetNorm) {
		targetRel = strings.TrimPrefix(targetNorm, "/")
	}
	if storedRel == "" && !filepath.IsAbs(stored) && !hasWindowsDrivePrefix(storedNorm) {
		storedRel = strings.TrimPrefix(storedNorm, "/")
	}

	if storedRel != "" && targetRel != "" && equalLogicalRel(storedRel, targetRel) {
		return true
	}
	storedRelNorm := normalizeFileAliasPath(storedRel)
	targetRelNorm := normalizeFileAliasPath(targetRel)
	if targetRelNorm != "" && (storedNorm == targetRelNorm || strings.HasSuffix(storedNorm, "/"+targetRelNorm)) {
		return true
	}
	if storedRelNorm != "" && (targetNorm == storedRelNorm || strings.HasSuffix(targetNorm, "/"+storedRelNorm)) {
		return true
	}
	return false
}
