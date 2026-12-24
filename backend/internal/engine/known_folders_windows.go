//go:build windows

package engine

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	knownFolderIDLookup = map[string]*windows.KNOWNFOLDERID{
		"desktop":   windows.FOLDERID_Desktop,
		"documents": windows.FOLDERID_Documents,
		"downloads": windows.FOLDERID_Downloads,
		"pictures":  windows.FOLDERID_Pictures,
		"music":     windows.FOLDERID_Music,
		"videos":    windows.FOLDERID_Videos,
	}
	userShellFolderRegNames = map[string]string{
		"desktop":   "Desktop",
		"documents": "Personal",
		"downloads": "{374DE290-123F-4565-9164-39C4925E467B}",
		"pictures":  "My Pictures",
		"music":     "My Music",
		"videos":    "My Videos",
	}
)

func shGetKnownFolderPath(name string) (string, bool) {
	id, ok := knownFolderIDLookup[strings.ToLower(name)]
	if !ok {
		return "", false
	}
	p, err := windows.KnownFolderPath(id, 0)
	if err != nil || strings.TrimSpace(p) == "" {
		return "", false
	}
	return filepath.Clean(strings.TrimSpace(p)), true
}

func registryUserShellFolder(name string) (string, bool) {
	valName, ok := userShellFolderRegNames[strings.ToLower(name)]
	if !ok {
		return "", false
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	raw, _, err := k.GetStringValue(valName)
	if err != nil || strings.TrimSpace(raw) == "" {
		return "", false
	}
	if expanded, err := registry.ExpandString(raw); err == nil && strings.TrimSpace(expanded) != "" {
		raw = expanded
	}
	return filepath.Clean(strings.TrimSpace(raw)), true
}

// ResolveKnownUserFolders returns actual Windows Desktop, Documents, Downloads,
// Pictures, Music, and Videos paths, including OneDrive-redirected locations.
func ResolveKnownUserFolders() map[string]string {
	out := map[string]string{}
	home, _ := os.UserHomeDir()
	if home != "" {
		out["home"] = filepath.Clean(home)
	}
	titleNames := map[string]string{
		"desktop":   "Desktop",
		"documents": "Documents",
		"downloads": "Downloads",
		"pictures":  "Pictures",
		"music":     "Music",
		"videos":    "Videos",
	}
	oneDrive := strings.TrimSpace(os.Getenv("OneDrive"))
	if oneDrive == "" {
		oneDrive = strings.TrimSpace(os.Getenv("OneDriveConsumer"))
	}
	for key, title := range titleNames {
		if p, ok := shGetKnownFolderPath(key); ok {
			out[key] = p
			continue
		}
		if p, ok := registryUserShellFolder(key); ok {
			out[key] = p
			continue
		}
		if oneDrive != "" {
			cand := filepath.Join(oneDrive, title)
			if info, err := os.Stat(cand); err == nil && info.IsDir() {
				out[key] = filepath.Clean(cand)
				continue
			}
		}
		if home != "" {
			out[key] = filepath.Join(home, title)
		}
	}
	if oneDrive != "" {
		out["onedrive"] = filepath.Clean(oneDrive)
	}
	return out
}

// ResolveUserFolderPath returns the actual resolved path for a named folder key
// (desktop, documents, downloads, pictures, music, videos, home).
func ResolveUserFolderPath(name string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	folders := ResolveKnownUserFolders()
	p, ok := folders[key]
	return p, ok
}
