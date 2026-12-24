//go:build !windows

package engine

import (
	"os"
	"path/filepath"
	"strings"
)

// ResolveKnownUserFolders returns standard user folder locations on non-Windows hosts.
func ResolveKnownUserFolders() map[string]string {
	out := map[string]string{}
	home, err := os.UserHomeDir()
	if err != nil {
		return out
	}
	out["home"] = filepath.Clean(home)
	for key, title := range map[string]string{
		"desktop":   "Desktop",
		"documents": "Documents",
		"downloads": "Downloads",
		"pictures":  "Pictures",
		"music":     "Music",
		"videos":    "Videos",
	} {
		out[key] = filepath.Join(home, title)
	}
	return out
}

func ResolveUserFolderPath(name string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	folders := ResolveKnownUserFolders()
	p, ok := folders[key]
	return p, ok
}
